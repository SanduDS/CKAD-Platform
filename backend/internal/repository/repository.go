package repository

import (
	"database/sql"
	"time"

	"github.com/ckad-practice/backend/internal/models"
	"github.com/google/uuid"
)

type Repositories struct {
	User       *UserRepository
	Lab        *LabRepository
	Session    *SessionRepository
	Submission *SubmissionRepository
}

func NewRepositories(db *sql.DB) *Repositories {
	return &Repositories{
		User:       NewUserRepository(db),
		Lab:        NewLabRepository(db),
		Session:    NewSessionRepository(db),
		Submission: NewSubmissionRepository(db),
	}
}

// UserRepository
type UserRepository struct {
	db *sql.DB
}

func NewUserRepository(db *sql.DB) *UserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) Create(user *models.User) error {
	_, err := r.db.Exec(
		`INSERT INTO users (id, email, password_hash, name, created_at) VALUES ($1, $2, $3, $4, $5)`,
		user.ID, user.Email, user.PasswordHash, user.Name, user.CreatedAt,
	)
	return err
}

func (r *UserRepository) GetByEmail(email string) (*models.User, error) {
	user := &models.User{}
	err := r.db.QueryRow(
		`SELECT id, email, password_hash, name, created_at FROM users WHERE email = $1`,
		email,
	).Scan(&user.ID, &user.Email, &user.PasswordHash, &user.Name, &user.CreatedAt)
	if err != nil {
		return nil, err
	}
	return user, nil
}

func (r *UserRepository) GetByID(id uuid.UUID) (*models.User, error) {
	user := &models.User{}
	err := r.db.QueryRow(
		`SELECT id, email, password_hash, name, created_at FROM users WHERE id = $1`,
		id,
	).Scan(&user.ID, &user.Email, &user.PasswordHash, &user.Name, &user.CreatedAt)
	if err != nil {
		return nil, err
	}
	return user, nil
}

// LabRepository
type LabRepository struct {
	db *sql.DB
}

func NewLabRepository(db *sql.DB) *LabRepository {
	return &LabRepository{db: db}
}

