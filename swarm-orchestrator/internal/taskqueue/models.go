package taskqueue

import (
	"time"

	"github.com/tpt-swarm/swarm-orchestrator/internal/db"
)

// Task is a queued skill execution request for a robot.
// Tasks are processed in priority-DESC, created_at-ASC order.
// A task with a DependsOnTaskID will not start until its dependency reaches "completed".
type Task struct {
	ID              string         `gorm:"primarykey" json:"id"`
	RobotID         string         `gorm:"index" json:"robot_id"`
	SkillID         string         `json:"skill_id"`
	Params          db.StringMap   `gorm:"type:text" json:"params"`
	Priority        int            `json:"priority"` // higher value = runs sooner
	Status          string         `json:"status"`   // pending, running, completed, failed, cancelled
	DependsOnTaskID string         `json:"depends_on_task_id,omitempty"`
	CreatedAt       time.Time      `json:"created_at"`
	StartedAt       *time.Time     `json:"started_at,omitempty"`
	CompletedAt     *time.Time     `json:"completed_at,omitempty"`
}
