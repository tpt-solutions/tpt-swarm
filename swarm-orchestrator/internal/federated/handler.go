package federated

import (
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
	"gorm.io/gorm"

	"github.com/tpt-swarm/swarm-orchestrator/internal/db"
)

type FedHandler struct {
	db *gorm.DB
}

func NewHandler(database *gorm.DB) *FedHandler {
	return &FedHandler{db: database}
}

func (h *FedHandler) Register(e *echo.Echo) {
	v1 := e.Group("/api/v1/federated")
	v1.GET("/rounds", h.ListRounds)
	v1.GET("/rounds/:id", h.GetRound)
	v1.GET("/skills/:skill_id/updates", h.ListUpdates)
	v1.GET("/experiments", h.ListExperiments)
	v1.POST("/experiments", h.CreateExperiment)

	// Subscription management (operator-primary; robots may call if FederationControl="robot").
	robots := e.Group("/api/v1/robots")
	robots.GET("/:robot_id/subscriptions", h.ListSubscriptions)
	robots.PUT("/:robot_id/subscriptions/:skill_id", h.UpsertSubscription)
	robots.DELETE("/:robot_id/subscriptions/:skill_id", h.DeleteSubscription)
}

// ── Experiment endpoints ──────────────────────────────────────────────────────

func (h *FedHandler) ListExperiments(c echo.Context) error {
	skillID := c.QueryParam("skill_id")
	query := h.db.Order("created_at DESC")
	if skillID != "" {
		query = query.Where("skill_id = ?", skillID)
	}
	var experiments []db.Experiment
	query.Find(&experiments)
	return c.JSON(http.StatusOK, experiments)
}

func (h *FedHandler) CreateExperiment(c echo.Context) error {
	var body struct {
		Name        string            `json:"name"`
		Description string            `json:"description"`
		SkillID     string            `json:"skill_id"`
		HyperParams map[string]string `json:"hyper_params"`
		Tags        []string          `json:"tags"`
	}
	if err := c.Bind(&body); err != nil || body.Name == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "name required")
	}
	exp := db.Experiment{
		ID:          db.NewID(),
		Name:        body.Name,
		Description: body.Description,
		SkillID:     body.SkillID,
		HyperParams: db.StringMap(body.HyperParams),
		Tags:        db.StringSlice(body.Tags),
		CreatedAt:   time.Now(),
	}
	h.db.Create(&exp)
	return c.JSON(http.StatusCreated, exp)
}

func (h *FedHandler) ListRounds(c echo.Context) error {
	skillID := c.QueryParam("skill_id")
	query := h.db.Order("window_open_at DESC").Limit(50)
	if skillID != "" {
		query = query.Where("skill_id = ?", skillID)
	}
	var rounds []db.AggregationRound
	query.Find(&rounds)
	return c.JSON(http.StatusOK, rounds)
}

func (h *FedHandler) GetRound(c echo.Context) error {
	var round db.AggregationRound
	if err := h.db.First(&round, "id = ?", c.Param("id")).Error; err != nil {
		return echo.ErrNotFound
	}
	var updates []db.ModelUpdate
	h.db.Where("aggregation_round_id = ?", round.ID).Find(&updates)
	return c.JSON(http.StatusOK, map[string]any{
		"round":   round,
		"updates": updates,
	})
}

func (h *FedHandler) ListUpdates(c echo.Context) error {
	var updates []db.ModelUpdate
	h.db.Where("skill_id = ?", c.Param("skill_id")).
		Order("timestamp DESC").Limit(100).Find(&updates)
	return c.JSON(http.StatusOK, updates)
}

// ── Subscription endpoints ────────────────────────────────────────────────────

func (h *FedHandler) ListSubscriptions(c echo.Context) error {
	var subs []db.RobotSkillSubscription
	h.db.Where("robot_id = ?", c.Param("robot_id")).Find(&subs)
	return c.JSON(http.StatusOK, subs)
}

func (h *FedHandler) UpsertSubscription(c echo.Context) error {
	robotID := c.Param("robot_id")
	skillID := c.Param("skill_id")

	// Validate the robot exists.
	var robot db.Robot
	if err := h.db.First(&robot, "id = ?", robotID).Error; err != nil {
		return echo.ErrNotFound
	}

	var body struct {
		Participation string `json:"participation"`
		ControlSource string `json:"control_source"`
	}
	if err := c.Bind(&body); err != nil {
		return echo.ErrBadRequest
	}
	if body.Participation != db.ParticipationFull && body.Participation != db.ParticipationReceiveOnly {
		return echo.NewHTTPError(http.StatusBadRequest, "participation must be 'full' or 'receive-only'")
	}

	// Determine control source: caller context decides (HTTP = operator unless robot routes itself).
	source := db.FederationControlOperator
	if body.ControlSource == db.FederationControlRobot {
		if robot.FederationControl != db.FederationControlRobot {
			return echo.NewHTTPError(http.StatusForbidden, "robot federation control is operator-managed")
		}
		source = db.FederationControlRobot
	}

	// Enforce MaxSkills for robot-controlled subscriptions on new (non-wildcard) entries.
	if source == db.FederationControlRobot && robot.MaxSkills > 0 && skillID != "*" {
		var existing db.RobotSkillSubscription
		isNew := h.db.Where("robot_id = ? AND skill_id = ?", robotID, skillID).First(&existing).Error != nil
		if isNew {
			var total int64
			h.db.Model(&db.RobotSkillSubscription{}).
				Where("robot_id = ? AND skill_id != ?", robotID, "*").Count(&total)
			if total >= int64(robot.MaxSkills) {
				return echo.NewHTTPError(http.StatusConflict, "max_skills limit reached")
			}
		}
	}

	now := time.Now()
	sub := db.RobotSkillSubscription{
		ID:            db.NewID(),
		RobotID:       robotID,
		SkillID:       skillID,
		Participation: body.Participation,
		ControlSource: source,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	result := h.db.Where("robot_id = ? AND skill_id = ?", robotID, skillID).FirstOrCreate(&sub)
	if result.Error != nil {
		return echo.ErrInternalServerError
	}
	h.db.Model(&sub).Updates(map[string]any{
		"participation":  body.Participation,
		"control_source": source,
		"updated_at":     time.Now(),
	})
	return c.JSON(http.StatusOK, sub)
}

func (h *FedHandler) DeleteSubscription(c echo.Context) error {
	robotID := c.Param("robot_id")
	skillID := c.Param("skill_id")

	result := h.db.Where("robot_id = ? AND skill_id = ?", robotID, skillID).Delete(&db.RobotSkillSubscription{})
	if result.RowsAffected == 0 {
		return echo.ErrNotFound
	}
	return c.NoContent(http.StatusNoContent)
}
