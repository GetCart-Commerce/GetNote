# GetNote — System Design

## 1. Design Goals

GetNote bridges two complementary note-taking paradigms:
1. **Obsidian-style linked thought:** Plain Markdown documents connected by `[[wikilinks]]` and automatic backlinks, including unresolved (dangling) links that automatically bind once a matching note is created.
2. **Notion-style structured hierarchy:** Arbitrarily nested pages (`parent_id`) with typed `JSONB` properties editable from a clean properties bar, backed by a real relational database rather than opaque local files.

The v0.1 foundation delivers the core single-user personal workspace, persistence, backlinks, and PWA shell while laying clean relational seams for upcoming high-concurrency milestones (CRDT live editing, offline PWA sync, shared workspaces/RBAC, and full-text search + graph visualization).

## 2. Backend Module Layout

```text
backend/
  cmd/server/           # Entrypoint, env config, graceful shutdown
  internal/
    db/                 # pgx/v5 pool + embedded SQL migrations
    auth/               # Argon2id password hashing + HttpOnly session cookies
    parser/             # Deterministic [[wikilink]] extractor & slug normalizer
    notes/              # Workspace & note CRUD, cycle-safe reparenting, atomic backlinks
    httpapi/            # chi/v5 HTTP router, auth middleware, JSON handlers, SPA static server
```

## 3. PostgreSQL Schema & Invariants

Embedded SQL migrations (`backend/internal/db/migrations/`) manage all tables:

- **`users` & `sessions`:** Email/password auth with Argon2id hashes (`$argon2id$...`) and SHA-256 hashed opaque session tokens stored in `HttpOnly`, `SameSite=Lax` cookies.
- **`workspaces`:** Each user gets a personal workspace on signup (`owner_id` FK).
- **`notes`:**
  - `id UUID PRIMARY KEY`
  - `workspace_id UUID NOT NULL`
  - `parent_id UUID NULL REFERENCES notes(id) ON DELETE SET NULL`
  - `title TEXT NOT NULL`, `slug TEXT NOT NULL` (unique per workspace)
  - `content_md TEXT NOT NULL DEFAULT ''`
  - `properties JSONB NOT NULL DEFAULT '{}'::jsonb`
  - `version BIGINT NOT NULL DEFAULT 1` (incremented on every update)
  - `position INT NOT NULL DEFAULT 0`
- **`note_links`:**
  - Extracted atomically inside the same transaction whenever a note is created or updated.
  - Stores `source_note_id`, `target_slug`, optional `target_note_id`, and `alias`.
  - **Auto-resolution invariant:** When a new note is created (or its slug changes), any existing dangling `note_links` rows in the same workspace matching the new slug have `target_note_id` updated automatically.
- **`note_updates` & `note_snapshots` (CRDT-ready persistence):**
  - `note_updates(id, note_id, client_id, seq, update_blob BYTEA, created_at)` provides an append-only log per note for future CRDT delta streaming over WebSockets.
  - `note_snapshots(note_id, seq, state_blob BYTEA, updated_at)` holds compacted CRDT state checkpoints to bound replay cost on document open.

### Hierarchy Cycle Guard
When reparenting a note (`parent_id` update), the service walks the ancestor chain in PostgreSQL (`WITH RECURSIVE`) and rejects any update that would make a note its own ancestor (`400 Bad Request`).

## 4. Wikilink Parsing Rules

`internal/parser` scans Markdown content outside fenced code blocks (`` ``` ``) and inline code spans (`` ` ``):
- `[[Target Title]]` -> `target_slug = Slugify("Target Title")`, `alias = ""`
- `[[Target Title|Custom Label]]` -> `target_slug = Slugify("Target Title")`, `alias = "Custom Label"`
- Duplicate links to the same `target_slug` within a note are deduplicated while preserving first-seen order.

## 5. REST API Contract (v0.1)

| Method & Path | Purpose |
| :--- | :--- |
| `GET /healthz` | Health check (`{"app":"GetNote","status":"ok"}`) |
| `POST /api/v1/auth/signup` | Create user, personal workspace, starter Welcome note, and session cookie |
| `POST /api/v1/auth/login` | Authenticate user and set session cookie |
| `POST /api/v1/auth/logout` | Revoke session and clear cookie |
| `GET /api/v1/auth/me` | Current user and workspaces |
| `GET /api/v1/workspaces/{id}/notes` | List notes in workspace (tree metadata + version) |
| `POST /api/v1/workspaces/{id}/notes` | Create note (root or child), parse links, resolve dangling backlinks |
| `GET /api/v1/notes/{id}` | Fetch full note (`content_md`, `properties`, `version`, outgoing links) |
| `PUT /api/v1/notes/{id}` | Update title, content, properties, or `parent_id` (atomic link re-index) |
| `DELETE /api/v1/notes/{id}` | Delete note (children promote to parent or root; incoming links become dangling) |
| `GET /api/v1/notes/{id}/backlinks` | Incoming notes linking to this note + unresolved outgoing links |
