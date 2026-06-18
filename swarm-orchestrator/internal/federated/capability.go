package federated

import (
	"slices"

	"gopkg.in/yaml.v3"

	"github.com/tpt-swarm/swarm-orchestrator/internal/db"
)

type hardwareRequirements struct {
	MinDOF         int      `yaml:"min_dof"`
	Sensors        []string `yaml:"sensors"`
	RequiresFlight bool     `yaml:"requires_flight"`
}

// SkillMatchesRobot returns true if the robot has the hardware required by the skill manifest.
// Returns true when the manifest is absent or unparseable to avoid blocking robots by accident.
func SkillMatchesRobot(skill db.Skill, robot db.Robot) bool {
	if skill.ManifestRaw == "" {
		return true
	}
	var m struct {
		HW hardwareRequirements `yaml:"hardware_requirements"`
	}
	if err := yaml.Unmarshal([]byte(skill.ManifestRaw), &m); err != nil {
		return true
	}
	hw := m.HW
	if hw.MinDOF > 0 && int(robot.DOF) < hw.MinDOF {
		return false
	}
	for _, s := range hw.Sensors {
		if !slices.Contains(robot.Sensors, s) {
			return false
		}
	}
	if hw.RequiresFlight && robot.ChassisType != "drone" {
		return false
	}
	return true
}
