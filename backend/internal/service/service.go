package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/ckad-practice/backend/internal/models"
	"github.com/ckad-practice/backend/internal/repository"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
)

type Services struct {
	Auth    *AuthService
	Lab     *LabService
	Session *SessionService
	AI      *AIService
}

func NewServices(repos *repository.Repositories, rdb *redis.Client, provisionerURL, jwtSecret string, sessionTTL time.Duration) *Services {
	return &Services{
		Auth:    NewAuthService(repos.User, jwtSecret),
		Lab:     NewLabService(repos.Lab),
		Session: NewSessionService(repos.Session, repos.Lab, repos.Submission, rdb, provisionerURL, sessionTTL),
		AI:      NewAIService(),
	}
}

// AuthService
type AuthService struct {
	userRepo  *repository.UserRepository
	jwtSecret string
}

func NewAuthService(userRepo *repository.UserRepository, jwtSecret string) *AuthService {
	return &AuthService{userRepo: userRepo, jwtSecret: jwtSecret}
}

func (s *AuthService) Register(req *models.RegisterRequest) (*models.AuthResponse, error) {
	// Check if user exists
	existing, _ := s.userRepo.GetByEmail(req.Email)
	if existing != nil {
		return nil, errors.New("email already registered")
	}

	// Hash password
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	// Create user
	user := &models.User{
		ID:           uuid.New(),
		Email:        req.Email,
		PasswordHash: string(hash),
		Name:         req.Name,
		CreatedAt:    time.Now(),
	}

	if err := s.userRepo.Create(user); err != nil {
		return nil, err
	}

	// Generate token
	token, err := s.generateToken(user.ID)
	if err != nil {
		return nil, err
	}

	return &models.AuthResponse{Token: token, User: *user}, nil
}

func (s *AuthService) Login(req *models.LoginRequest) (*models.AuthResponse, error) {
	user, err := s.userRepo.GetByEmail(req.Email)
	if err != nil {
		return nil, errors.New("invalid credentials")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		return nil, errors.New("invalid credentials")
	}

	token, err := s.generateToken(user.ID)
	if err != nil {
		return nil, err
	}

	return &models.AuthResponse{Token: token, User: *user}, nil
}

func (s *AuthService) generateToken(userID uuid.UUID) (string, error) {
	claims := jwt.MapClaims{
		"user_id": userID.String(),
		"exp":     time.Now().Add(24 * time.Hour).Unix(),
		"iat":     time.Now().Unix(),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(s.jwtSecret))
}

// LabService
type LabService struct {
	labRepo *repository.LabRepository
}

func NewLabService(labRepo *repository.LabRepository) *LabService {
	return &LabService{labRepo: labRepo}
}

func (s *LabService) List() ([]models.Lab, error) {
	return s.labRepo.List()
}

func (s *LabService) GetByID(id uuid.UUID) (*models.Lab, error) {
	return s.labRepo.GetByID(id)
}

// SessionService
type SessionService struct {
	sessionRepo    *repository.SessionRepository
	labRepo        *repository.LabRepository
	submissionRepo *repository.SubmissionRepository
	redis          *redis.Client
	provisionerURL string
	sessionTTL     time.Duration
}

func NewSessionService(sessionRepo *repository.SessionRepository, labRepo *repository.LabRepository, submissionRepo *repository.SubmissionRepository, rdb *redis.Client, provisionerURL string, sessionTTL time.Duration) *SessionService {
	return &SessionService{
		sessionRepo:    sessionRepo,
		labRepo:        labRepo,
		submissionRepo: submissionRepo,
		redis:          rdb,
		provisionerURL: provisionerURL,
		sessionTTL:     sessionTTL,
	}
}

func (s *SessionService) Create(userID uuid.UUID, labIDStr string) (*models.CreateSessionResponse, error) {
	labID, err := uuid.Parse(labIDStr)
	if err != nil {
		return nil, errors.New("invalid lab ID")
	}

	// Get lab details
	lab, err := s.labRepo.GetByID(labID)
	if err != nil {
		return nil, errors.New("lab not found")
	}

	// Create session
	sessionID := uuid.New()
	expiresAt := time.Now().Add(time.Duration(lab.TimeLimitMinutes) * time.Minute)

	// Call provisioner to create namespace
	provReq := models.ProvisionRequest{
		SessionID:    sessionID.String(),
		LabSlug:      lab.Slug,
		TemplateYAML: lab.TemplateYAML,
		TTLMinutes:   lab.TimeLimitMinutes,
	}

	provResp, err := s.callProvisioner("/provision", provReq)
	if err != nil {
		return nil, fmt.Errorf("failed to provision namespace: %v", err)
	}

	session := &models.Session{
		ID:              sessionID,
		UserID:          userID,
		LabID:           labID,
		Namespace:       provResp.Namespace,
		Status:          "active",
		StartedAt:       time.Now(),
		ExpiresAt:       expiresAt,
		KubeconfigToken: provResp.KubeconfigToken,
	}

	if err := s.sessionRepo.Create(session); err != nil {
		return nil, err
	}

	// Cache session in Redis
	sessionJSON, _ := json.Marshal(session)
	s.redis.Set(context.Background(), "session:"+sessionID.String(), sessionJSON, s.sessionTTL)

	return &models.CreateSessionResponse{
		Session:         *session,
		KubeconfigToken: provResp.KubeconfigToken,
		Namespace:       provResp.Namespace,
		ExpiresAt:       expiresAt.Format(time.RFC3339),
	}, nil
}

