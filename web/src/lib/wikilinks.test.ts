import { describe, expect, it } from 'vitest';
import { detectActiveWikilink, rewriteWikilinksForPreview } from './wikilinks';

describe('wikilinks helpers', () => {
  it('detects active [[ query before cursor', () => {
    const text = 'Linking to [[Arch';
    expect(detectActiveWikilink(text, text.length)).toEqual({
      query: 'Arch',
      startIndex: 11
    });
  });

  it('returns null when wikilink is already closed', () => {
    const text = 'Linked [[Arch]] done';
    expect(detectActiveWikilink(text, text.length)).toBeNull();
  });

  it('rewrites [[Target]] and [[Target|Alias]] into preview links', () => {
    const out = rewriteWikilinksForPreview('See [[Design Doc]] and [[CRDT Spec|CRDT]].');
    expect(out).toBe('See [Design Doc](#wikilink:design-doc) and [CRDT](#wikilink:crdt-spec).');
  });
});
