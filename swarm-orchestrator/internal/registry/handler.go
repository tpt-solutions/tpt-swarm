package registry

import (
	"fmt"
	"io"
	"math"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
	"gorm.io/gorm"

	"github.com/tpt-swarm/swarm-orchestrator/internal/db"
)

const maxONNXBytes = 50 << 20 // 50 MB

type Handler struct {
	db           *gorm.DB
	storagePath  string
}

func NewHandler(database *gorm.DB, storagePath string) *Handler {
	abs, err := filepath.Abs(storagePath)
	if err != nil {
		abs = storagePath
	}
	os.MkdirAll(abs, 0755)
	return &Handler{db: database, storagePath: abs}
}

func (h *Handler) Register(e *echo.Echo) {
	v1 := e.Group("/api/v1")
	v1.GET("/skills", h.ListSkills)
	v1.POST("/skills", h.UploadSkill)
	v1.GET("/skills/:id", h.GetSkill)
	v1.GET("/skills/:id/download", h.DownloadSkill)
	v1.POST("/skills/:id/deploy", h.DeploySkill)
	// Agent fetches deploy params via REST (avoids proto changes for param delivery)
	v1.GET("/robots/:robot_id/pending-deploy", h.PendingDeployParams)
}

// ListSkills godoc
// GET /api/v1/skills
func (h *Handler) ListSkills(c echo.Context) error {
	var skills []db.Skill
	if err := h.db.Order("created_at DESC").Find(&skills).Error; err != nil {
		return echo.ErrInternalServerError
	}
	return c.JSON(http.StatusOK, skills)
}

// UploadSkill godoc
// POST /api/v1/skills (multipart: onnx_model + manifest)
func (h *Handler) UploadSkill(c echo.Context) error {
	onnxFile, err := c.FormFile("onnx_model")
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "onnx_model file required")
	}
	manifestFile, err := c.FormFile("manifest")
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "manifest file required")
	}

	// Read manifest YAML
	mf, err := manifestFile.Open()
	if err != nil {
		return echo.ErrInternalServerError
	}
	defer mf.Close()
	manifestBytes, err := io.ReadAll(mf)
	if err != nil {
		return echo.ErrInternalServerError
	}

	skillID := db.NewID()
	onnxDest := filepath.Join(h.storagePath, skillID+".onnx")

	// Guard: reject oversized uploads before touching disk.
	if onnxFile.Size > maxONNXBytes {
		return echo.NewHTTPError(http.StatusRequestEntityTooLarge, "ONNX file exceeds 50 MB limit")
	}

	// Stream ONNX to disk
	src, err := onnxFile.Open()
	if err != nil {
		return echo.ErrInternalServerError
	}
	defer src.Close()
	dst, err := os.Create(onnxDest)
	if err != nil {
		return echo.ErrInternalServerError
	}
	defer dst.Close()
	// Enforce cap at copy time as well (defence-in-depth against missing Content-Length).
	n, err := io.Copy(dst, io.LimitReader(src, maxONNXBytes+1))
	if err != nil {
		os.Remove(onnxDest)
		return echo.ErrInternalServerError
	}
	if n > maxONNXBytes {
		os.Remove(onnxDest)
		return echo.NewHTTPError(http.StatusRequestEntityTooLarge, "ONNX file exceeds 50 MB limit")
	}

	name := c.FormValue("name")
	version := c.FormValue("version")
	if name == "" || version == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "name and version required")
	}

	skill := db.Skill{
		ID:          skillID,
		Name:        name,
		Version:     version,
		Description: c.FormValue("description"),
		Author:      c.FormValue("author"),
		ONNXPath:    onnxDest,
		ManifestRaw: string(manifestBytes),
		SizeBytes:   n,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	if err := h.db.Create(&skill).Error; err != nil {
		os.Remove(onnxDest)
		return echo.ErrInternalServerError
	}

	return c.JSON(http.StatusCreated, skill)
}

