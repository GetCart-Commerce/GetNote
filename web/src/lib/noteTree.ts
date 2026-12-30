import type { NoteSummary } from './api';

export interface NoteTreeNode {
  note: NoteSummary;
  children: NoteTreeNode[];
}

/**
 * Builds a nested sidebar tree from a flat list of workspace notes.
 * Orphaned notes (whose parent_id is missing) are promoted to root.
 */
export function buildNoteTree(notes: NoteSummary[]): NoteTreeNode[] {
  const byId = new Map<string, NoteTreeNode>();
  for (const note of notes) {
    byId.set(note.id, { note, children: [] });
  }

  const roots: NoteTreeNode[] = [];
  for (const note of notes) {
    const node = byId.get(note.id)!;
    if (note.parent_id && byId.has(note.parent_id) && note.parent_id !== note.id) {
      byId.get(note.parent_id)!.children.push(node);
    } else {
      roots.push(node);
    }
  }

  return roots;
}
