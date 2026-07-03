package db

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Robot represents a registered SwarmOS agent (real or simulated).
type Robot struct {
	ID           string         `gorm:"primarykey" json:"id"`
	Name         string         `json:"name"`
	ChassisType  string         `json:"chassis_type"`
	LastSeen     time.Time      `json:"last_seen"`
	Status       string         `json:"status"` // idle, executing_skill, error, offline
	BatteryPct   float32        `json:"battery_percent"`
	PoseX        float64        `json:"pose_x"`
	PoseY        float64        `json:"pose_y"`
	PoseYaw      float64        `json:"pose_yaw"`
	CurrentSkill string         `json:"current_skill_id"`
	IsSimulated  bool           `json:"is_simulated"`
	Sensors      StringSlice    `gorm:"type:text" json:"sensors"`
	DOF          int32          `json:"dof"`
	AgentVersion      string         `json:"agent_version"`
	FederationControl string         `json:"federation_control"` // "operator" (default) | "robot"
	MaxSkills         int            `json:"max_skills"`          // 0 = unlimited
	CreatedAt         time.Time      `json:"created_at"`
	UpdatedAt         time.Time      `json:"updated_at"`
	DeletedAt         gorm.DeletedAt `gorm:"index" json:"-"`
}

// Skill is a registered ONNX model + manifest in the skill registry.
type Skill struct {
	ID          string         `gorm:"primarykey" json:"id"`
	Name        string         `gorm:"uniqueIndex:idx_skill_version" json:"name"`
	Version     string         `gorm:"uniqueIndex:idx_skill_version" json:"version"`
	Description string         `json:"description"`
	Author      string         `json:"author"`
	ONNXPath    string         `json:"-"`
	ManifestRaw string         `gorm:"type:text" json:"manifest"`
	SizeBytes   int64          `json:"size_bytes"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`
}

// Deployment tracks which skills have been deployed to which robots.
type Deployment struct {
	ID         string    `gorm:"primarykey" json:"id"`
	SkillID    string    `gorm:"index" json:"skill_id"`
	RobotID    string    `gorm:"index" json:"robot_id"`
	Status     string    `json:"status"` // pending, active, completed, failed
	Params     StringMap `gorm:"type:text" json:"params"`
	DeployedAt time.Time `json:"deployed_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// ModelUpdate stores a gradient delta submitted by an agent for FedAvg.
type ModelUpdate struct {
	ID                  string    `gorm:"primarykey" json:"id"`
	SkillID             string    `gorm:"index" json:"skill_id"`
	RobotID             string    `json:"robot_id"`
	BaseVersion         string    `json:"base_version"`
	AggregationRoundID  string    `gorm:"index" json:"aggregation_round_id"`
	GradientDelta       []byte    `json:"-"`
	NumTrainingSamples  int32     `json:"num_training_samples"`
	LocalLoss           float32   `json:"local_loss"`
	Timestamp           time.Time `json:"timestamp"`
}

// Experiment groups aggregation rounds into a named FL research run.
type Experiment struct {
	ID           string    `gorm:"primarykey" json:"id"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	SkillID      string    `gorm:"index" json:"skill_id"`
	HyperParams  StringMap `gorm:"type:text" json:"hyper_params"`
	Tags         StringSlice `gorm:"type:text" json:"tags"`
	CreatedAt    time.Time `json:"created_at"`
}

// AggregationRound tracks one FedAvg aggregation cycle for a skill.
type AggregationRound struct {
	ID              string     `gorm:"primarykey" json:"id"`
	SkillID         string     `gorm:"index" json:"skill_id"`
	ExperimentID    string     `gorm:"index" json:"experiment_id,omitempty"`
	Status          string     `json:"status"` // collecting, aggregating, complete, failed
	UpdatesReceived int        `json:"updates_received"`
	UpdatesRequired int        `json:"updates_required"`
	NewVersion      string     `json:"new_version"`
	AggregateLoss   float32    `json:"aggregate_loss"`
	NumContributors int        `json:"num_contributors"`
	InsightText     string     `gorm:"type:text" json:"insight_text,omitempty"`
	WindowOpenAt    time.Time  `json:"window_open_at"`
	WindowCloseAt   time.Time  `json:"window_close_at"`
	CompletedAt     *time.Time `json:"completed_at,omitempty"`
}

const (
	ParticipationFull         = "full"
	ParticipationReceiveOnly  = "receive-only"
	FederationControlOperator = "operator"
	FederationControlRobot    = "robot"
)

// RobotSkillSubscription records which skills a robot wants to participate in and how.
// Absence of any rows means the robot participates fully in all skills (default behaviour).
// skill_id "*" is a wildcard that applies to all skills not matched by an exact row.
type RobotSkillSubscription struct {
	ID            string    `gorm:"primarykey" json:"id"`
	RobotID       string    `gorm:"uniqueIndex:idx_robot_skill" json:"robot_id"`
	SkillID       string    `gorm:"uniqueIndex:idx_robot_skill" json:"skill_id"`
	Participation string    `json:"participation"` // "full" | "receive-only"
	ControlSource string    `json:"control_source"` // "operator" | "robot"
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func NewID() string {
	return uuid.New().String()
}
