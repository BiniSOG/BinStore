"use client";

import clsx from "clsx";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useState, type ReactNode } from "react";
import { Bell, LogOut, Menu, type LucideIcon } from "lucide-react";
import useSWR from "swr";
import { Logo } from "./logo";
import { useSession } from "@/lib/session";

export interface NavItem {
  href: string;
  label: string;
  icon: LucideIcon;
  badge?: number;
}

export function Shell({ nav, children, subtitle }: { nav: NavItem[]; children: ReactNode; subtitle: string }) {
  const path = usePathname();
  const { session, signOut } = useSession();
  const [open, setOpen] = useState(false);
  const { data: unread } = useSWR<{ unread: number }>("/notifications/unread-count", { refreshInterval: 30000 });

  const isActive = (href: string) => (href === nav[0].href ? path === href : path.startsWith(href));
  const sidebar = (
    <nav className="flex h-full flex-col gap-1 p-3">
      <div className="mb-4 px-2 pt-2">
        <Logo />
        <div className="mt-1 text-xs font-medium text-ink-faint">{subtitle}</div>
      </div>
      {nav.map((n) => (
        <Link
          key={n.href}
          href={n.href}
          onClick={() => setOpen(false)}
          className={clsx(
            "flex items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition",
            isActive(n.href) ? "bg-brand-soft text-brand" : "text-ink-soft hover:bg-muted hover:text-ink",
          )}
        >
          <n.icon className="size-4.5" />
          <span className="flex-1">{n.label}</span>
          {!!n.badge && <span className="rounded-full bg-red-600 px-1.5 text-[10px] font-bold text-white">{n.badge}</span>}
        </Link>
      ))}
      <div className="mt-auto border-t border-line pt-3">
        <div className="px-3 pb-2 text-xs text-ink-faint">
          Signed in as
          <div className="truncate font-medium text-ink">{session?.user.name || session?.user.email || session?.user.phone}</div>
        </div>
        <button onClick={signOut} className="flex w-full items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium text-ink-soft hover:bg-muted">
          <LogOut className="size-4.5" /> Sign out
        </button>
      </div>
    </nav>
  );

  return (
    <div className="min-h-screen lg:pl-60">
      <aside className="fixed inset-y-0 left-0 hidden w-60 border-r border-line bg-surface lg:block">{sidebar}</aside>
      {open && (
        <div className="fixed inset-0 z-40 bg-black/30 lg:hidden" onClick={() => setOpen(false)}>
          <aside className="h-full w-64 bg-surface" onClick={(e) => e.stopPropagation()}>
            {sidebar}
          </aside>
        </div>
      )}
      <header className="sticky top-0 z-30 flex h-14 items-center gap-3 border-b border-line bg-surface/90 px-4 backdrop-blur lg:hidden">
        <button onClick={() => setOpen(true)} aria-label="Menu" className="rounded-md p-1.5 hover:bg-muted">
          <Menu className="size-5" />
        </button>
        <Logo />
        <span className="ml-auto flex items-center gap-1 text-xs text-ink-soft">
          <Bell className="size-4" /> {unread?.unread ?? 0}
        </span>
      </header>
      <main className="mx-auto max-w-7xl px-4 py-6 sm:px-6">{children}</main>
    </div>
  );
}

export function PageHeader({ title, description, actions }: { title: string; description?: string; actions?: ReactNode }) {
  return (
    <div className="mb-6 flex flex-wrap items-end justify-between gap-3">
      <div>
        <h1 className="text-2xl font-bold tracking-tight">{title}</h1>
        {description && <p className="mt-1 text-sm text-ink-soft">{description}</p>}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
    </div>
  );
}
