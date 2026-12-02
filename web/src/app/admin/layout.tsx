"use client";

import type { ReactNode } from "react";
import useSWR from "swr";
import { BarChart3, Bike, ClipboardList, FileText, LayoutDashboard, LifeBuoy, Shapes, Store, TicketPercent, Truck, Users, Wallet } from "lucide-react";
import { Shell } from "@/components/shell";
import { Spinner } from "@/components/ui";
import { useRequireRole } from "@/lib/session";

export default function AdminLayout({ children }: { children: ReactNode }) {
  const session = useRequireRole("admin");
  const { data: stats } = useSWR<{ delayed: number }>(session ? "/admin/orders/stats" : null, { refreshInterval: 30000 });
  const { data: pendingMerchants } = useSWR<{ total: number }>(session ? "/admin/merchants?status=pending&limit=1" : null, { refreshInterval: 60000 });
  const { data: pendingDrivers } = useSWR<{ total: number }>(session ? "/admin/drivers?kyc_status=pending&limit=1" : null, { refreshInterval: 60000 });
  const { data: needsAssign } = useSWR<{ total: number }>(session ? "/admin/deliveries?needs_admin=true&limit=1" : null, { refreshInterval: 15000 });
  if (!session) return <Spinner />;
  return (
    <Shell
      subtitle="Admin console"
      nav={[
        { href: "/admin", label: "Overview", icon: LayoutDashboard },
        { href: "/admin/orders", label: "Orders", icon: ClipboardList, badge: stats?.delayed },
        { href: "/admin/deliveries", label: "Dispatch", icon: Truck, badge: needsAssign?.total },
        { href: "/admin/merchants", label: "Merchants", icon: Store, badge: pendingMerchants?.total },
        { href: "/admin/drivers", label: "Delivery partners", icon: Bike, badge: pendingDrivers?.total },
        { href: "/admin/customers", label: "Customers", icon: Users },
        { href: "/admin/catalog", label: "Categories", icon: Shapes },
        { href: "/admin/coupons", label: "Coupons", icon: TicketPercent },
        { href: "/admin/payments", label: "Payments & payouts", icon: Wallet },
        { href: "/admin/issues", label: "Support issues", icon: LifeBuoy },
        { href: "/admin/reports", label: "Reports", icon: FileText },
        { href: "/admin/analytics", label: "Analytics", icon: BarChart3 },
      ]}
    >
      {children}
    </Shell>
  );
}
