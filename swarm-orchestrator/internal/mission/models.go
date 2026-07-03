package mission

import (
	"time"

	"github.com/tpt-swarm/swarm-orchestrator/internal/db"
)

// Mission is a high-level goal decomposed by the LLM planner into skill steps.
type Mission struct {
	ID         string    `gorm:"primarykey" json:"id"`
	GoalText   string    `gorm:"type:text" json:"goal_text"`
	PlanJSON   string    `gorm:"type:text" json:"plan_json"`
	ReportMD   string    `gorm:"type:text" json:"report_md"`
	Status     string    `json:"status"` // planning | ready | executing | completed | failed
	CreatedAt  time.Time `json:"created_at"`
	ExecutedAt *time.Time `json:"executed_at,omitempty"`
}

// MissionStep is one robot+skill assignment within a Mission.
type MissionStep struct {
	ID              string       `gorm:"primarykey" json:"id"`
	MissionID       string       `gorm:"index" json:"mission_id"`
	StepOrder       int          `json:"step_order"`
	RobotID         string       `json:"robot_id"`
	SkillID         string       `json:"skill_id"`
	Params          db.StringMap `gorm:"type:text" json:"params"`
	DependsOnStepID string       `json:"depends_on_step_id,omitempty"`
	TaskID          string       `json:"task_id,omitempty"` // filled after execution
}
