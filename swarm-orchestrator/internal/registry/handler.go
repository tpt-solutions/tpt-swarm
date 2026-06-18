package registry

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/labstack/echo/v4"
	"gorm.io/gorm"

	"github.com/tpt-swarm/swarm-orchestrator/internal/db"
)

type Handler struct {
	db           *gorm.DB
	storagePath  string
}

func NewHandler(database *gorm.DB, storagePath string) *Handler {
	os.MkdirAll(storagePath, 0755)
	return &Handler{db: database, storagePath: storagePath}
}

func (h *Handler) Register(e *echo.Echo) {
	v1 := e.Group("/api/v1")
	v1.GET("/skills", h.ListSkills)
	v1.POST("/skills", h.UploadSkill)
	v1.GET("/skills/:id", h.GetSkill)
	v1.GET("/skills/:id/download", h.DownloadSkill)
	v1.POST("/skills/:id/deploy", h.DeploySkill)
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
	n, err := io.Copy(dst, src)
	if err != nil {
		return echo.ErrInternalServerError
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
	return c.File(skill.ONNXPath)
}

// DeploySkill godoc
// POST /api/v1/skills/:id/deploy
func (h *Handler) DeploySkill(c echo.Context) error {
	var skill db.Skill
	if err := h.db.First(&skill, "id = ?", c.Param("id")).Error; err != nil {
		return echo.ErrNotFound
	}

	var body struct {
		RobotIDs []string `json:"robot_ids"`
	}
	if err := c.Bind(&body); err != nil {
		return echo.ErrBadRequest
	}

	var deployments []db.Deployment
	for _, robotID := range body.RobotIDs {
		dep := db.Deployment{
			ID:         db.NewID(),
			SkillID:    skill.ID,
			RobotID:    robotID,
			Status:     "pending",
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
