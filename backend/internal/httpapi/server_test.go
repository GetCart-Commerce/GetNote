package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/GetCart-Commerce/GetNote/backend/internal/auth"
	"github.com/GetCart-Commerce/GetNote/backend/internal/db"
	"github.com/GetCart-Commerce/GetNote/backend/internal/notes"
)

const defaultTestDBURL = "postgres://getnote:getnote@localhost:5440/getnote_test?sslmode=disable"

func newTestServer(t *testing.T) (*httptest.Server, func()) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = defaultTestDBURL
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("failed to connect to test postgres (%s): %v", dsn, err)
	}
	if err := db.Migrate(ctx, pool); err != nil {
		pool.Close()
		t.Fatalf("failed to migrate test postgres: %v", err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE users, sessions, workspaces, notes, note_links, note_updates, note_snapshots CASCADE`); err != nil {
		pool.Close()
		t.Fatalf("failed to truncate test tables: %v", err)
	}

	authSvc := auth.NewService(pool)
	notesSvc := notes.NewService(pool)
	srv := NewServer(Config{AppURL: "http://localhost:8081", CookieSecure: false}, authSvc, notesSvc)
	ts := httptest.NewServer(srv.Router())
	return ts, func() {
		ts.Close()
		pool.Close()
	}
}

func doJSON(t *testing.T, client *http.Client, method, url string, payload any) (*http.Response, []byte) {
	t.Helper()
	var body bytes.Buffer
	if payload != nil {
		if err := json.NewEncoder(&body).Encode(payload); err != nil {
			t.Fatalf("encode json: %v", err)
		}
	}
	req, err := http.NewRequest(method, url, &body)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("do request %s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	var out bytes.Buffer
	_, _ = out.ReadFrom(resp.Body)
	return resp, out.Bytes()
}

func TestEndToEndGetNoteHTTP(t *testing.T) {
	ts, cleanup := newTestServer(t)
	defer cleanup()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	// 1. Healthz
	resp, _ := doJSON(t, client, http.MethodGet, ts.URL+"/healthz", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("healthz status = %d, want 200", resp.StatusCode)
	}

	// 2. Signup creates user, personal workspace, and Welcome note
	resp, raw := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/auth/signup", map[string]string{
		"email":    "alice@example.com",
		"name":     "Alice",
		"password": "password123",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("signup status = %d, body = %s", resp.StatusCode, string(raw))
	}
	var signupOut struct {
		Workspaces []notes.Workspace `json:"workspaces"`
	}
	_ = json.Unmarshal(raw, &signupOut)
	if len(signupOut.Workspaces) != 1 {
		t.Fatalf("expected 1 personal workspace, got %d", len(signupOut.Workspaces))
	}
	wsID := signupOut.Workspaces[0].ID.String()

	// 3. List notes includes starter Welcome note
	resp, raw = doJSON(t, client, http.MethodGet, ts.URL+"/api/v1/workspaces/"+wsID+"/notes", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list notes status = %d", resp.StatusCode)
	}
	var listOut struct {
		Notes []notes.NoteSummary `json:"notes"`
	}
	_ = json.Unmarshal(raw, &listOut)
	if len(listOut.Notes) != 1 || listOut.Notes[0].Slug != "welcome" {
		t.Fatalf("expected starter Welcome note, got %+v", listOut.Notes)
	}
	welcomeID := listOut.Notes[0].ID

	// 4. Create child note with a dangling [[Architecture Spec]] wikilink and structured properties
	resp, raw = doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/workspaces/"+wsID+"/notes", map[string]any{
		"parent_id":  welcomeID,
		"title":      "Design Notes",
		"content_md": "See [[Architecture Spec|Arch]] and [[Welcome]].",
		"properties": map[string]any{"status": "active", "priority": "high"},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create note status = %d, body = %s", resp.StatusCode, string(raw))
	}
	var designNote notes.Note
	_ = json.Unmarshal(raw, &designNote)
	if designNote.ParentID == nil || *designNote.ParentID != welcomeID {
		t.Fatalf("expected parent_id=%s, got %v", welcomeID, designNote.ParentID)
	}
	if designNote.Properties["status"] != "active" {
		t.Fatalf("expected status=active, got %+v", designNote.Properties)
	}

	// Verify backlinks on Welcome include Design Notes
	resp, raw = doJSON(t, client, http.MethodGet, ts.URL+"/api/v1/notes/"+welcomeID.String()+"/backlinks", nil)
	var welcomeBL notes.BacklinksResponse
	_ = json.Unmarshal(raw, &welcomeBL)
	if len(welcomeBL.Backlinks) != 1 || welcomeBL.Backlinks[0].SourceNoteID != designNote.ID {
		t.Fatalf("expected backlink from Design Notes on Welcome, got %+v", welcomeBL)
	}

	// Verify Design Notes reports Architecture Spec as unresolved
	resp, raw = doJSON(t, client, http.MethodGet, ts.URL+"/api/v1/notes/"+designNote.ID.String()+"/backlinks", nil)
	var designBL notes.BacklinksResponse
	_ = json.Unmarshal(raw, &designBL)
	if len(designBL.UnresolvedLinks) != 1 || designBL.UnresolvedLinks[0].TargetSlug != "architecture-spec" {
		t.Fatalf("expected unresolved link architecture-spec, got %+v", designBL)
	}

	// 5. Creating "Architecture Spec" auto-resolves the dangling link
	resp, raw = doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/workspaces/"+wsID+"/notes", map[string]any{
		"title":      "Architecture Spec",
		"content_md": "Core architecture details.",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create Architecture Spec status = %d, body = %s", resp.StatusCode, string(raw))
	}
	var archNote notes.Note
	_ = json.Unmarshal(raw, &archNote)

	resp, raw = doJSON(t, client, http.MethodGet, ts.URL+"/api/v1/notes/"+archNote.ID.String()+"/backlinks", nil)
	var archBL notes.BacklinksResponse
	_ = json.Unmarshal(raw, &archBL)
	if len(archBL.Backlinks) != 1 || archBL.Backlinks[0].SourceNoteID != designNote.ID {
		t.Fatalf("expected auto-resolved backlink on Architecture Spec, got %+v", archBL)
	}

	// 6. Cycle guard: trying to make Welcome a child of its own child Design Notes must fail with 400
	resp, _ = doJSON(t, client, http.MethodPut, ts.URL+"/api/v1/notes/"+welcomeID.String(), map[string]any{
		"update_parent": true,
		"parent_id":     designNote.ID,
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on cycle reparent, got %d", resp.StatusCode)
	}

	// 7. Update note increments version and updates properties
	resp, raw = doJSON(t, client, http.MethodPut, ts.URL+"/api/v1/notes/"+designNote.ID.String(), map[string]any{
		"content_md": "Updated body referencing [[Architecture Spec]].",
		"properties": map[string]any{"status": "done"},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update note status = %d, body = %s", resp.StatusCode, string(raw))
	}
	var updated notes.Note
	_ = json.Unmarshal(raw, &updated)
	if updated.Version != 2 || updated.Properties["status"] != "done" {
		t.Fatalf("unexpected updated note: version=%d props=%+v", updated.Version, updated.Properties)
	}

	// 8. Delete note succeeds
	resp, _ = doJSON(t, client, http.MethodDelete, ts.URL+"/api/v1/notes/"+archNote.ID.String(), nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete note status = %d", resp.StatusCode)
	}
}
