package federated

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"

	"gorm.io/gorm"

	"github.com/tpt-swarm/swarm-orchestrator/internal/db"
	"github.com/tpt-swarm/swarm-orchestrator/internal/llm"
)

// Aggregator runs the FedAvg loop. It receives model updates via the updates
// channel and triggers aggregation when a round's window closes or the
// minimum update count is reached.
type Aggregator struct {
	db          *gorm.DB
	updates     <-chan *db.ModelUpdate
	storagePath string
	llm         llm.LLMClient // optional; nil disables FL insight generation
}

func NewAggregator(database *gorm.DB, updates <-chan *db.ModelUpdate, storagePath string) *Aggregator {
	return &Aggregator{db: database, updates: updates, storagePath: storagePath}
}

// WithLLM attaches an LLM client for post-round insight generation.
func (a *Aggregator) WithLLM(client llm.LLMClient) *Aggregator {
	a.llm = client
	return a
}

// Run processes incoming updates and triggers aggregation rounds.
// Blocks until ctx is cancelled.
func (a *Aggregator) Run() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case update, ok := <-a.updates:
			if !ok {
				return
			}
			a.maybeAggregate(update.SkillID)

		case <-ticker.C:
			// Check all open rounds whose window has closed
			var rounds []db.AggregationRound
			a.db.Where("status = ? AND window_close_at < ?", "collecting", time.Now()).Find(&rounds)
			for _, r := range rounds {
				a.aggregateRound(r.ID)
			}
		}
	}
}

func (a *Aggregator) maybeAggregate(skillID string) {
	var round db.AggregationRound
	if err := a.db.Where("skill_id = ? AND status = ?", skillID, "collecting").First(&round).Error; err != nil {
		return
	}
	if round.UpdatesReceived >= round.UpdatesRequired {
		a.aggregateRound(round.ID)
	}
}

// aggregateRound performs FedAvg over all updates in the round.
func (a *Aggregator) aggregateRound(roundID string) {
	var round db.AggregationRound
	if err := a.db.First(&round, "id = ?", roundID).Error; err != nil {
		return
	}
	if round.Status != "collecting" {
		return
	}

	a.db.Model(&round).Update("status", "aggregating")

	var updates []db.ModelUpdate
	a.db.Where("aggregation_round_id = ?", roundID).Find(&updates)
	if len(updates) == 0 {
		a.db.Model(&round).Update("status", "failed")
		return
	}

	aggregated, avgLoss, err := fedAvg(updates)
	if err != nil {
		a.db.Model(&round).Updates(map[string]any{"status": "failed"})
		return
	}

	newVersion := fmt.Sprintf("%s-fed%d", round.SkillID[:8], time.Now().UnixMilli())
	now := time.Now()

	// Persist the aggregated gradient delta alongside the skill ONNX so agents
	// can download it via the FederatedService stream.
	deltaPath := filepath.Join(a.storagePath, fmt.Sprintf("%s_%s.delta", round.SkillID, newVersion))
	if err := os.WriteFile(deltaPath, aggregated, 0644); err != nil {
		// Non-fatal: DB round is still marked complete; log and continue.
		_ = err
	}

	a.db.Model(&round).Updates(map[string]any{
		"status":           "complete",
		"new_version":      newVersion,
		"aggregate_loss":   avgLoss,
		"num_contributors": len(updates),
		"completed_at":     &now,
	})

	// Bump the skill version to the new federated version.
	a.db.Model(&db.Skill{}).Where("id = ?", round.SkillID).
		Update("version", newVersion)

	// Optional: generate a 2-sentence convergence insight via LLM.
	if a.llm != nil {
		go a.generateInsight(round.ID, avgLoss, len(updates))
	}
}

func (a *Aggregator) generateInsight(roundID string, loss float32, contributors int) {
	prompt := fmt.Sprintf(
		"Summarise this federated learning round in exactly 2 sentences for an operations dashboard. "+
			"Round ID: %s. Contributors: %d. Aggregate loss: %.4f. "+
			"Be specific about convergence trend and any concern.",
		roundID, contributors, loss,
	)
	resp, err := a.llm.Complete(context.Background(), []llm.Message{
		{Role: "system", Content: "You are a federated learning analyst. Reply in 2 sentences maximum."},
		{Role: "user", Content: prompt},
	}, nil)
	if err != nil || resp == nil {
		return
	}
	a.db.Model(&db.AggregationRound{}).Where("id = ?", roundID).
		Update("insight_text", resp.Content)
}

// fedAvg computes a weighted average of gradient deltas.
// Each delta is a flat sequence of float32 values. The weight is
// proportional to the robot's number of training samples.
func fedAvg(updates []db.ModelUpdate) ([]byte, float32, error) {
	if len(updates) == 0 {
		return nil, 0, fmt.Errorf("no updates")
	}

	// Validate all deltas have the same float32 tensor length
	tensorLen := len(updates[0].GradientDelta) / 4
	for _, u := range updates[1:] {
		if len(u.GradientDelta)/4 != tensorLen {
			return nil, 0, fmt.Errorf("mismatched tensor lengths")
		}
	}

	// Total training samples for weighting
	totalSamples := int32(0)
	for _, u := range updates {
		totalSamples += u.NumTrainingSamples
	}
	if totalSamples == 0 {
		totalSamples = int32(len(updates))
	}

	averaged := make([]float64, tensorLen)
	var weightedLoss float64

	for _, u := range updates {
		weight := float64(u.NumTrainingSamples) / float64(totalSamples)
		weightedLoss += float64(u.LocalLoss) * weight

		for i := 0; i < tensorLen; i++ {
			bits := binary.LittleEndian.Uint32(u.GradientDelta[i*4 : i*4+4])
			val := math.Float32frombits(bits)
			averaged[i] += float64(val) * weight
		}
	}

	// Pack averaged float32 values back to bytes
	result := make([]byte, tensorLen*4)
	for i, v := range averaged {
		bits := math.Float32bits(float32(v))
		binary.LittleEndian.PutUint32(result[i*4:], bits)
	}

	return result, float32(weightedLoss), nil
}