func (s *SessionService) CreateAISession(userID uuid.UUID, questions []GeneratedQuestion, aiService *AIService) (*models.AISessionResponse, error) {
	// Calculate total time from questions
	totalTime := 0
	for _, q := range questions {
		totalTime += q.TimeMinutes
	}
	if totalTime < 15 {
		totalTime = 15
	}

	// Combine all checks from all questions
	var allChecks []Check
	for _, q := range questions {
		allChecks = append(allChecks, q.Checks...)
	}

	// Convert to grader format
	graderChecks := aiService.ConvertToGraderChecks(allChecks)
	graderChecksJSON, _ := json.Marshal(graderChecks)

	// Build description from all questions
	var description string
	for i, q := range questions {
		description += fmt.Sprintf("## Question %d: %s\n\n%s\n\n", i+1, q.Title, q.Description)
		if len(q.Tasks) > 0 {
			description += "### Tasks:\n"
			for _, task := range q.Tasks {
				description += fmt.Sprintf("- %s\n", task)
			}
			description += "\n"
		}
	}

	// Create session
	sessionID := uuid.New()
	expiresAt := time.Now().Add(time.Duration(totalTime) * time.Minute)

	// Call provisioner to create namespace
	provReq := models.ProvisionRequest{
		SessionID:    sessionID.String(),
		LabSlug:      "ai-generated",
		TemplateYAML: "",
		TTLMinutes:   totalTime,
	}

	provResp, err := s.callProvisioner("/provision", provReq)
	if err != nil {
		return nil, fmt.Errorf("failed to provision namespace: %v", err)
	}

	session := &models.Session{
		ID:              sessionID,
		UserID:          userID,
		Namespace:       provResp.Namespace,
		Status:          "active",
		StartedAt:       time.Now(),
		ExpiresAt:       expiresAt,
		KubeconfigToken: provResp.KubeconfigToken,
	}

	if err := s.sessionRepo.CreateAISession(session); err != nil {
		return nil, err
	}

	// Store the AI-generated questions and checks in Redis for grading
	aiSessionData := map[string]interface{}{
		"questions":     questions,
		"grader_checks": graderChecks,
		"description":   description,
	}
	aiSessionJSON, _ := json.Marshal(aiSessionData)
	s.redis.Set(context.Background(), "ai-session:"+sessionID.String(), aiSessionJSON, time.Duration(totalTime)*time.Minute)

	// Cache session in Redis
	sessionJSON, _ := json.Marshal(session)
	s.redis.Set(context.Background(), "session:"+sessionID.String(), sessionJSON, s.sessionTTL)

	// Store grader checks for this session
	s.redis.Set(context.Background(), "grader:"+sessionID.String(), graderChecksJSON, time.Duration(totalTime)*time.Minute)

	// Convert questions to response format
	respQuestions := make([]models.GeneratedQuestion, len(questions))
	for i, q := range questions {
		respQuestions[i] = models.GeneratedQuestion{
			Title:       q.Title,
			Description: q.Description,
			Tasks:       q.Tasks,
			Hints:       q.Hints,
			Difficulty:  q.Difficulty,
			TimeMinutes: q.TimeMinutes,
		}
	}

	return &models.AISessionResponse{
		Session:   *session,
		Namespace: provResp.Namespace,
		ExpiresAt: expiresAt.Format(time.RFC3339),
		Questions: respQuestions,
	}, nil
}

func (s *SessionService) GetByID(id uuid.UUID) (*models.Session, error) {
	// Try cache first
	ctx := context.Background()
	cached, err := s.redis.Get(ctx, "session:"+id.String()).Result()
	if err == nil {
		var session models.Session
		if json.Unmarshal([]byte(cached), &session) == nil {
			return &session, nil
		}
	}

	// Fall back to database
	session, err := s.sessionRepo.GetByIDSimple(id)
	if err != nil {
		return nil, err
	}

	// Get lab details (for non-AI sessions)
	if session.LabID != uuid.Nil {
		lab, _ := s.labRepo.GetByID(session.LabID)
		session.Lab = lab
	}

	return session, nil
}

