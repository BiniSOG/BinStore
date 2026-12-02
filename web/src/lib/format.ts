export const etb = (v: number | null | undefined) =>
  `${(v ?? 0).toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 2 })} ETB`;

export const num = (v: number | null | undefined) => (v ?? 0).toLocaleString("en-US");

export const dateTime = (s?: string | null) =>
  s ? new Date(s).toLocaleString("en-GB", { day: "2-digit", month: "short", hour: "2-digit", minute: "2-digit" }) : "—";

export const date = (s?: string | null) =>
  s ? new Date(s).toLocaleDateString("en-GB", { day: "2-digit", month: "short", year: "numeric" }) : "—";

export const timeAgo = (s?: string | null) => {
  if (!s) return "—";
  const m = Math.round((Date.now() - new Date(s).getTime()) / 60000);
  if (m < 1) return "just now";
  if (m < 60) return `${m} min ago`;
  const h = Math.round(m / 60);
  return h < 24 ? `${h} h ago` : date(s);
};

/** Minutes until (positive) or since (negative) a timestamp. */
export const minutesUntil = (s?: string | null) => (s ? Math.round((new Date(s).getTime() - Date.now()) / 60000) : 0);

export const isoDay = (d: Date) => d.toISOString().slice(0, 10);

export const ORDER_STATUS: Record<string, { label: string; tone: Tone }> = {
  pending_payment: { label: "Awaiting payment", tone: "gray" },
  placed: { label: "New", tone: "blue" },
  confirmed: { label: "Confirmed", tone: "indigo" },
  packed: { label: "Packed", tone: "violet" },
  driver_assigned: { label: "Driver assigned", tone: "amber" },
  on_the_way: { label: "On the way", tone: "orange" },
  delivered: { label: "Delivered", tone: "green" },
  cancelled: { label: "Cancelled", tone: "red" },
  rejected: { label: "Rejected", tone: "red" },
};

export type Tone = "gray" | "green" | "red" | "amber" | "blue" | "indigo" | "violet" | "orange" | "yellow";

export const STATUS_TONE: Record<string, Tone> = {
  pending: "amber",
  approved: "green",
  rejected: "red",
  suspended: "red",
  active: "green",
  blocked: "red",
  completed: "green",
  succeeded: "green",
  failed: "red",
  refunded: "violet",
  partially_refunded: "violet",
  open: "amber",
  refund_pending: "blue",
  resolved: "green",
  not_submitted: "gray",
  searching: "amber",
  offered: "blue",
  assigned: "indigo",
  arrived: "violet",
  picked_up: "orange",
  superseded: "gray",
};

export const label = (s: string) => s.replace(/_/g, " ").replace(/^\w/, (c) => c.toUpperCase());
