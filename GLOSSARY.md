# GetNote — Domain Glossary

Consistent vocabulary used across PostgreSQL tables, Go packages, API payloads, and React components.

| Term | Definition |
| :--- | :--- |
| **Workspace** | Top-level container isolating notes, slugs, and links. Every user receives a personal workspace on signup. |
| **Note** | A Markdown document belonging to a workspace, optionally nested under a parent note, with structured `properties` and a monotonic `version`. |
| **Slug** | URL- and link-safe normalized identifier derived from a note's title (lowercase ASCII kebab-case, unique within a workspace). Used as the canonical target key for `[[wikilinks]]`. |
| **Parent / Child Note** | Hierarchical relationship via `notes.parent_id`. A note with `parent_id IS NULL` is a root note in the workspace tree. |
| **Property** | A typed key-value metadata entry stored in `notes.properties` (`JSONB`), managed via the UI properties bar (e.g. `status`, `category`, `priority`, `due_date`). |
| **Wikilink** | An inline Markdown reference of the form `[[Target Title]]` or `[[Target Title|Display Alias]]` parsed on save into `note_links`. |
| **Dangling Link** | A `note_links` entry whose `target_slug` does not yet match any note in the workspace (`target_note_id IS NULL`). Auto-resolves when a note with that slug is created. |
| **Backlink** | An incoming reference from another note (`source_note_id`) whose `note_links.target_note_id` points to the current note. |
| **Version** | Monotonic `BIGINT` counter on `notes` incremented on each persisted save. |
| **Update Log (`note_updates`)** | Append-only sequence of binary CRDT delta blobs per note, keyed by `(note_id, seq)`, used for live collaboration and offline replay. |
| **Snapshot (`note_snapshots`)** | Compacted binary CRDT document state checkpoint at a given `seq`, bounding replay latency when opening a note. |
