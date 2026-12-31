import { ArrowUpRight, Link2, PlusCircle } from 'lucide-react';
import type { BacklinksResponse } from '../lib/api';

interface BacklinksPanelProps {
  data: BacklinksResponse;
  onOpenNote: (noteId: string) => void;
  onCreateFromSlug: (slug: string) => void;
}

export function BacklinksPanel({ data, onOpenNote, onCreateFromSlug }: BacklinksPanelProps) {
  return (
    <aside className="w-64 shrink-0 border-l border-slate-200 bg-slate-50/70 p-4 overflow-y-auto hidden lg:block">
      <div className="mb-6">
        <h3 className="flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wider text-slate-500 mb-2">
          <Link2 className="h-3.5 w-3.5" />
          Backlinks ({data.backlinks.length})
        </h3>
        {data.backlinks.length === 0 ? (
          <p className="text-xs text-slate-400">No notes link here yet.</p>
        ) : (
          <ul className="space-y-1.5">
            {data.backlinks.map((b) => (
              <li key={b.source_note_id}>
                <button
                  type="button"
                  onClick={() => onOpenNote(b.source_note_id)}
                  className="w-full text-left rounded-lg border border-slate-200 bg-white px-2.5 py-2 text-xs hover:border-sky-400 transition flex items-center justify-between gap-2"
                >
                  <span className="truncate font-medium text-slate-800">{b.source_title}</span>
                  <ArrowUpRight className="h-3.5 w-3.5 shrink-0 text-slate-400" />
                </button>
              </li>
            ))}
          </ul>
        )}
      </div>

      <div>
        <h3 className="flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wider text-slate-500 mb-2">
          <PlusCircle className="h-3.5 w-3.5" />
          Unresolved Links ({data.unresolved_links.length})
        </h3>
        {data.unresolved_links.length === 0 ? (
          <p className="text-xs text-slate-400">All outgoing wikilinks resolved.</p>
        ) : (
          <ul className="space-y-1.5">
            {data.unresolved_links.map((u) => (
              <li key={u.target_slug}>
                <button
                  type="button"
                  onClick={() => onCreateFromSlug(u.target_slug)}
                  className="w-full text-left rounded-lg border border-dashed border-amber-300 bg-amber-50/70 px-2.5 py-2 text-xs text-amber-900 hover:bg-amber-100 transition"
                >
                  Create <span className="font-semibold">[[{u.alias || u.target_slug}]]</span>
                </button>
              </li>
            ))}
          </ul>
        )}
      </div>
    </aside>
  );
}
