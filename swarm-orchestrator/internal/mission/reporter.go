package mission

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"github.com/tpt-swarm/swarm-orchestrator/internal/db"
	"github.com/tpt-swarm/swarm-orchestrator/internal/llm"
)

// GenerateReport calls the LLM to synthesise a Markdown inspection report for
// a completed mission, using its steps and execution results as context.
func GenerateReport(ctx context.Context, database *gorm.DB, client llm.LLMClient, missionID string) (string, error) {
	var mission Mission
	if err := database.First(&mission, "id = ?", missionID).Error; err != nil {
		return "", fmt.Errorf("mission %s not found", missionID)
	}

	var steps []MissionStep
	database.Where("mission_id = ?", missionID).Order("step_order").Find(&steps)

	// Fetch deployments for all steps to include their execution status in the report.
	var taskIDs []string
	for _, s := range steps {
		if s.TaskID != "" {
			taskIDs = append(taskIDs, s.TaskID)
		}
	}
	var deployments []db.Deployment
	if len(taskIDs) > 0 {
		database.Where("robot_id IN (SELECT robot_id FROM tasks WHERE id IN ?)", taskIDs).
			Order("deployed_at DESC").Limit(len(steps) * 2).Find(&deployments)
	}

	var sb strings.Builder
	sb.WriteString("# Mission Context\n\n")
	sb.WriteString("**Goal:** " + mission.GoalText + "\n\n")
	sb.WriteString("**Steps:**\n")
	for _, s := range steps {
		status := "pending"
		for _, d := range deployments {
			if d.SkillID == s.SkillID && d.RobotID == s.RobotID {
				status = d.Status
			}
		}
		sb.WriteString(fmt.Sprintf("- Robot `%s`: skill `%s` — %s\n", s.RobotID, s.SkillID, status))
	}

	prompt := sb.String() + "\n\nWrite a concise Markdown inspection report summarising this mission's outcomes, " +
		"noting any failures, and recommending follow-up actions where appropriate."

	resp, err := client.Complete(ctx, []llm.Message{
		{Role: "system", Content: "You are a technical writer creating robotics mission reports."},
		{Role: "user", Content: prompt},
	}, nil)
	if err != nil {
		return "", fmt.Errorf("LLM report generation: %w", err)
	}

	report := resp.Content
	database.Model(&mission).Update("report_md", report)
	return report, nil
}
