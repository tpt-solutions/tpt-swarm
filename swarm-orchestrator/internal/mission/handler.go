package mission

import (
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
	"gorm.io/gorm"

	"github.com/tpt-swarm/swarm-orchestrator/internal/db"
	"github.com/tpt-swarm/swarm-orchestrator/internal/llm"
	"github.com/tpt-swarm/swarm-orchestrator/internal/taskqueue"
)

type Handler struct {
	db      *gorm.DB
	planner *Planner
	llm     llm.LLMClient
}

func NewHandler(database *gorm.DB, client llm.LLMClient) *Handler {
	var planner *Planner
	if client != nil {
		planner = NewPlanner(database, client)
	}
	return &Handler{db: database, planner: planner, llm: client}
}

func (h *Handler) Register(e *echo.Echo) {
	v1 := e.Group("/api/v1")
	v1.GET("/config/llm", h.LLMConfig)
	v1.GET("/missions", h.ListMissions)
	v1.POST("/missions", h.CreateMission)
	v1.GET("/missions/:id", h.GetMission)
	v1.POST("/missions/:id/execute", h.ExecuteMission)
	v1.POST("/missions/:id/report", h.GenerateReport)
}

// LLMConfig returns active LLM provider information for the dashboard status bar.
func (h *Handler) LLMConfig(c echo.Context) error {
	if h.llm == nil {
		return c.JSON(http.StatusOK, map[string]any{
			"provider":  "",
			"model":     "",
			"available": false,
		})
	}
	return c.JSON(http.StatusOK, map[string]any{
		"provider":  h.llm.Provider(),
		"model":     h.llm.Model(),
		"available": true,
	})
}

// ListMissions godoc
// GET /api/v1/missions
func (h *Handler) ListMissions(c echo.Context) error {
	var missions []Mission
	h.db.Order("created_at DESC").Find(&missions)
	return c.JSON(http.StatusOK, missions)
}

// GetMission godoc
// GET /api/v1/missions/:id
func (h *Handler) GetMission(c echo.Context) error {
	id := c.Param("id")
	var mission Mission
	if err := h.db.First(&mission, "id = ?", id).Error; err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "mission not found")
	}
	var steps []MissionStep
	h.db.Where("mission_id = ?", id).Order("step_order").Find(&steps)
	return c.JSON(http.StatusOK, map[string]any{"mission": mission, "steps": steps})
}

// CreateMission godoc
// POST /api/v1/missions  { "goal": "..." }
func (h *Handler) CreateMission(c echo.Context) error {
	if h.planner == nil {
		return c.JSON(http.StatusNotImplemented, map[string]string{
			"error": "LLM not configured — set LLM_PROVIDER and LLM_API_KEY",
		})
	}
	var body struct {
		Goal string `json:"goal"`
	}
	if err := c.Bind(&body); err != nil || body.Goal == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "goal required")
	}

	mission, err := h.planner.Plan(c.Request().Context(), body.Goal)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}

	var steps []MissionStep
	h.db.Where("mission_id = ?", mission.ID).Order("step_order").Find(&steps)
	return c.JSON(http.StatusCreated, map[string]any{"mission": mission, "steps": steps})
}

// ExecuteMission godoc
// POST /api/v1/missions/:id/execute
func (h *Handler) ExecuteMission(c echo.Context) error {
	id := c.Param("id")
	var mission Mission
	if err := h.db.First(&mission, "id = ? AND status = 'ready'", id).Error; err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "mission not found or not in ready state")
	}

	var steps []MissionStep
	h.db.Where("mission_id = ?", id).Order("step_order").Find(&steps)

	now := time.Now()
	for i, s := range steps {
		task := taskqueue.Task{
			ID:        db.NewID(),
			RobotID:   s.RobotID,
			SkillID:   s.SkillID,
			Params:    db.StringMap(s.Params),
			Priority:  len(steps) - i, // earlier steps get higher priority
			Status:    "pending",
			CreatedAt: now,
		}
		h.db.Create(&task)
		h.db.Model(&s).Update("task_id", task.ID)
	}

	h.db.Model(&mission).Updates(map[string]any{
		"status":      "executing",
		"executed_at": now,
	})

	return c.JSON(http.StatusOK, map[string]string{"status": "executing", "mission_id": id})
}

// GenerateReport godoc
// POST /api/v1/missions/:id/report
func (h *Handler) GenerateReport(c echo.Context) error {
	if h.llm == nil {
		return c.JSON(http.StatusNotImplemented, map[string]string{
			"error": "LLM not configured",
		})
	}
	id := c.Param("id")
	report, err := GenerateReport(c.Request().Context(), h.db, h.llm, id)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	return c.JSON(http.StatusOK, map[string]string{"report_md": report})
}
