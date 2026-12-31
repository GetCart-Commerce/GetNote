import { useState } from 'react';
import { ChevronDown, ChevronRight, FileText, Plus, Trash2 } from 'lucide-react';
import type { NoteTreeNode } from '../lib/noteTree';

interface SidebarTreeProps {
  nodes: NoteTreeNode[];
  selectedId: string | null;
  onSelect: (id: string) => void;
  onCreateChild: (parentId: string) => void;
  onDelete: (id: string) => void;
  depth?: number;
}

export function SidebarTree({
  nodes,
  selectedId,
  onSelect,
  onCreateChild,
  onDelete,
  depth = 0
}: SidebarTreeProps) {
  const [collapsed, setCollapsed] = useState<Record<string, boolean>>({});

  return (
    <ul className="space-y-0.5">
      {nodes.map(({ note, children }) => {
        const isSelected = note.id === selectedId;
        const isCollapsed = !!collapsed[note.id];
        const hasChildren = children.length > 0;

        return (
          <li key={note.id}>
            <div
              className={`group flex items-center gap-1 rounded-lg px-2 py-1.5 text-sm cursor-pointer transition ${
                isSelected
                  ? 'bg-sky-100 text-sky-950 font-medium'
                  : 'text-slate-700 hover:bg-slate-200/70'
              }`}
              style={{ paddingLeft: `${depth * 14 + 8}px` }}
              onClick={() => onSelect(note.id)}
            >
              <button
                type="button"
                aria-label="Toggle children"
                onClick={(e) => {
                  e.stopPropagation();
                  setCollapsed((prev) => ({ ...prev, [note.id]: !prev[note.id] }));
                }}
                className={`p-0.5 rounded hover:bg-slate-300/60 ${hasChildren ? '' : 'opacity-0 pointer-events-none'}`}
              >
                {isCollapsed ? <ChevronRight className="h-3.5 w-3.5" /> : <ChevronDown className="h-3.5 w-3.5" />}
              </button>
              <FileText className="h-3.5 w-3.5 shrink-0 text-slate-400" />
              <span className="truncate flex-1">{note.title}</span>
              <div className="hidden group-hover:flex items-center gap-0.5">
                <button
                  type="button"
                  title="New child note"
                  onClick={(e) => {
                    e.stopPropagation();
                    onCreateChild(note.id);
                  }}
                  className="p-1 rounded hover:bg-slate-300/70 text-slate-600"
                >
                  <Plus className="h-3.5 w-3.5" />
                </button>
                <button
                  type="button"
                  title="Delete note"
                  onClick={(e) => {
                    e.stopPropagation();
                    onDelete(note.id);
                  }}
                  className="p-1 rounded hover:bg-rose-100 text-slate-500 hover:text-rose-700"
                >
                  <Trash2 className="h-3.5 w-3.5" />
                </button>
              </div>
            </div>
            {hasChildren && !isCollapsed && (
              <SidebarTree
                nodes={children}
                selectedId={selectedId}
                onSelect={onSelect}
                onCreateChild={onCreateChild}
                onDelete={onDelete}
                depth={depth + 1}
              />
            )}
          </li>
        );
      })}
    </ul>
  );
}
