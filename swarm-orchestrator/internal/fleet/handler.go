package fleet

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/labstack/echo/v4"
	"gorm.io/gorm"

	"github.com/tpt-swarm/swarm-orchestrator/internal/db"
	"github.com/tpt-swarm/swarm-orchestrator/internal/ws"
)

// activeTickets stores short-lived WebSocket auth tokens: token → expiry time.
var activeTickets sync.Map

var upgrader = websocket.Upgrader{
	// Allow origins listed in CORS_ALLOW_ORIGINS; fall back to permissive in dev.
	CheckOrigin: func(r *http.Request) bool {
		raw := strings.TrimSpace(os.Getenv("CORS_ALLOW_ORIGINS"))
		if raw == "" || raw == "*" {
			return true
		}
		origin := r.Header.Get("Origin")
		for _, allowed := range strings.Split(raw, ",") {
			if strings.EqualFold(strings.TrimSpace(allowed), origin) {
				return true
			}
		}
		return false
	},
}

type Handler struct {
	db  *gorm.DB
	hub *ws.Hub
}

func NewHandler(database *gorm.DB, hub *ws.Hub) *Handler {
	return &Handler{db: database, hub: hub}
}

func (h *Handler) Register(e *echo.Echo) {
	v1 := e.Group("/api/v1")
	v1.GET("/robots", h.ListRobots)
	v1.POST("/robots/register", h.RegisterRobot) // REST registration for sim launcher / external agents
	v1.GET("/robots/:id", h.GetRobot)
	v1.POST("/robots/:id/assign", h.AssignTask)
	v1.POST("/ws-ticket", h.WSTicket) // issue short-lived WebSocket auth token
	v1.GET("/fleet/status", h.FleetStatus)
	e.GET("/ws/telemetry", h.TelemetryWS)
}

// RegisterRobot godoc
// POST /api/v1/robots/register
// Registers a simulated or external robot without going through gRPC.
// Used by the Gazebo sim launcher and other non-Rust agents.
func (h *Handler) RegisterRobot(c echo.Context) error {
	var body struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		ChassisType string `json:"chassis_type"`
		IsSimulated bool   `json:"is_simulated"`
		Status      string `json:"status"`
	}
	if err := c.Bind(&body); err != nil {
		return echo.ErrBadRequest
	}
	if body.ChassisType == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "chassis_type required")
	}
	if body.ID == "" {
		body.ID = db.NewID()
	}
	if body.Status == "" {
		body.Status = "idle"
	}
	robot := db.Robot{
		ID:          body.ID,
		Name:        body.Name,
		ChassisType: body.ChassisType,
		IsSimulated: body.IsSimulated,
		Status:      body.Status,
		LastSeen:    time.Now(),
	}
	if err := h.db.Save(&robot).Error; err != nil {
		return echo.ErrInternalServerError
	}
	return c.JSON(http.StatusCreated, robot)
}

// WSTicket godoc
// POST /api/v1/ws-ticket
// Issues a 30-second single-use token required for WebSocket connections when
// API_KEY is set (browsers cannot send custom headers during WS upgrade).
func (h *Handler) WSTicket(c echo.Context) error {
	apiKey := strings.TrimSpace(os.Getenv("API_KEY"))
	if apiKey == "" {
		return c.JSON(http.StatusOK, map[string]string{"ticket": ""})
	}
	if c.Request().Header.Get("X-API-Key") != apiKey && c.QueryParam("api_key") != apiKey {
		return echo.ErrUnauthorized
	}
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return echo.ErrInternalServerError
	}
	ticket := base64.URLEncoding.EncodeToString(b)
	activeTickets.Store(ticket, time.Now().Add(30*time.Second))
	return c.JSON(http.StatusOK, map[string]string{"ticket": ticket})
}

// ListRobots godoc
// GET /api/v1/robots
func (h *Handler) ListRobots(c echo.Context) error {
	var robots []db.Robot
	if err := h.db.Order("last_seen DESC").Find(&robots).Error; err != nil {
		return echo.ErrInternalServerError
	}
	// Mark robots offline if not seen in 10s
	now := time.Now()
	for i := range robots {
		if now.Sub(robots[i].LastSeen) > 10*time.Second && robots[i].Status != "offline" {
			robots[i].Status = "offline"
		}
	}
	return c.JSON(http.StatusOK, robots)
}

// GetRobot godoc
// GET /api/v1/robots/:id
func (h *Handler) GetRobot(c echo.Context) error {
	var robot db.Robot
	if err := h.db.First(&robot, "id = ?", c.Param("id")).Error; err != nil {
		return echo.ErrNotFound
	}
	var deployments []db.Deployment
	h.db.Where("robot_id = ?", robot.ID).Order("deployed_at DESC").Limit(20).Find(&deployments)
	return c.JSON(http.StatusOK, map[string]any{
		"robot":       robot,
		"deployments": deployments,
	})
}

// AssignTask godoc
// POST /api/v1/robots/:id/assign
func (h *Handler) AssignTask(c echo.Context) error {
	var body struct {
		SkillID  string `json:"skill_id"`
		Priority string `json:"priority"`
	}
	if err := c.Bind(&body); err != nil {
		return echo.ErrBadRequest
	}

	dep := db.Deployment{
		ID:         db.NewID(),
		SkillID:    body.SkillID,
		RobotID:    c.Param("id"),
		Status:     "pending",
		DeployedAt: time.Now(),
		UpdatedAt:  time.Now(),
	}
	if err := h.db.Create(&dep).Error; err != nil {
		return echo.ErrInternalServerError
	}
	return c.JSON(http.StatusCreated, dep)
}

// FleetStatus godoc
// GET /api/v1/fleet/status
func (h *Handler) FleetStatus(c echo.Context) error {
	var robots []db.Robot
	h.db.Find(&robots)

	status := map[string]int{
		"total": 0, "online": 0, "idle": 0,
		"executing": 0, "error": 0, "simulated": 0,
	}
	now := time.Now()
	for _, r := range robots {
		status["total"]++
		if r.IsSimulated {
			status["simulated"]++
		}
		if now.Sub(r.LastSeen) <= 10*time.Second {
			status["online"]++
			switch r.Status {
			case "idle":
				status["idle"]++
			case "executing_skill":
				status["executing"]++
			case "error":
				status["error"]++
			}
		}
	}
	return c.JSON(http.StatusOK, status)
}

// TelemetryWS upgrades to WebSocket and registers client with the hub.
// GET /ws/telemetry?ticket=<token>
// When API_KEY is set the caller must first obtain a ticket via POST /api/v1/ws-ticket.
func (h *Handler) TelemetryWS(c echo.Context) error {
	apiKey := strings.TrimSpace(os.Getenv("API_KEY"))
	if apiKey != "" {
		ticket := c.QueryParam("ticket")
		if ticket == "" {
			return echo.NewHTTPError(http.StatusUnauthorized, "ticket required for WebSocket connection")
		}
		val, ok := activeTickets.LoadAndDelete(ticket)
		if !ok || time.Now().After(val.(time.Time)) {
			return echo.NewHTTPError(http.StatusUnauthorized, "invalid or expired ticket")
		}
	}

	conn, err := upgrader.Upgrade(c.Response(), c.Request(), nil)
	if err != nil {
		return err
	}
	h.hub.Register(conn)
	defer h.hub.Unregister(conn)

	// Keep alive until client disconnects
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			break
		}
	}
	return nil
}
