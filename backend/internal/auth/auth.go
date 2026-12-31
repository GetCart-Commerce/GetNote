package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/argon2"
)

var (
	ErrEmailExists   = errors.New("email already registered")
	ErrInvalidCreds  = errors.New("invalid email or password")
	ErrInvalidInput  = errors.New("invalid input")
	ErrUnauthorized  = errors.New("unauthorized")
)

const sessionTTL = 30 * 24 * time.Hour

type User struct {
	ID        uuid.UUID `json:"id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(password), salt, 1, 64*1024, 4, 32)
	return fmt.Sprintf("argon2id$1$65536$4$%s$%s",
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash),
	), nil
}

func verifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "argon2id" {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false
	}
	actual := argon2.IDKey([]byte(password), salt, 1, 64*1024, 4, uint32(len(expected)))
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

func newSessionToken() (raw string, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(raw))
	hash = hex.EncodeToString(sum[:])
	return raw, hash, nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// Signup creates a user, their personal workspace, a starter Welcome note, and a session token.
func (s *Service) Signup(ctx context.Context, email, name, password string) (User, string, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	name = strings.TrimSpace(name)
	if email == "" || !strings.Contains(email, "@") || len(password) < 8 {
		return User{}, "", fmt.Errorf("%w: valid email and password (min 8 chars) required", ErrInvalidInput)
	}
	if name == "" {
		name = strings.Split(email, "@")[0]
	}

	pwHash, err := hashPassword(password)
	if err != nil {
		return User{}, "", err
	}

	rawToken, tokHash, err := newSessionToken()
	if err != nil {
		return User{}, "", err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return User{}, "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	userID := uuid.New()
	var user User
	err = tx.QueryRow(ctx, `
		INSERT INTO users (id, email, name, password_hash)
		VALUES ($1, $2, $3, $4)
		RETURNING id, email, name, created_at
	`, userID, email, name, pwHash).Scan(&user.ID, &user.Email, &user.Name, &user.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return User{}, "", ErrEmailExists
		}
		return User{}, "", err
	}

	wsID := uuid.New()
	if _, err := tx.Exec(ctx, `
		INSERT INTO workspaces (id, owner_id, name, slug)
		VALUES ($1, $2, $3, $4)
	`, wsID, user.ID, "Personal", "personal"); err != nil {
		return User{}, "", err
	}

	welcomeID := uuid.New()
	if _, err := tx.Exec(ctx, `
		INSERT INTO notes (id, workspace_id, parent_id, title, slug, content_md, properties, version, position)
		VALUES ($1, $2, NULL, 'Welcome', 'welcome', $3, '{"status":"draft"}'::jsonb, 1, 0)
	`, welcomeID, wsID, "# Welcome to GetNote\n\nStart writing in Markdown, organize nested pages in the sidebar, and link ideas with [[wikilinks]].\n"); err != nil {
		return User{}, "", err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO sessions (id, user_id, token_hash, expires_at)
		VALUES ($1, $2, $3, $4)
	`, uuid.New(), user.ID, tokHash, time.Now().Add(sessionTTL)); err != nil {
		return User{}, "", err
	}

	if err := tx.Commit(ctx); err != nil {
		return User{}, "", err
	}
	return user, rawToken, nil
}

func (s *Service) Login(ctx context.Context, email, password string) (User, string, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	var user User
	var pwHash string
	err := s.pool.QueryRow(ctx, `
		SELECT id, email, name, password_hash, created_at
		FROM users
		WHERE email = $1
	`, email).Scan(&user.ID, &user.Email, &user.Name, &pwHash, &user.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, "", ErrInvalidCreds
		}
		return User{}, "", err
	}
	if !verifyPassword(password, pwHash) {
		return User{}, "", ErrInvalidCreds
	}

	rawToken, tokHash, err := newSessionToken()
	if err != nil {
		return User{}, "", err
	}
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO sessions (id, user_id, token_hash, expires_at)
		VALUES ($1, $2, $3, $4)
	`, uuid.New(), user.ID, tokHash, time.Now().Add(sessionTTL)); err != nil {
		return User{}, "", err
	}
	return user, rawToken, nil
}

func (s *Service) AuthenticateSession(ctx context.Context, rawToken string) (User, error) {
	if strings.TrimSpace(rawToken) == "" {
		return User{}, ErrUnauthorized
	}
	tokHash := hashToken(rawToken)
	var user User
	err := s.pool.QueryRow(ctx, `
		SELECT u.id, u.email, u.name, u.created_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > NOW()
	`, tokHash).Scan(&user.ID, &user.Email, &user.Name, &user.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrUnauthorized
		}
		return User{}, err
	}
	return user, nil
}

func (s *Service) Logout(ctx context.Context, rawToken string) error {
	if strings.TrimSpace(rawToken) == "" {
		return nil
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, hashToken(rawToken))
	return err
}
