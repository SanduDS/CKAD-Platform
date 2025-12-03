package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type User struct {
	ID           uuid.UUID `json:"id"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	Name         string    `json:"name"`
	CreatedAt    time.Time `json:"created_at"`
}

type Lab struct {
	ID               uuid.UUID       `json:"id"`
	Slug             string          `json:"slug"`
	Title            string          `json:"title"`
	Description      string          `json:"description"`
	Difficulty       string          `json:"difficulty"`
	Category         string          `json:"category"`
	TimeLimitMinutes int             `json:"time_limit_minutes"`
	TemplateYAML     string          `json:"template_yaml,omitempty"`
	GraderChecks     json.RawMessage `json:"grader_checks,omitempty"`
	CreatedAt        time.Time       `json:"created_at"`
}

type Session struct {
	ID              uuid.UUID `json:"id"`
	UserID          uuid.UUID `json:"user_id"`
	LabID           uuid.UUID `json:"lab_id"`
	Namespace       string    `json:"namespace"`
	Status          string    `json:"status"` // active, submitted, graded, expired
	StartedAt       time.Time `json:"started_at"`
	ExpiresAt       time.Time `json:"expires_at"`
	KubeconfigToken string    `json:"kubeconfig_token,omitempty"`
	Lab             *Lab      `json:"lab,omitempty"`
}

type Submission struct {
	ID            uuid.UUID       `json:"id"`
	SessionID     uuid.UUID       `json:"session_id"`
	SubmittedAt   time.Time       `json:"submitted_at"`
	Score         int             `json:"score"`
	MaxScore      int             `json:"max_score"`
	Passed        bool            `json:"passed"`
	Feedback      json.RawMessage `json:"feedback"`
	GraderJobName string          `json:"grader_job_name,omitempty"`
}

// Request/Response types
type RegisterRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=6"`
	Name     string `json:"name" binding:"required"`
}

type LoginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

type AuthResponse struct {
	Token string `json:"token"`
	User  User   `json:"user"`
}

type CreateSessionRequest struct {
	LabID string `json:"lab_id" binding:"required"`
}

type CreateAISessionRequest struct {
	Category      string `json:"category"`       // pods, deployments, services, etc.
	QuestionCount int    `json:"question_count"` // default 2
}

type AISessionResponse struct {
	Session   Session            `json:"session"`
	Namespace string             `json:"namespace"`
	ExpiresAt string             `json:"expires_at"`
	Questions []GeneratedQuestion `json:"questions"`
}

type GeneratedQuestion struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Tasks       []string `json:"tasks"`
	Hints       []string `json:"hints"`
	Difficulty  string   `json:"difficulty"`
	TimeMinutes int      `json:"time_minutes"`
}

type CreateSessionResponse struct {
	Session         Session `json:"session"`
	KubeconfigToken string  `json:"kubeconfig_token"`
	Namespace       string  `json:"namespace"`
	ExpiresAt       string  `json:"expires_at"`
}

type SubmitResponse struct {
	SubmissionID uuid.UUID `json:"submission_id"`
	Status       string    `json:"status"`
	Message      string    `json:"message"`
}

type GraderResult struct {
	Checks []CheckResult `json:"checks"`
	Score  int           `json:"score"`
	Max    int           `json:"max_score"`
	Passed bool          `json:"passed"`
}

type CheckResult struct {
	ID      string `json:"id"`
	Passed  bool   `json:"passed"`
	Message string `json:"message"`
	Points  int    `json:"points"`
}

// Provisioner types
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

type DeleteNamespaceRequest struct {
	Namespace string `json:"namespace"`
}

type GradeRequest struct {
	Namespace    string          `json:"namespace"`
	GraderChecks json.RawMessage `json:"grader_checks"`
}


