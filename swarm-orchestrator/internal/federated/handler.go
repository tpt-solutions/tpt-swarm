package federated

import (
	"net/http"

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
