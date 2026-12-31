package notes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/GetCart-Commerce/GetNote/backend/internal/parser"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrForbidden    = errors.New("forbidden")
	ErrInvalidInput = errors.New("invalid input")
	ErrCycle        = errors.New("reparenting would create a cycle")
)

type Workspace struct {
	ID        uuid.UUID `json:"id"`
	OwnerID   uuid.UUID `json:"owner_id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	CreatedAt time.Time `json:"created_at"`
}

type NoteSummary struct {
	ID          uuid.UUID  `json:"id"`
	WorkspaceID uuid.UUID  `json:"workspace_id"`
	ParentID    *uuid.UUID `json:"parent_id"`
	Title       string     `json:"title"`
	Slug        string     `json:"slug"`
	Version     int64      `json:"version"`
	Position    int        `json:"position"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type OutgoingLink struct {
	TargetSlug   string     `json:"target_slug"`
	TargetNoteID *uuid.UUID `json:"target_note_id"`
	TargetTitle  string     `json:"target_title,omitempty"`
	Alias        string     `json:"alias,omitempty"`
}

type Backlink struct {
	SourceNoteID uuid.UUID `json:"source_note_id"`
	SourceTitle  string    `json:"source_title"`
	SourceSlug   string    `json:"source_slug"`
	Alias        string    `json:"alias,omitempty"`
}

type Note struct {
	ID            uuid.UUID              `json:"id"`
	WorkspaceID   uuid.UUID              `json:"workspace_id"`
	ParentID      *uuid.UUID             `json:"parent_id"`
	Title         string                 `json:"title"`
	Slug          string                 `json:"slug"`
	ContentMD     string                 `json:"content_md"`
	Properties    map[string]any         `json:"properties"`
	Version       int64                  `json:"version"`
	Position      int                    `json:"position"`
	OutgoingLinks []OutgoingLink         `json:"outgoing_links"`
	CreatedAt     time.Time              `json:"created_at"`
	UpdatedAt     time.Time              `json:"updated_at"`
}

type BacklinksResponse struct {
	Backlinks       []Backlink     `json:"backlinks"`
	UnresolvedLinks []OutgoingLink `json:"unresolved_links"`
}

type CreateNoteInput struct {
	ParentID   *uuid.UUID     `json:"parent_id"`
	Title      string         `json:"title"`
	ContentMD  string         `json:"content_md"`
	Properties map[string]any `json:"properties"`
}

type UpdateNoteInput struct {
	Title          *string        `json:"title"`
	ContentMD      *string        `json:"content_md"`
	Properties     map[string]any `json:"properties"`
	UpdateParent   bool           `json:"update_parent"`
	ParentID       *uuid.UUID     `json:"parent_id"`
	Position       *int           `json:"position"`
}

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

func (s *Service) ListWorkspaces(ctx context.Context, userID uuid.UUID) ([]Workspace, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, owner_id, name, slug, created_at
		FROM workspaces
		WHERE owner_id = $1
		ORDER BY created_at ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Workspace{}
	for rows.Next() {
		var w Workspace
		if err := rows.Scan(&w.ID, &w.OwnerID, &w.Name, &w.Slug, &w.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *Service) assertWorkspaceOwner(ctx context.Context, workspaceID, userID uuid.UUID) error {
	var ownerID uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT owner_id FROM workspaces WHERE id = $1`, workspaceID).Scan(&ownerID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if ownerID != userID {
		return ErrForbidden
	}
	return nil
}

func (s *Service) ListNotes(ctx context.Context, workspaceID, userID uuid.UUID) ([]NoteSummary, error) {
	if err := s.assertWorkspaceOwner(ctx, workspaceID, userID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, workspace_id, parent_id, title, slug, version, position, updated_at
		FROM notes
		WHERE workspace_id = $1
		ORDER BY position ASC, created_at ASC
	`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []NoteSummary{}
	for rows.Next() {
		var n NoteSummary
		if err := rows.Scan(&n.ID, &n.WorkspaceID, &n.ParentID, &n.Title, &n.Slug, &n.Version, &n.Position, &n.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func uniqueSlugTx(ctx context.Context, tx pgx.Tx, workspaceID uuid.UUID, base string, excludeID *uuid.UUID) (string, error) {
	slug := parser.Slugify(base)
	for i := 0; i < 1000; i++ {
		candidate := slug
		if i > 0 {
			candidate = fmt.Sprintf("%s-%d", slug, i+1)
		}
		var exists bool
		var err error
		if excludeID != nil {
			err = tx.QueryRow(ctx, `
				SELECT EXISTS(SELECT 1 FROM notes WHERE workspace_id = $1 AND slug = $2 AND id <> $3)
			`, workspaceID, candidate, *excludeID).Scan(&exists)
		} else {
			err = tx.QueryRow(ctx, `
				SELECT EXISTS(SELECT 1 FROM notes WHERE workspace_id = $1 AND slug = $2)
			`, workspaceID, candidate).Scan(&exists)
		}
		if err != nil {
			return "", err
		}
		if !exists {
			return candidate, nil
		}
	}
	return fmt.Sprintf("%s-%s", slug, uuid.NewString()[:8]), nil
}

func syncLinksTx(ctx context.Context, tx pgx.Tx, workspaceID, sourceNoteID uuid.UUID, contentMD string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM note_links WHERE source_note_id = $1`, sourceNoteID); err != nil {
		return err
	}
	links := parser.ExtractWikilinks(contentMD)
	for _, l := range links {
		var targetID *uuid.UUID
		var foundID uuid.UUID
		err := tx.QueryRow(ctx, `
			SELECT id FROM notes WHERE workspace_id = $1 AND slug = $2
		`, workspaceID, l.TargetSlug).Scan(&foundID)
		if err == nil {
			targetID = &foundID
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO note_links (id, workspace_id, source_note_id, target_slug, target_note_id, alias)
			VALUES ($1, $2, $3, $4, $5, $6)
		`, uuid.New(), workspaceID, sourceNoteID, l.TargetSlug, targetID, l.Alias); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) CreateNote(ctx context.Context, workspaceID, userID uuid.UUID, in CreateNoteInput) (Note, error) {
	if err := s.assertWorkspaceOwner(ctx, workspaceID, userID); err != nil {
		return Note{}, err
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = "Untitled"
	}
	props := in.Properties
	if props == nil {
		props = map[string]any{}
	}
	propsJSON, err := json.Marshal(props)
	if err != nil {
		return Note{}, fmt.Errorf("%w: invalid properties", ErrInvalidInput)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Note{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if in.ParentID != nil {
		var parentWS uuid.UUID
		err := tx.QueryRow(ctx, `SELECT workspace_id FROM notes WHERE id = $1`, *in.ParentID).Scan(&parentWS)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return Note{}, fmt.Errorf("%w: parent note not found", ErrInvalidInput)
			}
			return Note{}, err
		}
		if parentWS != workspaceID {
			return Note{}, fmt.Errorf("%w: parent note belongs to a different workspace", ErrInvalidInput)
		}
	}

	slug, err := uniqueSlugTx(ctx, tx, workspaceID, title, nil)
	if err != nil {
		return Note{}, err
	}

	noteID := uuid.New()
	var n Note
	var rawProps []byte
	err = tx.QueryRow(ctx, `
		INSERT INTO notes (id, workspace_id, parent_id, title, slug, content_md, properties, version, position)
		VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, 1, 0)
		RETURNING id, workspace_id, parent_id, title, slug, content_md, properties, version, position, created_at, updated_at
	`, noteID, workspaceID, in.ParentID, title, slug, in.ContentMD, string(propsJSON)).Scan(
		&n.ID, &n.WorkspaceID, &n.ParentID, &n.Title, &n.Slug, &n.ContentMD, &rawProps, &n.Version, &n.Position, &n.CreatedAt, &n.UpdatedAt,
	)
	if err != nil {
		return Note{}, err
	}
	_ = json.Unmarshal(rawProps, &n.Properties)
	if n.Properties == nil {
		n.Properties = map[string]any{}
	}

	// Auto-resolve any existing dangling links targeting this new note's slug.
	if _, err := tx.Exec(ctx, `
		UPDATE note_links
		SET target_note_id = $1
		WHERE workspace_id = $2 AND target_slug = $3 AND target_note_id IS NULL
	`, n.ID, workspaceID, n.Slug); err != nil {
		return Note{}, err
	}

	if err := syncLinksTx(ctx, tx, workspaceID, n.ID, n.ContentMD); err != nil {
		return Note{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Note{}, err
	}

	n.OutgoingLinks, err = s.listOutgoingLinks(ctx, n.ID)
	if err != nil {
		return Note{}, err
	}
	return n, nil
}

func (s *Service) listOutgoingLinks(ctx context.Context, noteID uuid.UUID) ([]OutgoingLink, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT l.target_slug, l.target_note_id, COALESCE(t.title, ''), l.alias
		FROM note_links l
		LEFT JOIN notes t ON t.id = l.target_note_id
		WHERE l.source_note_id = $1
		ORDER BY l.created_at ASC
	`, noteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []OutgoingLink{}
	for rows.Next() {
		var l OutgoingLink
		if err := rows.Scan(&l.TargetSlug, &l.TargetNoteID, &l.TargetTitle, &l.Alias); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Service) GetNote(ctx context.Context, noteID, userID uuid.UUID) (Note, error) {
	var n Note
	var ownerID uuid.UUID
	var rawProps []byte
	err := s.pool.QueryRow(ctx, `
		SELECT n.id, n.workspace_id, n.parent_id, n.title, n.slug, n.content_md, n.properties, n.version, n.position, n.created_at, n.updated_at, w.owner_id
		FROM notes n
		JOIN workspaces w ON w.id = n.workspace_id
		WHERE n.id = $1
	`, noteID).Scan(
		&n.ID, &n.WorkspaceID, &n.ParentID, &n.Title, &n.Slug, &n.ContentMD, &rawProps, &n.Version, &n.Position, &n.CreatedAt, &n.UpdatedAt, &ownerID,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Note{}, ErrNotFound
		}
		return Note{}, err
	}
	if ownerID != userID {
		return Note{}, ErrForbidden
	}
	_ = json.Unmarshal(rawProps, &n.Properties)
	if n.Properties == nil {
		n.Properties = map[string]any{}
	}
	n.OutgoingLinks, err = s.listOutgoingLinks(ctx, n.ID)
	if err != nil {
		return Note{}, err
	}
	return n, nil
}

func checkCycleTx(ctx context.Context, tx pgx.Tx, noteID, newParentID uuid.UUID) error {
	if noteID == newParentID {
		return ErrCycle
	}
	var isCycle bool
	err := tx.QueryRow(ctx, `
		WITH RECURSIVE ancestors AS (
			SELECT id, parent_id FROM notes WHERE id = $1
			UNION ALL
			SELECT n.id, n.parent_id FROM notes n
			JOIN ancestors a ON n.id = a.parent_id
		)
		SELECT EXISTS(SELECT 1 FROM ancestors WHERE id = $2)
	`, newParentID, noteID).Scan(&isCycle)
	if err != nil {
		return err
	}
	if isCycle {
		return ErrCycle
	}
	return nil
}

func (s *Service) UpdateNote(ctx context.Context, noteID, userID uuid.UUID, in UpdateNoteInput) (Note, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Note{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var cur Note
	var ownerID uuid.UUID
	var rawProps []byte
	err = tx.QueryRow(ctx, `
		SELECT n.id, n.workspace_id, n.parent_id, n.title, n.slug, n.content_md, n.properties, n.version, n.position, n.created_at, n.updated_at, w.owner_id
		FROM notes n
		JOIN workspaces w ON w.id = n.workspace_id
		WHERE n.id = $1
		FOR UPDATE
	`, noteID).Scan(
		&cur.ID, &cur.WorkspaceID, &cur.ParentID, &cur.Title, &cur.Slug, &cur.ContentMD, &rawProps, &cur.Version, &cur.Position, &cur.CreatedAt, &cur.UpdatedAt, &ownerID,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Note{}, ErrNotFound
		}
		return Note{}, err
	}
	if ownerID != userID {
		return Note{}, ErrForbidden
	}
	_ = json.Unmarshal(rawProps, &cur.Properties)
	if cur.Properties == nil {
		cur.Properties = map[string]any{}
	}

	newTitle := cur.Title
	newSlug := cur.Slug
	slugChanged := false
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if t == "" {
			t = "Untitled"
		}
		if t != cur.Title {
			newTitle = t
			newSlug, err = uniqueSlugTx(ctx, tx, cur.WorkspaceID, newTitle, &cur.ID)
			if err != nil {
				return Note{}, err
			}
			slugChanged = newSlug != cur.Slug
		}
	}

	newContent := cur.ContentMD
	if in.ContentMD != nil {
		newContent = *in.ContentMD
	}

	newProps := cur.Properties
	if in.Properties != nil {
		newProps = in.Properties
	}
	propsJSON, err := json.Marshal(newProps)
	if err != nil {
		return Note{}, fmt.Errorf("%w: invalid properties", ErrInvalidInput)
	}

	newParentID := cur.ParentID
	if in.UpdateParent {
		if in.ParentID != nil {
			var parentWS uuid.UUID
			err := tx.QueryRow(ctx, `SELECT workspace_id FROM notes WHERE id = $1`, *in.ParentID).Scan(&parentWS)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return Note{}, fmt.Errorf("%w: parent note not found", ErrInvalidInput)
				}
				return Note{}, err
			}
			if parentWS != cur.WorkspaceID {
				return Note{}, fmt.Errorf("%w: parent note in different workspace", ErrInvalidInput)
			}
			if err := checkCycleTx(ctx, tx, cur.ID, *in.ParentID); err != nil {
				return Note{}, err
			}
		}
		newParentID = in.ParentID
	}

	newPos := cur.Position
	if in.Position != nil {
		newPos = *in.Position
	}

	var updated Note
	var outProps []byte
	err = tx.QueryRow(ctx, `
		UPDATE notes
		SET title = $1,
		    slug = $2,
		    content_md = $3,
		    properties = $4::jsonb,
		    parent_id = $5,
		    position = $6,
		    version = version + 1,
		    updated_at = NOW()
		WHERE id = $7
		RETURNING id, workspace_id, parent_id, title, slug, content_md, properties, version, position, created_at, updated_at
	`, newTitle, newSlug, newContent, string(propsJSON), newParentID, newPos, cur.ID).Scan(
		&updated.ID, &updated.WorkspaceID, &updated.ParentID, &updated.Title, &updated.Slug, &updated.ContentMD, &outProps, &updated.Version, &updated.Position, &updated.CreatedAt, &updated.UpdatedAt,
	)
	if err != nil {
		return Note{}, err
	}
	_ = json.Unmarshal(outProps, &updated.Properties)
	if updated.Properties == nil {
		updated.Properties = map[string]any{}
	}

	if slugChanged {
		// Unlink old slug references if they pointed to this note, then resolve any dangling links matching the new slug.
		if _, err := tx.Exec(ctx, `
			UPDATE note_links SET target_note_id = NULL
			WHERE workspace_id = $1 AND target_note_id = $2 AND target_slug <> $3
		`, cur.WorkspaceID, cur.ID, updated.Slug); err != nil {
			return Note{}, err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE note_links SET target_note_id = $1
			WHERE workspace_id = $2 AND target_slug = $3 AND target_note_id IS NULL
		`, cur.ID, cur.WorkspaceID, updated.Slug); err != nil {
			return Note{}, err
		}
	}

	if err := syncLinksTx(ctx, tx, cur.WorkspaceID, cur.ID, updated.ContentMD); err != nil {
		return Note{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Note{}, err
	}

	updated.OutgoingLinks, err = s.listOutgoingLinks(ctx, updated.ID)
	if err != nil {
		return Note{}, err
	}
	return updated, nil
}

func (s *Service) DeleteNote(ctx context.Context, noteID, userID uuid.UUID) error {
	var ownerID uuid.UUID
	err := s.pool.QueryRow(ctx, `
		SELECT w.owner_id
		FROM notes n
		JOIN workspaces w ON w.id = n.workspace_id
		WHERE n.id = $1
	`, noteID).Scan(&ownerID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if ownerID != userID {
		return ErrForbidden
	}
	_, err = s.pool.Exec(ctx, `DELETE FROM notes WHERE id = $1`, noteID)
	return err
}

func (s *Service) GetBacklinks(ctx context.Context, noteID, userID uuid.UUID) (BacklinksResponse, error) {
	if _, err := s.GetNote(ctx, noteID, userID); err != nil {
		return BacklinksResponse{}, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT n.id, n.title, n.slug, l.alias
		FROM note_links l
		JOIN notes n ON n.id = l.source_note_id
		WHERE l.target_note_id = $1
		ORDER BY n.updated_at DESC
	`, noteID)
	if err != nil {
		return BacklinksResponse{}, err
	}
	defer rows.Close()

	backlinks := []Backlink{}
	for rows.Next() {
		var b Backlink
		if err := rows.Scan(&b.SourceNoteID, &b.SourceTitle, &b.SourceSlug, &b.Alias); err != nil {
			return BacklinksResponse{}, err
		}
		backlinks = append(backlinks, b)
	}
	if err := rows.Err(); err != nil {
		return BacklinksResponse{}, err
	}

	outgoing, err := s.listOutgoingLinks(ctx, noteID)
	if err != nil {
		return BacklinksResponse{}, err
	}
	unresolved := []OutgoingLink{}
	for _, l := range outgoing {
		if l.TargetNoteID == nil {
			unresolved = append(unresolved, l)
		}
	}

	return BacklinksResponse{
		Backlinks:       backlinks,
		UnresolvedLinks: unresolved,
	}, nil
}
