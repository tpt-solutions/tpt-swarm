// Package anomaly watches robot telemetry and fires rule-based alerts.
// The Monitor goroutine runs continuously, sampling all robots every
// ANOMALY_CHECK_INTERVAL seconds (default 10). When a rule triggers it
// broadcasts an anomaly event over the WebSocket hub and optionally POSTs
// to ANOMALY_WEBHOOK_URL.
package anomaly

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/rs/zerolog/log"
	"gorm.io/gorm"

	"github.com/tpt-swarm/swarm-orchestrator/internal/db"
	"github.com/tpt-swarm/swarm-orchestrator/internal/ws"
)

// AnomalyEvent is the payload broadcast via WebSocket and sent to the webhook.
type AnomalyEvent struct {
	Type      string    `json:"type"`      // LOW_BATTERY_DRAIN | ROBOT_STUCK | REPEATED_SKILL_FAILURE
	RobotID   string    `json:"robot_id"`
	Message   string    `json:"message"`
	Severity  string    `json:"severity"`  // warning | critical
	Timestamp time.Time `json:"timestamp"`
}

type robotSnapshot struct {
	batteryPct   float32
	status       string
	currentSkill string
	poseX        float64
	poseY        float64
	lastSeen     time.Time
}

// Monitor holds state for the anomaly detector.
type Monitor struct {
	db            *gorm.DB
	hub           *ws.Hub
	interval      time.Duration
	prevSnapshots map[string]robotSnapshot   // last observation
	prevBattery   map[string]float32         // battery one period ago (for drain rate)
	failureCounts map[string]map[string]int  // robotID → skillID → consecutive failures
}

func NewMonitor(database *gorm.DB, hub *ws.Hub) *Monitor {
	interval := 10 * time.Second
	if s := os.Getenv("ANOMALY_CHECK_INTERVAL"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			interval = time.Duration(n) * time.Second
		}
	}
	return &Monitor{
		db:            database,
		hub:           hub,
		interval:      interval,
		prevSnapshots: make(map[string]robotSnapshot),
		prevBattery:   make(map[string]float32),
		failureCounts: make(map[string]map[string]int),
	}
}

// Run starts the monitor loop; blocks until ctx is cancelled.
func (m *Monitor) Run(ctx context.Context) {
	ticker := time.NewTicker(m.interval)
	defer ticker.Stop()
	log.Info().Dur("interval", m.interval).Msg("anomaly monitor running")
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.check()
		}
	}
}

func (m *Monitor) check() {
	var robots []db.Robot
	m.db.Find(&robots)

	now := time.Now()
	for _, r := range robots {
		// Skip robots that haven't reported recently
		if now.Sub(r.LastSeen) > 60*time.Second {
			continue
		}

		prev, hasPrev := m.prevSnapshots[r.ID]
		snap := robotSnapshot{
			batteryPct:   r.BatteryPct,
			status:       r.Status,
			currentSkill: r.CurrentSkill,
			poseX:        r.PoseX,
			poseY:        r.PoseY,
			lastSeen:     r.LastSeen,
		}

		if hasPrev {
			m.checkBatteryDrain(r, prev, snap, now)
			m.checkRobotStuck(r, prev, snap, now)
		}
		m.checkRepeatedFailures(r)

		m.prevBattery[r.ID] = prev.batteryPct
		m.prevSnapshots[r.ID] = snap
	}
}

// Rule: battery draining >5 percentage points per interval while idle or charging.
func (m *Monitor) checkBatteryDrain(r db.Robot, prev, curr robotSnapshot, now time.Time) {
	if curr.status != "idle" && curr.status != "charging" {
		return
	}
	drain := prev.batteryPct - curr.batteryPct
	if drain <= 0 {
		return
	}
	// Normalise to per-minute rate
	elapsed := now.Sub(prev.lastSeen).Minutes()
	if elapsed < 0.01 {
		return
	}
	rate := float64(drain) / elapsed
	if rate >= 5.0 {
		m.fire(AnomalyEvent{
			Type:     "LOW_BATTERY_DRAIN",
			RobotID:  r.ID,
			Message:  fmt.Sprintf("battery draining at %.1f%%/min while %s (%.0f%% remaining)", rate, curr.status, curr.batteryPct),
			Severity: "warning",
			Timestamp: now,
		})
	}
}

// Rule: pose unchanged for >30 s while executing a skill.
func (m *Monitor) checkRobotStuck(r db.Robot, prev, curr robotSnapshot, now time.Time) {
	if curr.status != "executing_skill" {
		return
	}
	samePose := abs(curr.poseX-prev.poseX) < 0.01 && abs(curr.poseY-prev.poseY) < 0.01
	if !samePose {
		return
	}
	// We fire if the robot has been stationary for the interval window (check fires
	// roughly every m.interval; 30 s threshold means we require at least 3 checks
	// for a 10 s interval before triggering, keeping noise low).
	elapsed := now.Sub(prev.lastSeen)
	if elapsed >= 30*time.Second {
		m.fire(AnomalyEvent{
			Type:     "ROBOT_STUCK",
			RobotID:  r.ID,
			Message:  fmt.Sprintf("pose unchanged for %.0fs while executing skill %s", elapsed.Seconds(), curr.currentSkill),
			Severity: "warning",
			Timestamp: now,
		})
	}
}

// Rule: same skill failed 3 consecutive times.
func (m *Monitor) checkRepeatedFailures(r db.Robot) {
	// Count failed deployments for this robot per skill over the last hour.
	type result struct {
		SkillID string
		Count   int
	}
	var counts []result
	m.db.Raw(`
		SELECT skill_id, COUNT(*) as count
		FROM deployments
		WHERE robot_id = ? AND status = 'failed' AND deployed_at > ?
		GROUP BY skill_id`,
		r.ID, time.Now().Add(-1*time.Hour),
	).Scan(&counts)

	for _, c := range counts {
		if c.Count >= 3 {
			prev := m.failureCounts[r.ID]
			if prev == nil {
				prev = make(map[string]int)
				m.failureCounts[r.ID] = prev
			}
			if prev[c.SkillID] != c.Count {
				prev[c.SkillID] = c.Count
				m.fire(AnomalyEvent{
					Type:     "REPEATED_SKILL_FAILURE",
					RobotID:  r.ID,
					Message:  fmt.Sprintf("skill %s failed %d times in the last hour", c.SkillID[:min(len(c.SkillID), 16)], c.Count),
					Severity: "critical",
					Timestamp: time.Now(),
				})
			}
		}
	}
}

func (m *Monitor) fire(ev AnomalyEvent) {
	log.Warn().
		Str("type", ev.Type).
		Str("robot_id", ev.RobotID).
		Str("message", ev.Message).
		Msg("anomaly detected")

	m.hub.Broadcast(map[string]any{"type": "anomaly", "data": ev})
	go deliverWebhook(ev)
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