func (s *SessionService) Submit(sessionID uuid.UUID) (*models.SubmitResponse, error) {
	session, err := s.sessionRepo.GetByIDSimple(sessionID)
	if err != nil {
		return nil, errors.New("session not found")
	}

	if session.Status != "active" {
		return nil, errors.New("session is not active")
	}

	// Get grader checks - from lab or Redis (for AI sessions)
	var graderChecks json.RawMessage
	if session.LabID != uuid.Nil {
		lab, err := s.labRepo.GetByID(session.LabID)
		if err != nil {
			return nil, err
		}
		graderChecks = lab.GraderChecks
	} else {
		// AI session - get grader checks from Redis
		ctx := context.Background()
		checksJSON, err := s.redis.Get(ctx, "grader:"+sessionID.String()).Result()
		if err != nil {
			return nil, errors.New("grader checks not found for AI session")
		}
		graderChecks = json.RawMessage(checksJSON)
	}

	// Create submission record
	submissionID := uuid.New()
	submission := &models.Submission{
		ID:          submissionID,
		SessionID:   sessionID,
		SubmittedAt: time.Now(),
		Feedback:    json.RawMessage(`{}`), // Initialize with empty JSON
	}
	if err := s.submissionRepo.Create(submission); err != nil {
		return nil, fmt.Errorf("failed to create submission: %v", err)
	}

	// Call grader
	gradeReq := models.GradeRequest{
		Namespace:    session.Namespace,
		GraderChecks: graderChecks,
	}

	gradeResp, err := s.callGrader(gradeReq)
	if err != nil {
		return nil, fmt.Errorf("grading failed: %v", err)
	}

	// Update submission with results
	feedbackJSON, _ := json.Marshal(gradeResp)
	submission.Score = gradeResp.Score
	submission.MaxScore = gradeResp.Max
	submission.Passed = gradeResp.Passed
	submission.Feedback = feedbackJSON
	s.submissionRepo.Update(submission)

	// Update session status
	s.sessionRepo.UpdateStatus(sessionID, "graded")

	return &models.SubmitResponse{
		SubmissionID: submissionID,
		Status:       "graded",
		Message:      fmt.Sprintf("Score: %d/%d", gradeResp.Score, gradeResp.Max),
	}, nil
}

func (s *SessionService) GetResult(sessionID uuid.UUID) (*models.Submission, error) {
	return s.submissionRepo.GetBySessionID(sessionID)
}

func (s *SessionService) Delete(sessionID uuid.UUID) error {
	session, err := s.sessionRepo.GetByIDSimple(sessionID)
	if err != nil {
		return err
	}

	// Call provisioner to delete namespace
	deleteReq := models.DeleteNamespaceRequest{
		Namespace: session.Namespace,
	}

	reqBody, _ := json.Marshal(deleteReq)
	resp, err := http.Post(s.provisionerURL+"/delete", "application/json", bytes.NewBuffer(reqBody))
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	// Update session status
	return s.sessionRepo.UpdateStatus(sessionID, "expired")
}

func (s *SessionService) GetToken(sessionID uuid.UUID) (string, string, error) {
	session, err := s.sessionRepo.GetByIDSimple(sessionID)
	if err != nil {
		return "", "", err
	}
	return session.KubeconfigToken, session.Namespace, nil
}

func (s *SessionService) callProvisioner(path string, req models.ProvisionRequest) (*models.ProvisionResponse, error) {
	reqBody, _ := json.Marshal(req)
	resp, err := http.Post(s.provisionerURL+path, "application/json", bytes.NewBuffer(reqBody))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("provisioner returned status %d", resp.StatusCode)
	}

	var provResp models.ProvisionResponse
	if err := json.NewDecoder(resp.Body).Decode(&provResp); err != nil {
		return nil, err
	}

	return &provResp, nil
}

func (s *SessionService) callGrader(req models.GradeRequest) (*models.GraderResult, error) {
	reqBody, _ := json.Marshal(req)
	resp, err := http.Post(s.provisionerURL+"/grade", "application/json", bytes.NewBuffer(reqBody))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("grader returned status %d", resp.StatusCode)
	}

	var gradeResp models.GraderResult
	if err := json.NewDecoder(resp.Body).Decode(&gradeResp); err != nil {
		return nil, err
	}

	return &gradeResp, nil
}

