import { describe, expect, it } from 'vitest';
import { buildNoteTree } from './noteTree';
import type { NoteSummary } from './api';

const makeNote = (id: string, title: string, parent_id: string | null = null): NoteSummary => ({
  id,
  workspace_id: 'ws-1',
  parent_id,
  title,
  slug: title.toLowerCase().replace(/\s+/g, '-'),
  version: 1,
  position: 0,
  updated_at: '2026-01-01T00:00:00Z'
});

describe('buildNoteTree', () => {
  it('nests children under their parents and promotes orphans to root', () => {
    const tree = buildNoteTree([
      makeNote('1', 'Root'),
      makeNote('2', 'Child', '1'),
      makeNote('3', 'Grandchild', '2'),
      makeNote('4', 'Orphan', 'missing-id')
    ]);

    expect(tree).toHaveLength(2);
    expect(tree[0].note.id).toBe('1');
    expect(tree[0].children).toHaveLength(1);
    expect(tree[0].children[0].note.id).toBe('2');
    expect(tree[0].children[0].children[0].note.id).toBe('3');
    expect(tree[1].note.id).toBe('4');
  });
});
