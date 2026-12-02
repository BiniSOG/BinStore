"use client";

import { useCallback, useState, type ReactNode } from "react";
import useSWR, { useSWRConfig } from "swr";
import { BarChart3, Boxes, ClipboardList, Clock, LayoutDashboard, Settings, Wallet, XCircle } from "lucide-react";
import { Shell } from "@/components/shell";
import { Button, Spinner, useToast } from "@/components/ui";
import { Logo } from "@/components/logo";
import { ApiError } from "@/lib/api";
import { beep, useRealtime, useRequireRole, useSession, type RealtimeMessage } from "@/lib/session";
import type { Merchant } from "@/lib/types";
import { RegisterStore } from "./register-store";

export default function MerchantLayout({ children }: { children: ReactNode }) {
  const session = useRequireRole("merchant");
  const { data, error, mutate } = useSWR<Merchant>(session ? "/merchants/me" : null, { refreshInterval: (m) => (m?.status === "pending" ? 15000 : 0) });
  const [reapply, setReapply] = useState(false);
  const { signOut } = useSession();
  const toast = useToast();
  const { mutate: globalMutate } = useSWRConfig();
  const { data: dash } = useSWR<{ pending_accept: number }>(data?.status === "approved" ? "/merchant/dashboard" : null, { refreshInterval: 20000 });

  // Realtime: new orders, rider arrivals, low stock, approvals.
  const onMessage = useCallback(
    (m: RealtimeMessage) => {
      if (m.type !== "notification") return;
      const n = m.data;
      if (n.alert) beep();
      if (n.title) toast(n.title, "info");
      globalMutate((key) => typeof key === "string" && (key.startsWith("/merchant") || key === "/merchants/me"));
    },
    [toast, globalMutate],
  );
  useRealtime(onMessage);

  if (!session) return <Spinner />;
  const notFound = error instanceof ApiError && error.status === 404;
  if (!data && !notFound) return <Spinner />;

  if (notFound || reapply) return <RegisterStore existing={data} onDone={() => (setReapply(false), mutate())} />;

  if (data && data.status !== "approved") {
    const pending = data.status === "pending";
    return (
      <div className="grid min-h-screen place-items-center p-6">
        <div className="w-full max-w-md space-y-5 rounded-2xl border border-line bg-surface p-8 text-center shadow-sm">
          <div className="flex justify-center">
            <Logo />
          </div>
          {pending ? <Clock className="mx-auto size-12 text-amber-500" /> : <XCircle className="mx-auto size-12 text-red-500" />}
          <h1 className="text-xl font-bold">{pending ? "Your store is under review" : data.status === "suspended" ? "Your store is suspended" : "Application not approved"}</h1>
          <p className="text-sm text-ink-soft">
            {pending
              ? `We're verifying ${data.business_name}'s KYC documents. You'll get access as soon as an admin approves it — this page refreshes automatically.`
              : data.status_reason || "Please contact BinStore support."}
          </p>
          <div className="flex justify-center gap-2">
            {data.status === "rejected" && <Button onClick={() => setReapply(true)}>Fix & resubmit</Button>}
            <Button variant="secondary" onClick={signOut}>
              Sign out
            </Button>
          </div>
        </div>
      </div>
    );
  }

  return (
    <Shell
      subtitle={data?.business_name ?? "Store"}
      nav={[
        { href: "/merchant", label: "Dashboard", icon: LayoutDashboard },
        { href: "/merchant/orders", label: "Orders", icon: ClipboardList, badge: dash?.pending_accept },
        { href: "/merchant/products", label: "Products & stock", icon: Boxes },
        { href: "/merchant/reports", label: "Sales reports", icon: BarChart3 },
        { href: "/merchant/payouts", label: "Earnings & payouts", icon: Wallet },
        { href: "/merchant/settings", label: "Store settings", icon: Settings },
      ]}
    >
      {children}
    </Shell>
  );
}
