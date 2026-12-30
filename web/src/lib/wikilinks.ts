export interface WikilinkQuery {
  query: string;
  startIndex: number;
}

/**
 * Detects if the cursor is currently typing inside an open `[[...` wikilink.
 */
export function detectActiveWikilink(text: string, cursorPos: number): WikilinkQuery | null {
  const before = text.slice(0, cursorPos);
  const openIdx = before.lastIndexOf('[[');
  if (openIdx === -1) return null;
  const fragment = before.slice(openIdx + 2);
  if (fragment.includes(']]') || fragment.includes('\n')) return null;
  return { query: fragment, startIndex: openIdx };
}

/**
 * Transforms [[Target]] and [[Target|Alias]] into standard Markdown links
 * using a custom `wikilink://` scheme so react-markdown renders clickable links.
 */
export function rewriteWikilinksForPreview(markdown: string): string {
  return markdown.replace(/\[\[([^\]|\n]+)(?:\|([^\]\n]+))?\]\]/g, (_match, rawTarget: string, rawAlias?: string) => {
    const target = rawTarget.trim();
    const label = (rawAlias ?? rawTarget).trim();
    const slug = target
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-+|-+$/g, '') || 'untitled';
    return `[${label}](#wikilink:${encodeURIComponent(slug)})`;
  });
}