func (r *LabRepository) List() ([]models.Lab, error) {
	rows, err := r.db.Query(
		`SELECT id, slug, title, description, difficulty, category, time_limit_minutes, created_at FROM labs ORDER BY category, difficulty`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var labs []models.Lab
	for rows.Next() {
		var lab models.Lab
		err := rows.Scan(&lab.ID, &lab.Slug, &lab.Title, &lab.Description, &lab.Difficulty, &lab.Category, &lab.TimeLimitMinutes, &lab.CreatedAt)
		if err != nil {
			return nil, err
		}
		labs = append(labs, lab)
	}
	return labs, nil
}

func (r *LabRepository) GetByID(id uuid.UUID) (*models.Lab, error) {
	lab := &models.Lab{}
	err := r.db.QueryRow(
		`SELECT id, slug, title, description, difficulty, category, time_limit_minutes, template_yaml, grader_checks, created_at FROM labs WHERE id = $1`,
		id,
	).Scan(&lab.ID, &lab.Slug, &lab.Title, &lab.Description, &lab.Difficulty, &lab.Category, &lab.TimeLimitMinutes, &lab.TemplateYAML, &lab.GraderChecks, &lab.CreatedAt)
	if err != nil {
		return nil, err
	}
	return lab, nil
}

func (r *LabRepository) GetBySlug(slug string) (*models.Lab, error) {
	lab := &models.Lab{}
	err := r.db.QueryRow(
		`SELECT id, slug, title, description, difficulty, category, time_limit_minutes, template_yaml, grader_checks, created_at FROM labs WHERE slug = $1`,
		slug,
	).Scan(&lab.ID, &lab.Slug, &lab.Title, &lab.Description, &lab.Difficulty, &lab.Category, &lab.TimeLimitMinutes, &lab.TemplateYAML, &lab.GraderChecks, &lab.CreatedAt)
	if err != nil {
		return nil, err
	}
	return lab, nil
}

// SessionRepository
type SessionRepository struct {
	db *sql.DB
}

func NewSessionRepository(db *sql.DB) *SessionRepository {
	return &SessionRepository{db: db}
}

func (r *SessionRepository) Create(session *models.Session) error {
	_, err := r.db.Exec(
		`INSERT INTO sessions (id, user_id, lab_id, namespace, status, started_at, expires_at, kubeconfig_token) 
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		session.ID, session.UserID, session.LabID, session.Namespace, session.Status, session.StartedAt, session.ExpiresAt, session.KubeconfigToken,
	)
	return err
}

func (r *SessionRepository) CreateAISession(session *models.Session) error {
	_, err := r.db.Exec(
		`INSERT INTO sessions (id, user_id, lab_id, namespace, status, started_at, expires_at, kubeconfig_token) 
		VALUES ($1, $2, NULL, $3, $4, $5, $6, $7)`,
		session.ID, session.UserID, session.Namespace, session.Status, session.StartedAt, session.ExpiresAt, session.KubeconfigToken,
	)
	return err
}

func (r *SessionRepository) GetByID(id uuid.UUID) (*models.Session, error) {
	session := &models.Session{}
	err := r.db.QueryRow(
		`SELECT s.id, s.user_id, s.lab_id, s.namespace, s.status, s.started_at, s.expires_at, s.kubeconfig_token,
		        l.id, l.slug, l.title, l.description, l.difficulty, l.category, l.time_limit_minutes
		FROM sessions s
		JOIN labs l ON s.lab_id = l.id
		WHERE s.id = $1`,
		id,
	).Scan(&session.ID, &session.UserID, &session.LabID, &session.Namespace, &session.Status, &session.StartedAt, &session.ExpiresAt, &session.KubeconfigToken,
		&session.Lab.ID, &session.Lab.Slug, &session.Lab.Title, &session.Lab.Description, &session.Lab.Difficulty, &session.Lab.Category, &session.Lab.TimeLimitMinutes)
	if err != nil {
		return nil, err
	}
	return session, nil
}

func (r *SessionRepository) GetByIDSimple(id uuid.UUID) (*models.Session, error) {
	session := &models.Session{}
	var labID *uuid.UUID
	err := r.db.QueryRow(
		`SELECT id, user_id, lab_id, namespace, status, started_at, expires_at, kubeconfig_token FROM sessions WHERE id = $1`,
		id,
	).Scan(&session.ID, &session.UserID, &labID, &session.Namespace, &session.Status, &session.StartedAt, &session.ExpiresAt, &session.KubeconfigToken)
	if err != nil {
		return nil, err
	}
	if labID != nil {
		session.LabID = *labID
	}
	return session, nil
}

func (r *SessionRepository) UpdateStatus(id uuid.UUID, status string) error {
	_, err := r.db.Exec(`UPDATE sessions SET status = $1 WHERE id = $2`, status, id)
	return err
}

func (r *SessionRepository) GetActiveByUserID(userID uuid.UUID) ([]models.Session, error) {
	rows, err := r.db.Query(
		`SELECT id, user_id, lab_id, namespace, status, started_at, expires_at FROM sessions WHERE user_id = $1 AND status = 'active'`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sessions []models.Session
	for rows.Next() {
		var s models.Session
		var labID *uuid.UUID
		err := rows.Scan(&s.ID, &s.UserID, &labID, &s.Namespace, &s.Status, &s.StartedAt, &s.ExpiresAt)
		if err != nil {
			return nil, err
		}
		if labID != nil {
			s.LabID = *labID
		}
		sessions = append(sessions, s)
	}
	return sessions, nil
}

func (r *SessionRepository) GetExpired() ([]models.Session, error) {
	rows, err := r.db.Query(
		`SELECT id, namespace FROM sessions WHERE status = 'active' AND expires_at < $1`,
		time.Now(),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sessions []models.Session
	for rows.Next() {
		var s models.Session
		err := rows.Scan(&s.ID, &s.Namespace)
		if err != nil {
			return nil, err
		}
		sessions = append(sessions, s)
	}
	return sessions, nil
}

// SubmissionRepository
type SubmissionRepository struct {
	db *sql.DB
}

func NewSubmissionRepository(db *sql.DB) *SubmissionRepository {
	return &SubmissionRepository{db: db}
}

func (r *SubmissionRepository) Create(sub *models.Submission) error {
	_, err := r.db.Exec(
		`INSERT INTO submissions (id, session_id, submitted_at, score, max_score, passed, feedback, grader_job_name) 
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		sub.ID, sub.SessionID, sub.SubmittedAt, sub.Score, sub.MaxScore, sub.Passed, sub.Feedback, sub.GraderJobName,
	)
	return err
}

func (r *SubmissionRepository) GetBySessionID(sessionID uuid.UUID) (*models.Submission, error) {
	sub := &models.Submission{}
	err := r.db.QueryRow(
		`SELECT id, session_id, submitted_at, score, max_score, passed, feedback, grader_job_name 
		FROM submissions WHERE session_id = $1 ORDER BY submitted_at DESC LIMIT 1`,
		sessionID,
	).Scan(&sub.ID, &sub.SessionID, &sub.SubmittedAt, &sub.Score, &sub.MaxScore, &sub.Passed, &sub.Feedback, &sub.GraderJobName)
	if err != nil {
		return nil, err
	}
	return sub, nil
}

func (r *SubmissionRepository) Update(sub *models.Submission) error {
	_, err := r.db.Exec(
		`UPDATE submissions SET score = $1, max_score = $2, passed = $3, feedback = $4 WHERE id = $5`,
		sub.Score, sub.MaxScore, sub.Passed, sub.Feedback, sub.ID,
	)
	return err
}


