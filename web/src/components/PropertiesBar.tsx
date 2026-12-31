import { useState } from 'react';
import { Plus, Tag, X } from 'lucide-react';

interface PropertiesBarProps {
  properties: Record<string, unknown>;
  onChange: (next: Record<string, unknown>) => void;
}

export function PropertiesBar({ properties, onChange }: PropertiesBarProps) {
  const [newKey, setNewKey] = useState('');
  const [newVal, setNewVal] = useState('');

  const entries = Object.entries(properties);

  function addProperty() {
    const key = newKey.trim();
    if (!key) return;
    onChange({ ...properties, [key]: newVal.trim() });
    setNewKey('');
    setNewVal('');
  }

  function updateValue(key: string, val: string) {
    onChange({ ...properties, [key]: val });
  }

  function removeProperty(key: string) {
    const next = { ...properties };
    delete next[key];
    onChange(next);
  }

  return (
    <div className="border-b border-slate-200 bg-slate-50/70 px-6 py-3">
      <div className="flex items-center gap-1.5 text-xs font-medium text-slate-500 mb-2">
        <Tag className="h-3.5 w-3.5" />
        <span>Properties</span>
      </div>
      <div className="flex flex-wrap items-center gap-2">
        {entries.map(([k, v]) => (
          <div
            key={k}
            className="flex items-center gap-1 rounded-md border border-slate-200 bg-white px-2 py-1 text-xs"
          >
            <span className="font-medium text-slate-600">{k}:</span>
            <input
              type="text"
              value={String(v ?? '')}
              onChange={(e) => updateValue(k, e.target.value)}
              className="w-24 bg-transparent text-slate-900 focus:outline-none"
            />
            <button
              type="button"
              onClick={() => removeProperty(k)}
              className="text-slate-400 hover:text-rose-600"
              aria-label={`Remove ${k}`}
            >
              <X className="h-3 w-3" />
            </button>
          </div>
        ))}

        <div className="flex items-center gap-1">
          <input
            type="text"
            value={newKey}
            onChange={(e) => setNewKey(e.target.value)}
            placeholder="key"
            className="w-20 rounded border border-slate-200 bg-white px-2 py-1 text-xs focus:outline-none focus:ring-1 focus:ring-sky-500"
          />
          <input
            type="text"
            value={newVal}
            onChange={(e) => setNewVal(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault();
                addProperty();
              }
            }}
            placeholder="value"
            className="w-24 rounded border border-slate-200 bg-white px-2 py-1 text-xs focus:outline-none focus:ring-1 focus:ring-sky-500"
          />
          <button
            type="button"
            onClick={addProperty}
            className="inline-flex items-center gap-1 rounded bg-slate-200 px-2 py-1 text-xs font-medium text-slate-700 hover:bg-slate-300"
          >
            <Plus className="h-3 w-3" /> Add
          </button>
        </div>
      </div>
    </div>
  );
}
