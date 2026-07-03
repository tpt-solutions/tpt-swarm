package taskqueue

import (
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/tpt-swarm/swarm-orchestrator/internal/db"
)

// DequeueNext finds the next runnable task for the given robot and marks it
// running, updating the robot's current_skill to "pending:<skill_id>" so the
// existing gRPC heartbeat logic picks it up and delivers the deploy command.
//
// Returns true if a task was dequeued, false if the queue is empty or blocked.
func DequeueNext(database *gorm.DB, robotID string) bool {
	var task Task
	err := database.
		Where(
			"robot_id = ? AND status = ? AND (depends_on_task_id = '' OR depends_on_task_id IS NULL OR EXISTS (SELECT 1 FROM tasks dep WHERE dep.id = tasks.depends_on_task_id AND dep.status = 'completed'))",
			robotID, "pending",
		).
		Order("priority DESC, created_at ASC").
		First(&task).Error
	if err != nil {
		return false // no runnable task
	}

	now := time.Now()
	database.Model(&task).Updates(map[string]any{
		"status":     "running",
		"started_at": now,
	})

	// Create a pending deployment entry so the heartbeat sees it
	dep := db.Deployment{
		ID:         db.NewID(),
		SkillID:    task.SkillID,
		RobotID:    robotID,
		Status:     "pending",
		Params:     task.Params,
		DeployedAt: now,
		UpdatedAt:  now,
	}
	database.Create(&dep)
	database.Model(&db.Robot{}).Where("id = ?", robotID).
		Update("current_skill", fmt.Sprintf("pending:%s", task.SkillID))

	return true
}

// CompleteTask marks a running task as completed or failed based on skill
// execution outcome. Called from the gRPC ReportExecution handler.
func CompleteTask(database *gorm.DB, robotID, skillID string, success bool) {
	now := time.Now()
	status := "completed"
	if !success {
		status = "failed"
	}
	database.Model(&Task{}).
		Where("robot_id = ? AND skill_id = ? AND status = 'running'", robotID, skillID).
		Updates(map[string]any{
			"status":       status,
			"completed_at": now,
		})
}
