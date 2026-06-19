package sim

import (
	"bufio"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/labstack/echo/v4"
)

var upgrader = websocket.Upgrader{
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

// allowedWorlds and allowedRobotTypes are the only values accepted for the
// Launch endpoint to prevent command-argument injection.
var allowedWorlds = map[string]bool{"warehouse": true, "outdoor": true}
var allowedRobotTypes = map[string]bool{"generic_biped": true, "generic_drone": true}

type SimStatus struct {
	Running    bool      `json:"running"`
	World      string    `json:"world"`
	RobotCount int       `json:"robot_count"`
	RobotType  string    `json:"robot_type"`
	StartedAt  time.Time `json:"started_at,omitempty"`
	Pid        int       `json:"pid,omitempty"`
}

type Handler struct {
	mu      sync.Mutex
	cmd     *exec.Cmd
	status  SimStatus
	logBuf  []string
	logSubs map[chan string]struct{}
}

func NewHandler() *Handler {
	return &Handler{logSubs: make(map[chan string]struct{})}
}

func (h *Handler) Register(e *echo.Echo) {
	v1 := e.Group("/api/v1/sim")
	v1.POST("/launch", h.Launch)
	v1.GET("/status", h.Status)
	v1.POST("/stop", h.Stop)
	e.GET("/ws/sim-logs", h.LogsWS)
}

// Launch starts Gazebo with the given parameters.
// POST /api/v1/sim/launch
func (h *Handler) Launch(c echo.Context) error {
	var body struct {
		World      string `json:"world"`
		RobotCount int    `json:"robot_count"`
		RobotType  string `json:"robot_type"`
	}
	if err := c.Bind(&body); err != nil {
		return echo.ErrBadRequest
	}
	if body.World == "" {
		body.World = "warehouse"
	}
	if body.RobotCount <= 0 {
		body.RobotCount = 1
	}
	if body.RobotType == "" {
		body.RobotType = "generic_biped"
	}

	if !allowedWorlds[body.World] {
		return echo.NewHTTPError(http.StatusBadRequest, "unknown world; allowed: warehouse, outdoor")
	}
	if !allowedRobotTypes[body.RobotType] {
		return echo.NewHTTPError(http.StatusBadRequest, "unknown robot type; allowed: generic_biped, generic_drone")
	}
	if body.RobotCount > 20 {
		return echo.NewHTTPError(http.StatusBadRequest, "robot_count must be ≤ 20")
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if h.status.Running {
		return echo.NewHTTPError(http.StatusConflict, "simulation already running")
	}

	cmd := exec.Command("ros2", "launch",
		fmt.Sprintf("../sim/launch/sim_launch.py"),
		fmt.Sprintf("world:=%s", body.World),
		fmt.Sprintf("robot_count:=%d", body.RobotCount),
		fmt.Sprintf("robot_type:=%s", body.RobotType),
	)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return echo.ErrInternalServerError
	}
	cmd.Stderr = cmd.Stdout

	if err := cmd.Start(); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, fmt.Sprintf("failed to start Gazebo: %v", err))
	}

	h.cmd = cmd
	h.status = SimStatus{
		Running:    true,
		World:      body.World,
		RobotCount: body.RobotCount,
		RobotType:  body.RobotType,
		StartedAt:  time.Now(),
		Pid:        cmd.Process.Pid,
	}

	// Stream Gazebo output to subscribers
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			line := scanner.Text()
			h.mu.Lock()
			h.logBuf = append(h.logBuf, line)
			if len(h.logBuf) > 500 {
				h.logBuf = h.logBuf[len(h.logBuf)-500:]
			}
			for ch := range h.logSubs {
				select {
				case ch <- line:
				default:
				}
			}
			h.mu.Unlock()
		}
		h.mu.Lock()
		h.status.Running = false
		h.mu.Unlock()
	}()

	return c.JSON(http.StatusOK, h.status)
}

// Status returns the current simulation status.
// GET /api/v1/sim/status
func (h *Handler) Status(c echo.Context) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return c.JSON(http.StatusOK, h.status)
}

// Stop terminates the running Gazebo process.
// POST /api/v1/sim/stop
func (h *Handler) Stop(c echo.Context) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.status.Running || h.cmd == nil {
		return echo.NewHTTPError(http.StatusConflict, "no simulation running")
	}
	if err := h.cmd.Process.Kill(); err != nil {
		return echo.ErrInternalServerError
	}
	h.status.Running = false
	return c.JSON(http.StatusOK, map[string]string{"status": "stopped"})
}

// LogsWS streams Gazebo log output over WebSocket.
// GET /ws/sim-logs
func (h *Handler) LogsWS(c echo.Context) error {
	conn, err := upgrader.Upgrade(c.Response(), c.Request(), nil)
	if err != nil {
		return err
	}
	defer conn.Close()

	ch := make(chan string, 64)
	h.mu.Lock()
	h.logSubs[ch] = struct{}{}
	// Send buffered logs first
	for _, line := range h.logBuf {
		conn.WriteMessage(websocket.TextMessage, []byte(line))
	}
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		delete(h.logSubs, ch)
		h.mu.Unlock()
	}()

	for line := range ch {
		if err := conn.WriteMessage(websocket.TextMessage, []byte(line)); err != nil {
			break
		}
	}
	return nil
}
