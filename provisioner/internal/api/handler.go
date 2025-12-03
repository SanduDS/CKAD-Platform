package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ckad-practice/provisioner/internal/k8s"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	k8sClient *k8s.Client
	config    *Config
}

type Config struct {
	ServerPort          string
	DefaultTTLMinutes   int
	MaxPodsPerNamespace int
	MaxCPUPerNamespace  string
	MaxMemPerNamespace  string
}

func NewHandler(k8sClient *k8s.Client, cfg interface{}) *Handler {
	// Type assert the config
	config := &Config{
		DefaultTTLMinutes:   30,
		MaxPodsPerNamespace: 10,
		MaxCPUPerNamespace:  "2",
		MaxMemPerNamespace:  "2Gi",
	}
	return &Handler{k8sClient: k8sClient, config: config}
}

type ProvisionRequest struct {
	SessionID    string `json:"session_id"`
	LabSlug      string `json:"lab_slug"`
	TemplateYAML string `json:"template_yaml"`
	TTLMinutes   int    `json:"ttl_minutes"`
}

type ProvisionResponse struct {
	Namespace       string `json:"namespace"`
	KubeconfigToken string `json:"kubeconfig_token"`
	ExpiresAt       string `json:"expires_at"`
}

type DeleteRequest struct {
	Namespace string `json:"namespace"`
	SessionID string `json:"session_id"`
}

type GradeRequest struct {
	Namespace    string          `json:"namespace"`
	GraderChecks json.RawMessage `json:"grader_checks"`
}

type GradeResponse struct {
	Checks   []CheckResult `json:"checks"`
	Score    int           `json:"score"`
	MaxScore int           `json:"max_score"`
	Passed   bool          `json:"passed"`
}

type CheckResult struct {
	ID      string `json:"id"`
	Passed  bool   `json:"passed"`
	Message string `json:"message"`
	Points  int    `json:"points"`
}

func (h *Handler) Provision(c *gin.Context) {
	var req ProvisionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ctx := context.Background()
	namespace := fmt.Sprintf("labs-%s", req.SessionID[:8])
	ttl := req.TTLMinutes
	if ttl == 0 {
		ttl = h.config.DefaultTTLMinutes
	}

	// Create namespace
	if err := h.k8sClient.CreateNamespace(ctx, namespace, ttl); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to create namespace: %v", err)})
		return
	}

	// Create resource quota
	if err := h.k8sClient.CreateResourceQuota(ctx, namespace, h.config.MaxPodsPerNamespace, h.config.MaxCPUPerNamespace, h.config.MaxMemPerNamespace); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to create quota: %v", err)})
		return
	}

	// Create limit range
	if err := h.k8sClient.CreateLimitRange(ctx, namespace); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to create limit range: %v", err)})
		return
	}

	// Create lab user RBAC
	if err := h.k8sClient.CreateLabUserRBAC(ctx, namespace); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to create RBAC: %v", err)})
		return
	}

	// Create ServiceAccount token
	token, err := h.k8sClient.CreateServiceAccountToken(ctx, namespace, ttl)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to create token: %v", err)})
		return
	}

	// Create terminal pod in separate namespace (ckad-terminals)
	// This keeps the user's lab namespace clean
	if err := h.k8sClient.CreateTerminalPod(ctx, req.SessionID[:8], namespace, token); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to create terminal: %v", err)})
		return
	}

	// Apply lab template YAML
	if req.TemplateYAML != "" {
		if err := h.k8sClient.ApplyYAML(ctx, namespace, req.TemplateYAML); err != nil {
			// Log but don't fail - template might be empty or optional
			fmt.Printf("Warning: failed to apply template: %v\n", err)
		}
	}

	expiresAt := time.Now().Add(time.Duration(ttl) * time.Minute)

	c.JSON(http.StatusOK, ProvisionResponse{
		Namespace:       namespace,
		KubeconfigToken: token,
		ExpiresAt:       expiresAt.Format(time.RFC3339),
	})
}

func (h *Handler) Delete(c *gin.Context) {
	var req DeleteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ctx := context.Background()

	// Extract session ID from namespace name (labs-XXXXXXXX -> XXXXXXXX)
	sessionID := strings.TrimPrefix(req.Namespace, "labs-")
	if req.SessionID != "" {
		sessionID = req.SessionID[:8]
	}

	// Delete terminal pod from ckad-terminals namespace
	if err := h.k8sClient.DeleteTerminalPod(ctx, sessionID); err != nil {
		fmt.Printf("Warning: failed to delete terminal pod: %v\n", err)
	}

	// Delete the lab namespace
	if err := h.k8sClient.DeleteNamespace(ctx, req.Namespace); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to delete namespace: %v", err)})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "namespace deleted"})
}

func (h *Handler) Grade(c *gin.Context) {
	var req GradeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Parse grader checks
	var checksConfig struct {
		Checks        []Check `json:"checks"`
		MaxScore      int     `json:"max_score"`
		PassThreshold int     `json:"pass_threshold"`
	}
	if err := json.Unmarshal(req.GraderChecks, &checksConfig); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid grader checks format"})
		return
	}

	ctx := context.Background()
	grader := NewGrader(h.k8sClient)

	var results []CheckResult
	totalScore := 0

	for _, check := range checksConfig.Checks {
		result := grader.RunCheck(ctx, req.Namespace, check)
		results = append(results, result)
		if result.Passed {
			totalScore += result.Points
		}
	}

	passed := totalScore >= checksConfig.PassThreshold

	c.JSON(http.StatusOK, GradeResponse{
		Checks:   results,
		Score:    totalScore,
		MaxScore: checksConfig.MaxScore,
		Passed:   passed,
	})
}
