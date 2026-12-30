# GetNote — Engineering Roadmap

This document tracks the core systems milestones planned beyond the v0.1 foundation.

## Milestone 1: Live Collaborative Editing (CRDT + WebSockets)
- Implement a WebSocket hub per note room (`/api/v1/notes/{id}/ws`) with authenticated session upgrades and graceful disconnect handling.
- Persist binary CRDT updates into `note_updates` and run background/threshold-based compaction into `note_snapshots`.
- Broadcast ephemeral awareness/presence state (active collaborators, cursor/selection positions).
- Add concurrent multi-client integration and stress tests verifying convergence under interleaved edits and reconnects.

## Milestone 2: Offline-First PWA Sync & Conflict Resolution
- Cache workspace trees and open notes in IndexedDB for instant offline reads and edits.
- Queue offline CRDT updates (and metadata mutations) in a persistent IndexedDB outbox.
- Reconcile local and server state deterministically on reconnect without data loss, surfacing sync status clearly in the UI.

## Milestone 3: Shared Team Workspaces & RBAC
- Add `workspace_members` (`owner`, `editor`, `viewer`) and invite tokens.
- Enforce workspace-scoped role authorization across REST endpoints and WebSocket rooms.
- Support workspace switching in the sidebar and member management settings.

## Milestone 4: Full-Text Search, Knowledge Graph & Version History
- Add PostgreSQL `tsvector` + GIN indexes over note titles, Markdown bodies, and properties with ranked snippet highlighting (`ts_headline`).
- Build an interactive force-directed knowledge graph view powered by `note_links` (including dangling nodes and tag/property filters).
- Expose note revision history derived from `note_snapshots` / audit diffs with one-click point-in-time restore.
