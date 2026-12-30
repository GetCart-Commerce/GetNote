package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/GetCart-Commerce/GetNote/backend/internal/auth"
	"github.com/GetCart-Commerce/GetNote/backend/internal/notes"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
)

const sessionCookieName = "gn_session"

type Config struct {
	AppURL       string
	StaticDir    string
	CookieSecure bool
}

type Server struct {
	cfg   Config
	auth  *auth.Service
	notes *notes.Service
}

func NewServer(cfg Config, authSvc *auth.Service, notesSvc *notes.Service) *Server {
	return &Server{
		cfg:   cfg,
		auth:  authSvc,
		notes: notesSvc,
	}
}

type ctxKey string

const userCtxKey ctxKey = "user"

func userFromCtx(ctx context.Context) auth.User {
	u, _ := ctx.Value(userCtxKey).(auth.User)
	return u
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int((30 * 24 * time.Hour).Seconds()),
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookieName)
		if err != nil || strings.TrimSpace(c.Value) == "" {
			writeErr(w, http.StatusUnauthorized, "authentication required")
			return
		}
		user, err := s.auth.AuthenticateSession(r.Context(), c.Value)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "invalid or expired session")
			return
		}
		ctx := context.WithValue(r.Context(), userCtxKey, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(middleware.RealIP)

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"app": "GetNote", "status": "ok"})
	})

	r.Route("/api/v1", func(r chi.Router) {
		r.Post("/auth/signup", s.handleSignup)
		r.Post("/auth/login", s.handleLogin)
		r.Post("/auth/logout", s.handleLogout)

		r.Group(func(r chi.Router) {
			r.Use(s.requireAuth)

			r.Get("/auth/me", s.handleMe)
			r.Get("/workspaces", s.handleListWorkspaces)
			r.Get("/workspaces/{workspaceID}/notes", s.handleListNotes)
			r.Post("/workspaces/{workspaceID}/notes", s.handleCreateNote)
			r.Get("/notes/{noteID}", s.handleGetNote)
			r.Put("/notes/{noteID}", s.handleUpdateNote)
			r.Delete("/notes/{noteID}", s.handleDeleteNote)
			r.Get("/notes/{noteID}/backlinks", s.handleGetBacklinks)
		})
	})

	if strings.TrimSpace(s.cfg.StaticDir) != "" {
		r.Get("/*", s.handleStatic)
	}

	return r
}

func (s *Server) handleSignup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json body")
		return
	}
	user, token, err := s.auth.Signup(r.Context(), body.Email, body.Name, body.Password)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrEmailExists):
			writeErr(w, http.StatusConflict, err.Error())
		case errors.Is(err, auth.ErrInvalidInput):
			writeErr(w, http.StatusBadRequest, err.Error())
		default:
			writeErr(w, http.StatusInternalServerError, "signup failed")
		}
		return
	}
	s.setSessionCookie(w, token)
	workspaces, _ := s.notes.ListWorkspaces(r.Context(), user.ID)
	writeJSON(w, http.StatusCreated, map[string]any{
		"user":       user,
		"workspaces": workspaces,
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json body")
		return
	}
	user, token, err := s.auth.Login(r.Context(), body.Email, body.Password)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidCreds) {
			writeErr(w, http.StatusUnauthorized, err.Error())
			return
		}
		writeErr(w, http.StatusInternalServerError, "login failed")
		return
	}
	s.setSessionCookie(w, token)
	workspaces, _ := s.notes.ListWorkspaces(r.Context(), user.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"user":       user,
		"workspaces": workspaces,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookieName); err == nil {
		_ = s.auth.Logout(r.Context(), c.Value)
	}
	s.clearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	user := userFromCtx(r.Context())
	workspaces, err := s.notes.ListWorkspaces(r.Context(), user.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "failed to load workspaces")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user":       user,
		"workspaces": workspaces,
	})
}

func (s *Server) handleListWorkspaces(w http.ResponseWriter, r *http.Request) {
	user := userFromCtx(r.Context())
	workspaces, err := s.notes.ListWorkspaces(r.Context(), user.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "failed to list workspaces")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"workspaces": workspaces})
}

func (s *Server) handleListNotes(w http.ResponseWriter, r *http.Request) {
	wsID, err := uuid.Parse(chi.URLParam(r, "workspaceID"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid workspace id")
		return
	}
	user := userFromCtx(r.Context())
	list, err := s.notes.ListNotes(r.Context(), wsID, user.ID)
	if err != nil {
		mapNotesErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"notes": list})
}

func (s *Server) handleCreateNote(w http.ResponseWriter, r *http.Request) {
	wsID, err := uuid.Parse(chi.URLParam(r, "workspaceID"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid workspace id")
		return
	}
	var in notes.CreateNoteInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json body")
		return
	}
	user := userFromCtx(r.Context())
	n, err := s.notes.CreateNote(r.Context(), wsID, user.ID, in)
	if err != nil {
		mapNotesErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, n)
}

func (s *Server) handleGetNote(w http.ResponseWriter, r *http.Request) {
	noteID, err := uuid.Parse(chi.URLParam(r, "noteID"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid note id")
		return
	}
	user := userFromCtx(r.Context())
	n, err := s.notes.GetNote(r.Context(), noteID, user.ID)
	if err != nil {
		mapNotesErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, n)
}

func (s *Server) handleUpdateNote(w http.ResponseWriter, r *http.Request) {
	noteID, err := uuid.Parse(chi.URLParam(r, "noteID"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid note id")
		return
	}
	var in notes.UpdateNoteInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json body")
		return
	}
	user := userFromCtx(r.Context())
	n, err := s.notes.UpdateNote(r.Context(), noteID, user.ID, in)
	if err != nil {
		mapNotesErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, n)
}

func (s *Server) handleDeleteNote(w http.ResponseWriter, r *http.Request) {
	noteID, err := uuid.Parse(chi.URLParam(r, "noteID"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid note id")
		return
	}
	user := userFromCtx(r.Context())
	if err := s.notes.DeleteNote(r.Context(), noteID, user.ID); err != nil {
		mapNotesErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleGetBacklinks(w http.ResponseWriter, r *http.Request) {
	noteID, err := uuid.Parse(chi.URLParam(r, "noteID"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid note id")
		return
	}
	user := userFromCtx(r.Context())
	res, err := s.notes.GetBacklinks(r.Context(), noteID, user.ID)
	if err != nil {
		mapNotesErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func mapNotesErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, notes.ErrNotFound):
		writeErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, notes.ErrForbidden):
		writeErr(w, http.StatusForbidden, err.Error())
	case errors.Is(err, notes.ErrInvalidInput), errors.Is(err, notes.ErrCycle):
		writeErr(w, http.StatusBadRequest, err.Error())
	default:
		writeErr(w, http.StatusInternalServerError, "internal server error")
	}
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	clean := filepath.Clean(strings.TrimPrefix(r.URL.Path, "/"))
	if clean == "." || clean == "" {
		clean = "index.html"
	}
	full := filepath.Join(s.cfg.StaticDir, clean)
	if st, err := os.Stat(full); err == nil && !st.IsDir() {
		http.ServeFile(w, r, full)
		return
	}
	http.ServeFile(w, r, filepath.Join(s.cfg.StaticDir, "index.html"))
}
