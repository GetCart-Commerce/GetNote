export interface User {
  id: string;
  email: string;
  name: string;
  created_at: string;
}

export interface Workspace {
  id: string;
  owner_id: string;
  name: string;
  slug: string;
  created_at: string;
}

export interface NoteSummary {
  id: string;
  workspace_id: string;
  parent_id: string | null;
  title: string;
  slug: string;
  version: number;
  position: number;
  updated_at: string;
}

export interface OutgoingLink {
  target_slug: string;
  target_note_id: string | null;
  target_title?: string;
  alias?: string;
}

export interface Backlink {
  source_note_id: string;
  source_title: string;
  source_slug: string;
  alias?: string;
}

export interface Note {
  id: string;
  workspace_id: string;
  parent_id: string | null;
  title: string;
  slug: string;
  content_md: string;
  properties: Record<string, unknown>;
  version: number;
  position: number;
  outgoing_links: OutgoingLink[];
  created_at: string;
  updated_at: string;
}

export interface BacklinksResponse {
  backlinks: Backlink[];
  unresolved_links: OutgoingLink[];
}

export interface AuthResponse {
  user: User;
  workspaces: Workspace[];
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    credentials: 'include',
    headers: {
      'Content-Type': 'application/json',
      ...(init?.headers ?? {})
    },
    ...init
  });
  const text = await res.text();
  const data = text ? JSON.parse(text) : {};
  if (!res.ok) {
    throw new Error(data.error || `Request failed (${res.status})`);
  }
  return data as T;
}

export const api = {
  me: () => request<AuthResponse>('/api/v1/auth/me'),
  signup: (email: string, name: string, password: string) =>
    request<AuthResponse>('/api/v1/auth/signup', {
      method: 'POST',
      body: JSON.stringify({ email, name, password })
    }),
  login: (email: string, password: string) =>
    request<AuthResponse>('/api/v1/auth/login', {
      method: 'POST',
      body: JSON.stringify({ email, password })
    }),
  logout: () => request<{ ok: boolean }>('/api/v1/auth/logout', { method: 'POST' }),
  listNotes: (workspaceId: string) =>
    request<{ notes: NoteSummary[] }>(`/api/v1/workspaces/${workspaceId}/notes`),
  createNote: (
    workspaceId: string,
    payload: { title: string; parent_id?: string | null; content_md?: string; properties?: Record<string, unknown> }
  ) =>
    request<Note>(`/api/v1/workspaces/${workspaceId}/notes`, {
      method: 'POST',
      body: JSON.stringify(payload)
    }),
  getNote: (noteId: string) => request<Note>(`/api/v1/notes/${noteId}`),
  updateNote: (
    noteId: string,
    payload: { title?: string; content_md?: string; properties?: Record<string, unknown> }
  ) =>
    request<Note>(`/api/v1/notes/${noteId}`, {
      method: 'PUT',
      body: JSON.stringify(payload)
    }),
  deleteNote: (noteId: string) =>
    request<{ ok: boolean }>(`/api/v1/notes/${noteId}`, { method: 'DELETE' }),
  getBacklinks: (noteId: string) =>
    request<BacklinksResponse>(`/api/v1/notes/${noteId}/backlinks`)
};
