// Typed fetch wrapper for the BinStore API gateway with automatic token refresh.

export const API_URL = (process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080").replace(/\/$/, "");
const BASE = `${API_URL}/api/v1`;

export type Role = "admin" | "merchant" | "customer" | "driver";

export interface User {
  id: string;
  role: Role;
  phone: string;
  email: string;
  name: string;
  status: string;
  created_at: string;
  last_login_at: string | null;
}

export interface Session {
  access_token: string;
  refresh_token: string;
  user: User;
}

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
    public details?: Record<string, string>,
  ) {
    super(message);
  }
}

const KEY = "binstore.session";

export function loadSession(): Session | null {
  if (typeof window === "undefined") return null;
  try {
    const raw = window.localStorage.getItem(KEY);
    return raw ? (JSON.parse(raw) as Session) : null;
  } catch {
    return null;
  }
}

export function saveSession(s: Session | null) {
  try {
    if (s) window.localStorage.setItem(KEY, JSON.stringify(s));
    else window.localStorage.removeItem(KEY);
  } catch {
    /* storage unavailable */
  }
  window.dispatchEvent(new Event("binstore:session"));
}

let refreshing: Promise<Session | null> | null = null;

async function refreshSession(): Promise<Session | null> {
  const s = loadSession();
  if (!s) return null;
  refreshing ??= fetch(`${BASE}/auth/refresh`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ refresh_token: s.refresh_token }),
  })
    .then(async (r) => {
      if (!r.ok) {
        saveSession(null);
        return null;
      }
      const next = (await r.json()) as Session;
      saveSession(next);
      return next;
    })
    .finally(() => {
      refreshing = null;
    });
  return refreshing;
}

async function parseError(r: Response): Promise<ApiError> {
  try {
    const body = await r.json();
    const e = body.error ?? {};
    return new ApiError(r.status, e.code ?? "error", e.message ?? r.statusText, e.details);
  } catch {
    return new ApiError(r.status, "error", r.statusText || "Request failed");
  }
}

export async function api<T = unknown>(path: string, init: RequestInit & { json?: unknown } = {}, retry = true): Promise<T> {
  const s = loadSession();
  const headers = new Headers(init.headers);
  if (init.json !== undefined) headers.set("Content-Type", "application/json");
  if (s) headers.set("Authorization", `Bearer ${s.access_token}`);
  const r = await fetch(`${BASE}${path}`, {
    ...init,
    headers,
    body: init.json !== undefined ? JSON.stringify(init.json) : init.body,
  });
  if (r.status === 401 && retry && s) {
    if (await refreshSession()) return api<T>(path, init, false);
  }
  if (!r.ok) {
    const err = await parseError(r);
    if (err.code === "account_blocked") saveSession(null);
    throw err;
  }
  if (r.status === 204) return undefined as T;
  const ct = r.headers.get("content-type") ?? "";
  return (ct.includes("application/json") ? r.json() : r.text()) as Promise<T>;
}

export const get = <T>(path: string) => api<T>(path);
export const post = <T>(path: string, json?: unknown) => api<T>(path, { method: "POST", json: json ?? {} });
export const put = <T>(path: string, json?: unknown) => api<T>(path, { method: "PUT", json });
export const patch = <T>(path: string, json?: unknown) => api<T>(path, { method: "PATCH", json });
export const del = <T>(path: string) => api<T>(path, { method: "DELETE" });

/** SWR fetcher. */
export const fetcher = <T>(path: string) => api<T>(path);

/** Upload a file to the media service; returns its public URL. */
export async function uploadFile(file: File, kind: "product" | "kyc" | "category" | "avatar" | "issue"): Promise<string> {
  const fd = new FormData();
  fd.append("kind", kind);
  fd.append("file", file);
  const res = await api<{ url: string }>("/media/upload", { method: "POST", body: fd });
  return res.url;
}

/** POST a multipart form (e.g. CSV upload). */
export function postForm<T>(path: string, fd: FormData) {
  return api<T>(path, { method: "POST", body: fd });
}

/** Download an authenticated file (CSV reports) through the browser. */
export async function download(path: string, fallbackName: string) {
  const s = loadSession();
  const r = await fetch(`${BASE}${path}`, { headers: s ? { Authorization: `Bearer ${s.access_token}` } : {} });
  if (!r.ok) throw await parseError(r);
  const blob = await r.blob();
  const cd = r.headers.get("content-disposition") ?? "";
  const name = /filename="?([^"]+)"?/.exec(cd)?.[1] ?? fallbackName;
  const a = document.createElement("a");
  a.href = URL.createObjectURL(blob);
  a.download = name;
  a.click();
  URL.revokeObjectURL(a.href);
}

/** URL for a private document (KYC) viewable by admins in a new tab. */
export function privateUrl(url: string) {
  const s = loadSession();
  if (!s || !url.includes("/media/files/")) return url;
  return `${url}${url.includes("?") ? "&" : "?"}token=${encodeURIComponent(s.access_token)}`;
}

export interface Paged<T> {
  items: T[];
  page: number;
  limit: number;
  total: number;
}

export function wsUrl(): string | null {
  const s = loadSession();
  if (!s) return null;
  return `${API_URL.replace(/^http/, "ws")}/api/v1/ws?token=${encodeURIComponent(s.access_token)}`;
}
