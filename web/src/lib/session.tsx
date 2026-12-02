"use client";

import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import { useRouter } from "next/navigation";
import { loadSession, post, saveSession, wsUrl, type Role, type Session } from "./api";

interface Ctx {
  session: Session | null;
  ready: boolean;
  signIn: (s: Session) => void;
  signOut: () => void;
}

const SessionContext = createContext<Ctx>({ session: null, ready: false, signIn: () => {}, signOut: () => {} });

export function SessionProvider({ children }: { children: ReactNode }) {
  const [session, setSession] = useState<Session | null>(null);
  const [ready, setReady] = useState(false);

  useEffect(() => {
    const sync = () => setSession(loadSession());
    sync();
    setReady(true);
    window.addEventListener("binstore:session", sync);
    window.addEventListener("storage", sync);
    return () => {
      window.removeEventListener("binstore:session", sync);
      window.removeEventListener("storage", sync);
    };
  }, []);

  const signIn = useCallback((s: Session) => saveSession(s), []);
  const signOut = useCallback(() => {
    const s = loadSession();
    if (s) post("/auth/logout", { refresh_token: s.refresh_token }).catch(() => {});
    saveSession(null);
  }, []);

  return <SessionContext.Provider value={{ session, ready, signIn, signOut }}>{children}</SessionContext.Provider>;
}

export const useSession = () => useContext(SessionContext);

/** Redirects to /login unless the user has the given role. */
export function useRequireRole(role: Role) {
  const { session, ready } = useSession();
  const router = useRouter();
  useEffect(() => {
    if (!ready) return;
    if (!session) router.replace(`/login?next=/${role}`);
    else if (session.user.role !== role) router.replace(session.user.role === "admin" ? "/admin" : "/merchant");
  }, [ready, session, role, router]);
  return ready && session?.user.role === role ? session : null;
}

export interface RealtimeMessage {
  type: string;
  data: { type?: string; title?: string; body?: string; alert?: boolean; data?: Record<string, unknown> } & Record<string, unknown>;
}

/** Subscribes to the realtime WebSocket, reconnecting with backoff. */
export function useRealtime(onMessage: (m: RealtimeMessage) => void) {
  const { session } = useSession();
  const handler = useRef(onMessage);
  handler.current = onMessage;
  useEffect(() => {
    if (!session) return;
    let ws: WebSocket | null = null;
    let closed = false;
    let attempt = 0;
    let timer: ReturnType<typeof setTimeout>;
    const connect = () => {
      const url = wsUrl();
      if (!url) return;
      ws = new WebSocket(url);
      ws.onopen = () => (attempt = 0);
      ws.onmessage = (ev) => {
        try {
          handler.current(JSON.parse(ev.data));
        } catch {
          /* ignore malformed */
        }
      };
      ws.onclose = () => {
        if (closed) return;
        attempt += 1;
        timer = setTimeout(connect, Math.min(30000, 1000 * 2 ** attempt));
      };
    };
    connect();
    return () => {
      closed = true;
      clearTimeout(timer);
      ws?.close();
    };
  }, [session]);
}

/** Short beep used for new-order alerts. */
export function beep() {
  try {
    const ctx = new AudioContext();
    const o = ctx.createOscillator();
    const g = ctx.createGain();
    o.connect(g);
    g.connect(ctx.destination);
    o.frequency.value = 880;
    g.gain.setValueAtTime(0.2, ctx.currentTime);
    o.start();
    o.stop(ctx.currentTime + 0.35);
  } catch {
    /* autoplay blocked */
  }
}
