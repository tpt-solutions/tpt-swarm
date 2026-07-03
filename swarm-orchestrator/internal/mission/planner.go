package mission

import (
	"context"
	"encoding/json"
	"fmt"

	"gorm.io/gorm"

	"github.com/tpt-swarm/swarm-orchestrator/internal/db"
	"github.com/tpt-swarm/swarm-orchestrator/internal/llm"
)

const systemPrompt = `You are a swarm robotics mission planner for the SwarmOS platform.
Given a natural-language goal, you decompose it into a sequence of skill assignments
across available robots. You MUST use the provided tools to:
1. Call list_robots to see available robots and their capabilities.
2. Call list_skills to see deployable skills.
3. Call assign_skill one or more times to build the mission plan.
4. When the plan is complete, stop calling tools and summarise the plan in plain text.

Rules:
- Only assign skills that exist.
- Only assign a skill to a robot if the robot's chassis_type is plausibly compatible.
- For sequential tasks on the same robot, use add_task_dependency to express ordering.
- Be concise; the plan summary should be ≤ 5 sentences.`

const maxPlannerRounds = 10

// Planner uses an LLM to decompose a natural-language goal into MissionSteps.
type Planner struct {
	db     *gorm.DB
	client llm.LLMClient
}

func NewPlanner(database *gorm.DB, client llm.LLMClient) *Planner {
	return &Planner{db: database, client: client}
}

// Plan creates a Mission record and runs the LLM agentic loop to populate its steps.
func (p *Planner) Plan(ctx context.Context, goalText string) (*Mission, error) {
	mission := &Mission{
		ID:       db.NewID(),
		GoalText: goalText,
		Status:   "planning",
	}
	p.db.Create(mission)

	steps, summary, err := p.runLoop(ctx, goalText)
	if err != nil {
		p.db.Model(mission).Update("status", "failed")
		return mission, err
	}

	planBytes, _ := json.Marshal(steps)
	p.db.Model(mission).Updates(map[string]any{
		"plan_json": string(planBytes),
		"status":    "ready",
	})
	p.db.Model(mission).Update("report_md", "**Plan summary**\n\n"+summary)

	// Persist steps
	for i, s := range steps {
		step := MissionStep{
			ID:        db.NewID(),
			MissionID: mission.ID,
			StepOrder: i + 1,
			RobotID:   s.RobotID,
			SkillID:   s.SkillID,
			Params:    db.StringMap(s.Params),
		}
		p.db.Create(&step)
		steps[i].StepID = step.ID
	}

	return mission, nil
}

// planStep is an intermediate struct used by the planner loop.
type planStep struct {
	StepID  string            // filled after persistence
	RobotID string            `json:"robot_id"`
	SkillID string            `json:"skill_id"`
	Params  map[string]string `json:"params"`
	DependsOn string          `json:"depends_on,omitempty"`
}

func (p *Planner) runLoop(ctx context.Context, goalText string) ([]planStep, string, error) {
	tools := plannerTools()
	messages := []llm.Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: "Plan this mission: " + goalText},
	}

	var steps []planStep

	for round := 0; round < maxPlannerRounds; round++ {
		resp, err := p.client.Complete(ctx, messages, tools)
		if err != nil {
			return nil, "", fmt.Errorf("LLM call (round %d): %w", round+1, err)
		}

		// Append assistant turn
		messages = append(messages, llm.Message{Role: "assistant", Content: resp.Content})

		if len(resp.ToolCalls) == 0 {
			// LLM is done planning
			return steps, resp.Content, nil
		}

		// Execute tool calls
		for _, tc := range resp.ToolCalls {
			result, newStep := p.executeTool(tc)
			if newStep != nil {
				steps = append(steps, *newStep)
			}
			messages = append(messages, llm.Message{
				Role:    "user",
				Content: fmt.Sprintf(`[tool result for %s]: %s`, tc.Name, result),
			})
		}
	}

	return steps, "Plan complete (max rounds reached).", nil
}

func (p *Planner) executeTool(tc llm.ToolCall) (result string, step *planStep) {
	switch tc.Name {
	case "list_robots":
		var robots []db.Robot
		p.db.Select("id, chassis_type, status, sensors, dof").Find(&robots)
		b, _ := json.Marshal(robots)
		return string(b), nil

	case "list_skills":
		var skills []db.Skill
		p.db.Select("id, name, version, description").Find(&skills)
		b, _ := json.Marshal(skills)
		return string(b), nil

	case "assign_skill":
		robotID, _ := tc.Input["robot_id"].(string)
		skillID, _ := tc.Input["skill_id"].(string)
		params := map[string]string{}
		if raw, ok := tc.Input["params"].(map[string]any); ok {
			for k, v := range raw {
				params[k] = fmt.Sprintf("%v", v)
			}
		}
		dependsOn, _ := tc.Input["depends_on"].(string)
		s := &planStep{RobotID: robotID, SkillID: skillID, Params: params, DependsOn: dependsOn}
		return fmt.Sprintf("assigned skill %s to robot %s", skillID, robotID), s

	default:
		return "unknown tool", nil
	}
}

func plannerTools() []llm.ToolDef {
	return []llm.ToolDef{
		{
			Name:        "list_robots",
			Description: "Return the list of registered robots with their chassis type and status.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "list_skills",
			Description: "Return all available skills that can be deployed to robots.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "assign_skill",
			Description: "Add a skill assignment step to the mission plan.",
			InputSchema: map[string]any{
				"type": "object",
				"required": []string{"robot_id", "skill_id"},
				"properties": map[string]any{
					"robot_id":   map[string]any{"type": "string", "description": "The robot to assign the skill to"},
					"skill_id":   map[string]any{"type": "string", "description": "The skill to deploy"},
					"params":     map[string]any{"type": "object", "description": "Deploy-time parameters", "additionalProperties": map[string]any{"type": "string"}},
					"depends_on": map[string]any{"type": "string", "description": "Step ID this step depends on (for ordering)"},
				},
			},
		},
	}
}
