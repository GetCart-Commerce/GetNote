# GetNote

Self-hosted, offline-friendly personal and collaborative knowledge-base PWA combining Obsidian's Markdown + `[[wikilink]]` graph model with Notion's nested page hierarchy and structured properties.

## Architecture

- **Backend**: Go 1.24 (`chi/v5`, `pgx/v5`, Argon2id session auth, deterministic `[[wikilink]]` parser, embedded PostgreSQL 16 migrations)
- **Frontend**: React 19 + TypeScript + Tailwind CSS v4 + `vite-plugin-pwa` (split Markdown editor/preview, `[[wikilink]]` autocomplete, structured properties bar, nested page tree, backlinks panel)
- **Database**: PostgreSQL 16 (normalized workspaces, hierarchical notes with `JSONB` properties, atomic `note_links` backlink index, and CRDT-ready `note_updates` / `note_snapshots` tables)

## Local Development (Without Docker)

If you have Go, Node.js, and PostgreSQL installed locally, run the full stack without Docker:

```bash
# Start local PostgreSQL (port 5440), Go backend (port 8081), and Vite dev server (port 5174)
make dev

# Or build the frontend and serve everything from the Go backend on http://localhost:8081
make dev-static

# Run backend + frontend test suites against the local PostgreSQL instance
make test

# Stop the local PostgreSQL cluster
make down
```

The runner script (`scripts/dev-local.sh`) initializes a project-local PostgreSQL cluster in `.pgdata/` (no root/sudo required), creates the `getnote` and `getnote_test` databases automatically, and uses `-mod=vendor` automatically if `backend/vendor/` is present.

## Quick Start (Docker)

```bash
cp .env.example .env
docker compose up -d --build
```

Open `http://localhost:8081`.

## Documentation

- [`DESIGN.md`](DESIGN.md) — System architecture, data model, wikilink resolution, and API contract
- [`GLOSSARY.md`](GLOSSARY.md) — Domain terminology across Go, SQL, and TypeScript
- [`docs/ROADMAP.md`](docs/ROADMAP.md) — Upcoming milestones (live CRDT collaboration, offline PWA sync, shared workspaces/RBAC, full-text search & knowledge graph)

## Environment Variables

See [`.env.example`](.env.example):
- `DATABASE_URL`: PostgreSQL 16 connection string
- `PORT`: HTTP server port (default `8081`)
- `APP_URL`: public URL (default `http://localhost:8081`)
- `COOKIE_SECURE`: set `true` behind HTTPS in production
- `STATIC_DIR`: optional built frontend directory (`web/dist`) served by the Go server

## License

MIT — see [`LICENSE`](LICENSE).