import { useEffect, useMemo, useRef, useState } from 'react';
import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import { BookOpen, Columns2, Eye, LogOut, Pencil, Plus, Save } from 'lucide-react';
import {
  api,
  type AuthResponse,
  type BacklinksResponse,
  type Note,
  type NoteSummary,
  type User,
  type Workspace
} from './lib/api';
import { buildNoteTree } from './lib/noteTree';
import { detectActiveWikilink, rewriteWikilinksForPreview } from './lib/wikilinks';
import { AuthView } from './components/AuthView';
import { SidebarTree } from './components/SidebarTree';
import { PropertiesBar } from './components/PropertiesBar';
import { BacklinksPanel } from './components/BacklinksPanel';

type ViewMode = 'split' | 'edit' | 'preview';

export function App() {
  const [loading, setLoading] = useState(true);
  const [user, setUser] = useState<User | null>(null);
  const [workspace, setWorkspace] = useState<Workspace | null>(null);
  const [notes, setNotes] = useState<NoteSummary[]>([]);
  const [activeNote, setActiveNote] = useState<Note | null>(null);
  const [backlinks, setBacklinks] = useState<BacklinksResponse>({ backlinks: [], unresolved_links: [] });

  const [titleDraft, setTitleDraft] = useState('');
  const [contentDraft, setContentDraft] = useState('');
  const [propsDraft, setPropsDraft] = useState<Record<string, unknown>>({});
  const [dirty, setDirty] = useState(false);
  const [saving, setSaving] = useState(false);
  const [viewMode, setViewMode] = useState<ViewMode>('split');
  const [cursorPos, setCursorPos] = useState(0);
  const textareaRef = useRef<HTMLTextAreaElement | null>(null);

  useEffect(() => {
    api
      .me()
      .then((res) => handleAuthenticated(res))
      .catch(() => setLoading(false));
  }, []);

  async function handleAuthenticated(res: AuthResponse) {
    setUser(res.user);
    const ws = res.workspaces[0] ?? null;
    setWorkspace(ws);
    if (ws) {
      await refreshNotes(ws.id, true);
    }
    setLoading(false);
  }

  async function refreshNotes(workspaceId: string, selectFirst = false) {
    const { notes: list } = await api.listNotes(workspaceId);
    setNotes(list);
    if (selectFirst && list.length > 0) {
      await openNote(list[0].id);
    }
  }

  async function openNote(noteId: string) {
    const [note, bl] = await Promise.all([api.getNote(noteId), api.getBacklinks(noteId)]);
    setActiveNote(note);
    setTitleDraft(note.title);
    setContentDraft(note.content_md);
    setPropsDraft(note.properties ?? {});
    setBacklinks(bl);
    setDirty(false);
  }

  async function saveCurrentNote() {
    if (!activeNote || !workspace) return;
    setSaving(true);
    try {
      const updated = await api.updateNote(activeNote.id, {
        title: titleDraft,
        content_md: contentDraft,
        properties: propsDraft
      });
      setActiveNote(updated);
      setDirty(false);
      const [listRes, bl] = await Promise.all([
        api.listNotes(workspace.id),
        api.getBacklinks(updated.id)
      ]);
      setNotes(listRes.notes);
      setBacklinks(bl);
    } finally {
      setSaving(false);
    }
  }

  async function createNote(parentId: string | null = null, title = 'Untitled Note') {
    if (!workspace) return;
    const created = await api.createNote(workspace.id, {
      parent_id: parentId,
      title,
      content_md: `# ${title}\n\n`
    });
    await refreshNotes(workspace.id, false);
    await openNote(created.id);
  }

  async function deleteNote(noteId: string) {
    if (!workspace) return;
    await api.deleteNote(noteId);
    const { notes: list } = await api.listNotes(workspace.id);
    setNotes(list);
    if (activeNote?.id === noteId) {
      if (list.length > 0) {
        await openNote(list[0].id);
      } else {
        setActiveNote(null);
      }
    }
  }

  async function handleLogout() {
    await api.logout();
    setUser(null);
    setWorkspace(null);
    setNotes([]);
    setActiveNote(null);
  }

  const tree = useMemo(() => buildNoteTree(notes), [notes]);

  const activeWikilink = useMemo(
    () => detectActiveWikilink(contentDraft, cursorPos),
    [contentDraft, cursorPos]
  );

  const suggestions = useMemo(() => {
    if (!activeWikilink) return [];
    const q = activeWikilink.query.toLowerCase();
    return notes
      .filter((n) => n.id !== activeNote?.id && (n.title.toLowerCase().includes(q) || n.slug.includes(q)))
      .slice(0, 6);
  }, [activeWikilink, notes, activeNote]);

  function insertWikilink(targetTitle: string) {
    if (!activeWikilink) return;
    const before = contentDraft.slice(0, activeWikilink.startIndex);
    const after = contentDraft.slice(cursorPos);
    const inserted = `[[${targetTitle}]]`;
    const next = `${before}${inserted}${after}`;
    setContentDraft(next);
    setDirty(true);
    const nextCursor = before.length + inserted.length;
    setCursorPos(nextCursor);
    requestAnimationFrame(() => {
      textareaRef.current?.focus();
      textareaRef.current?.setSelectionRange(nextCursor, nextCursor);
    });
  }

  async function handlePreviewLinkClick(href: string) {
    if (!href.startsWith('#wikilink:')) return;
    const slug = decodeURIComponent(href.slice('#wikilink:'.length));
    const existing = notes.find((n) => n.slug === slug);
    if (existing) {
      await openNote(existing.id);
    } else {
      const pretty = slug
        .split('-')
        .map((w) => (w ? w[0].toUpperCase() + w.slice(1) : ''))
        .join(' ');
      await createNote(null, pretty || slug);
    }
  }

  if (loading) {
    return (
      <div className="min-h-screen flex items-center justify-center text-sm text-slate-500">
        Loading GetNote...
      </div>
    );
  }

  if (!user || !workspace) {
    return <AuthView onAuthenticated={handleAuthenticated} />;
  }

  return (
    <div className="h-screen flex flex-col bg-white overflow-hidden">
      {/* Top Bar */}
      <header className="h-12 shrink-0 border-b border-slate-200 px-4 flex items-center justify-between bg-slate-900 text-white">
        <div className="flex items-center gap-2.5">
          <BookOpen className="h-4 w-4 text-sky-400" />
          <span className="font-semibold text-sm tracking-tight">GetNote</span>
          <span className="text-xs text-slate-400">/ {workspace.name}</span>
        </div>

        <div className="flex items-center gap-2">
          <div className="flex rounded-md bg-slate-800 p-0.5 text-xs">
            <button
              type="button"
              onClick={() => setViewMode('edit')}
              className={`px-2 py-1 rounded flex items-center gap-1 ${viewMode === 'edit' ? 'bg-slate-700 text-white' : 'text-slate-300'}`}
            >
              <Pencil className="h-3 w-3" /> Edit
            </button>
            <button
              type="button"
              onClick={() => setViewMode('split')}
              className={`px-2 py-1 rounded flex items-center gap-1 ${viewMode === 'split' ? 'bg-slate-700 text-white' : 'text-slate-300'}`}
            >
              <Columns2 className="h-3 w-3" /> Split
            </button>
            <button
              type="button"
              onClick={() => setViewMode('preview')}
              className={`px-2 py-1 rounded flex items-center gap-1 ${viewMode === 'preview' ? 'bg-slate-700 text-white' : 'text-slate-300'}`}
            >
              <Eye className="h-3 w-3" /> Preview
            </button>
          </div>

          {activeNote && (
            <button
              type="button"
              onClick={saveCurrentNote}
              disabled={saving || !dirty}
              className="inline-flex items-center gap-1.5 rounded-md bg-sky-500 hover:bg-sky-400 disabled:opacity-40 px-3 py-1.5 text-xs font-medium text-slate-950 transition"
            >
              <Save className="h-3.5 w-3.5" />
              {saving ? 'Saving...' : dirty ? 'Save' : `v${activeNote.version}`}
            </button>
          )}

          <button
            type="button"
            onClick={handleLogout}
            title={`Sign out (${user.email})`}
            className="p-1.5 rounded hover:bg-slate-800 text-slate-300"
          >
            <LogOut className="h-4 w-4" />
          </button>
        </div>
      </header>

      {/* Main Layout */}
      <div className="flex-1 flex min-h-0">
        {/* Sidebar */}
        <aside className="w-64 shrink-0 border-r border-slate-200 bg-slate-50 flex flex-col">
          <div className="p-3 border-b border-slate-200 flex items-center justify-between">
            <span className="text-xs font-semibold uppercase tracking-wider text-slate-500">Pages</span>
            <button
              type="button"
              onClick={() => createNote(null)}
              className="inline-flex items-center gap-1 rounded-md bg-slate-900 text-white px-2 py-1 text-xs hover:bg-slate-800"
            >
              <Plus className="h-3.5 w-3.5" /> New
            </button>
          </div>
          <div className="flex-1 overflow-y-auto p-2">
            <SidebarTree
              nodes={tree}
              selectedId={activeNote?.id ?? null}
              onSelect={openNote}
              onCreateChild={(parentId) => createNote(parentId)}
              onDelete={deleteNote}
            />
          </div>
        </aside>

        {/* Editor + Preview */}
        <main className="flex-1 flex flex-col min-w-0">
          {!activeNote ? (
            <div className="flex-1 flex items-center justify-center text-sm text-slate-400">
              Select a note or create a new page to begin.
            </div>
          ) : (
            <>
              <div className="border-b border-slate-200 px-6 py-3">
                <input
                  type="text"
                  value={titleDraft}
                  onChange={(e) => {
                    setTitleDraft(e.target.value);
                    setDirty(true);
                  }}
                  onKeyDown={(e) => {
                    if ((e.metaKey || e.ctrlKey) && e.key === 's') {
                      e.preventDefault();
                      saveCurrentNote();
                    }
                  }}
                  placeholder="Note title..."
                  className="w-full text-2xl font-bold text-slate-900 focus:outline-none"
                />
                <div className="text-xs text-slate-400 mt-0.5">slug: /{activeNote.slug}</div>
              </div>

              <PropertiesBar
                properties={propsDraft}
                onChange={(next) => {
                  setPropsDraft(next);
                  setDirty(true);
                }}
              />

              <div className="flex-1 flex min-h-0 relative">
                {(viewMode === 'edit' || viewMode === 'split') && (
                  <div className="flex-1 flex flex-col min-w-0 relative border-r border-slate-200">
                    <textarea
                      ref={textareaRef}
                      value={contentDraft}
                      onChange={(e) => {
                        setContentDraft(e.target.value);
                        setCursorPos(e.target.selectionStart);
                        setDirty(true);
                      }}
                      onClick={(e) => setCursorPos(e.currentTarget.selectionStart)}
                      onKeyUp={(e) => setCursorPos(e.currentTarget.selectionStart)}
                      onKeyDown={(e) => {
                        if ((e.metaKey || e.ctrlKey) && e.key === 's') {
                          e.preventDefault();
                          saveCurrentNote();
                        }
                      }}
                      placeholder="Write in Markdown... Use [[Note Title]] to link pages."
                      className="flex-1 w-full resize-none p-6 font-mono text-sm leading-relaxed text-slate-800 focus:outline-none"
                    />
                    {suggestions.length > 0 && (
                      <div className="absolute left-6 bottom-6 w-64 rounded-lg border border-slate-200 bg-white shadow-lg p-1 z-20">
                        <div className="px-2 py-1 text-[10px] font-semibold uppercase tracking-wider text-slate-400">
                          Link to note
                        </div>
                        {suggestions.map((s) => (
                          <button
                            key={s.id}
                            type="button"
                            onClick={() => insertWikilink(s.title)}
                            className="w-full text-left px-2 py-1.5 text-xs rounded hover:bg-sky-50 text-slate-800 truncate"
                          >
                            {s.title}
                          </button>
                        ))}
                      </div>
                    )}
                  </div>
                )}

                {(viewMode === 'preview' || viewMode === 'split') && (
                  <div className="flex-1 overflow-y-auto p-6 prose-note">
                    <ReactMarkdown
                      remarkPlugins={[remarkGfm]}
                      components={{
                        a: ({ href, children }) => (
                          <a
                            href={href}
                            onClick={(e) => {
                              if (href?.startsWith('#wikilink:')) {
                                e.preventDefault();
                                handlePreviewLinkClick(href);
                              }
                            }}
                          >
                            {children}
                          </a>
                        )
                      }}
                    >
                      {rewriteWikilinksForPreview(contentDraft)}
                    </ReactMarkdown>
                  </div>
                )}
              </div>
            </>
          )}
        </main>

        {/* Backlinks Panel */}
        {activeNote && (
          <BacklinksPanel
            data={backlinks}
            onOpenNote={openNote}
            onCreateFromSlug={(slug) => {
              const title = slug
                .split('-')
                .map((w) => (w ? w[0].toUpperCase() + w.slice(1) : ''))
                .join(' ');
              createNote(null, title || slug);
            }}
          />
        )}
      </div>
    </div>
  );
}
