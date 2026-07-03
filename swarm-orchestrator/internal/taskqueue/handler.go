package taskqueue

import (
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
	"gorm.io/gorm"

	"github.com/tpt-swarm/swarm-orchestrator/internal/db"
)

type Handler struct {
	db *gorm.DB
}

func NewHandler(database *gorm.DB) *Handler {
	return &Handler{db: database}
}

func (h *Handler) Register(e *echo.Echo) {
	v1 := e.Group("/api/v1")
	v1.POST("/robots/:id/tasks", h.CreateTask)
	v1.GET("/robots/:id/tasks", h.ListTasks)
	v1.DELETE("/robots/:id/tasks/:tid", h.CancelTask)
}

// CreateTask godoc
// POST /api/v1/robots/:id/tasks
func (h *Handler) CreateTask(c echo.Context) error {
	robotID := c.Param("id")
	var body struct {
		SkillID         string            `json:"skill_id"`
		Params          map[string]string `json:"params"`
		Priority        int               `json:"priority"`
		DependsOnTaskID string            `json:"depends_on_task_id"`
	}
	if err := c.Bind(&body); err != nil || body.SkillID == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "skill_id required")
	}

	task := Task{
		ID:              db.NewID(),
		RobotID:         robotID,
		SkillID:         body.SkillID,
		Params:          db.StringMap(body.Params),
		Priority:        body.Priority,
		Status:          "pending",
		DependsOnTaskID: body.DependsOnTaskID,
		CreatedAt:       time.Now(),
	}
	h.db.Create(&task)

	return c.JSON(http.StatusCreated, task)
}

// ListTasks godoc
// GET /api/v1/robots/:id/tasks?status=pending
func (h *Handler) ListTasks(c echo.Context) error {
	robotID := c.Param("id")
	query := h.db.Where("robot_id = ?", robotID)
	if s := c.QueryParam("status"); s != "" {
		query = query.Where("status = ?", s)
	}
	var tasks []Task
	query.Order("priority DESC, created_at ASC").Find(&tasks)
	return c.JSON(http.StatusOK, tasks)
}

// CancelTask godoc
// DELETE /api/v1/robots/:id/tasks/:tid
func (h *Handler) CancelTask(c echo.Context) error {
	robotID := c.Param("id")
	taskID := c.Param("tid")
	result := h.db.Model(&Task{}).
		Where("id = ? AND robot_id = ? AND status = 'pending'", taskID, robotID).
		Update("status", "cancelled")
	if result.RowsAffected == 0 {
		return echo.NewHTTPError(http.StatusNotFound, "task not found or not cancellable")
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "cancelled"})
}