// GetSkill godoc
// GET /api/v1/skills/:id
func (h *Handler) GetSkill(c echo.Context) error {
	var skill db.Skill
	if err := h.db.First(&skill, "id = ?", c.Param("id")).Error; err != nil {
		return echo.ErrNotFound
	}
	var deployments []db.Deployment
	h.db.Where("skill_id = ?", skill.ID).Order("deployed_at DESC").Limit(50).Find(&deployments)
	return c.JSON(http.StatusOK, map[string]any{
		"skill":       skill,
		"deployments": deployments,
	})
}

// DownloadSkill godoc
// GET /api/v1/skills/:id/download
func (h *Handler) DownloadSkill(c echo.Context) error {
	var skill db.Skill
	if err := h.db.First(&skill, "id = ?", c.Param("id")).Error; err != nil {
		return echo.ErrNotFound
	}
	// Ensure the resolved path is still within the skill storage directory.
	absPath, err := filepath.Abs(skill.ONNXPath)
	if err != nil || !strings.HasPrefix(absPath, h.storagePath) {
		return echo.ErrForbidden
	}
	return c.File(absPath)
}

// DeploySkill godoc
// POST /api/v1/skills/:id/deploy
func (h *Handler) DeploySkill(c echo.Context) error {
	var skill db.Skill
	if err := h.db.First(&skill, "id = ?", c.Param("id")).Error; err != nil {
		return echo.ErrNotFound
	}

	var body struct {
		RobotIDs          []string          `json:"robot_ids"`
		RolloutPercentage int               `json:"rollout_percentage"`
		Params            map[string]string `json:"params"`
	}
	if err := c.Bind(&body); err != nil {
		return echo.ErrBadRequest
	}

	// Canary rollout: randomly subsample robots when a partial rollout is requested.
	if body.RolloutPercentage > 0 && body.RolloutPercentage < 100 && len(body.RobotIDs) > 1 {
		rand.Shuffle(len(body.RobotIDs), func(i, j int) {
			body.RobotIDs[i], body.RobotIDs[j] = body.RobotIDs[j], body.RobotIDs[i]
		})
		n := int(math.Ceil(float64(len(body.RobotIDs)) * float64(body.RolloutPercentage) / 100.0))
		if n < 1 {
			n = 1
		}
		body.RobotIDs = body.RobotIDs[:n]
	}

	params := db.StringMap(body.Params)

	var deployments []db.Deployment
	for _, robotID := range body.RobotIDs {
		dep := db.Deployment{
			ID:         db.NewID(),
			SkillID:    skill.ID,
			RobotID:    robotID,
			Status:     "pending",
			Params:     params,
			DeployedAt: time.Now(),
			UpdatedAt:  time.Now(),
		}
		h.db.Create(&dep)
		deployments = append(deployments, dep)

		// Mark robot's current skill (the gRPC heartbeat ACK will trigger the actual deploy)
		h.db.Model(&db.Robot{}).Where("id = ?", robotID).Update("current_skill", fmt.Sprintf("pending:%s", skill.ID))
	}

	return c.JSON(http.StatusOK, map[string]any{
		"deployments": deployments,
		"skill_id":    skill.ID,
	})
}

// PendingDeployParams godoc
// GET /api/v1/robots/:robot_id/pending-deploy
// Called by agents to fetch the params for their current pending deployment
// without requiring proto changes to the heartbeat command message.
func (h *Handler) PendingDeployParams(c echo.Context) error {
	robotID := c.Param("robot_id")
	var dep db.Deployment
	if err := h.db.
		Where("robot_id = ? AND status = 'pending'", robotID).
		Order("deployed_at DESC").
		First(&dep).Error; err != nil {
		return c.JSON(http.StatusOK, map[string]any{
			"skill_id": "",
			"params":   map[string]string{},
		})
	}
	return c.JSON(http.StatusOK, map[string]any{
		"skill_id": dep.SkillID,
		"params":   dep.Params,
	})
}
