"use client";

import Link from "next/link";
import { useState } from "react";
import useSWR from "swr";
import { AlertTriangle } from "lucide-react";
import { Area, AreaChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { PageHeader } from "@/components/shell";
import { Badge, Card, Empty, Spinner, Stat, Table, Td } from "@/components/ui";
import { RangeFilters, defaultRange, rangeQuery } from "@/components/filters";
import { ORDER_STATUS, etb, minutesUntil, num } from "@/lib/format";
import type { Paged } from "@/lib/api";
import type { Order } from "@/lib/types";

interface K {
  gmv: number;
  orders: number;
  delivered: number;
  on_time_pct: number;
  avg_delivery_minutes: number;
  cancellation_rate: number;
  avg_order_value: number;
  unique_customers: number;
  delivered_under_30_pct: number;
}

function trend(cur: number, prev: number, invert = false) {
  if (!prev) return undefined;
  const d = ((cur - prev) / prev) * 100;
  const good = invert ? d <= 0 : d >= 0;
  return { text: `${d >= 0 ? "▲" : "▼"} ${Math.abs(d).toFixed(1)}% vs previous period`, tone: good ? ("good" as const) : ("bad" as const) };
}

export default function AdminOverview() {
  const [f, setF] = useState(defaultRange(30));
  const q = rangeQuery(f);
  const { data: kpi } = useSWR<{ current: K; previous: K }>(`/admin/analytics/kpis?${q}`, { refreshInterval: 60000 });
  const { data: series } = useSWR<{ date: string; orders: number; gmv: number }[]>(`/admin/analytics/timeseries?${q}`);
  const { data: delayed } = useSWR<Paged<Order>>("/admin/orders?delayed=true&limit=8", { refreshInterval: 30000 });

  const c = kpi?.current;
  const p = kpi?.previous;
  const t = (k: keyof K, invert = false) => (c && p ? trend(c[k], p[k], invert) : undefined);

  return (
    <>
      <PageHeader title="Overview" description="Network performance across all dark stores." actions={<RangeFilters value={f} onChange={setF} />} />
      {!c ? (
        <Spinner />
      ) : (
        <div className="grid grid-cols-2 gap-3 lg:grid-cols-5">
          <Stat label="GMV" value={etb(c.gmv)} sub={t("gmv")?.text} tone={t("gmv")?.tone} />
          <Stat label="Orders" value={num(c.orders)} sub={t("orders")?.text} tone={t("orders")?.tone} />
          <Stat label="On-time delivery" value={`${c.on_time_pct}%`} sub={`${c.delivered_under_30_pct}% under 30 min`} />
          <Stat label="Avg. delivery time" value={`${c.avg_delivery_minutes} min`} sub={t("avg_delivery_minutes", true)?.text} tone={t("avg_delivery_minutes", true)?.tone} />
          <Stat label="Cancellation rate" value={`${c.cancellation_rate}%`} sub={t("cancellation_rate", true)?.text} tone={t("cancellation_rate", true)?.tone} />
        </div>
      )}

      <div className="mt-6 grid gap-6 xl:grid-cols-3">
        <Card title="GMV & orders per day" className="xl:col-span-2">
          {!series ? (
            <Spinner />
          ) : series.length === 0 ? (
            <Empty>No orders in this period.</Empty>
          ) : (
            <div className="h-72">
              <ResponsiveContainer>
                <AreaChart data={series} margin={{ left: 0, right: 8, top: 8 }}>
                  <defs>
                    <linearGradient id="g" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="0%" stopColor="#0b7a3e" stopOpacity={0.25} />
                      <stop offset="100%" stopColor="#0b7a3e" stopOpacity={0} />
                    </linearGradient>
                  </defs>
                  <CartesianGrid stroke="#e3e8e5" vertical={false} />
                  <XAxis dataKey="date" tick={{ fontSize: 11, fill: "#85918a" }} tickFormatter={(d: string) => d.slice(5)} axisLine={false} tickLine={false} />
                  <YAxis yAxisId="gmv" tick={{ fontSize: 11, fill: "#85918a" }} axisLine={false} tickLine={false} width={60} />
                  <YAxis yAxisId="orders" orientation="right" tick={{ fontSize: 11, fill: "#85918a" }} axisLine={false} tickLine={false} width={30} />
                  <Tooltip formatter={(v, n) => (n === "gmv" ? etb(Number(v)) : v)} />
                  <Area yAxisId="gmv" type="monotone" dataKey="gmv" stroke="#0b7a3e" strokeWidth={2} fill="url(#g)" name="gmv" />
                  <Area yAxisId="orders" type="monotone" dataKey="orders" stroke="#d99a00" strokeWidth={2} fill="transparent" name="orders" />
                </AreaChart>
              </ResponsiveContainer>
            </div>
          )}
        </Card>
        <Card title="At a glance">
          {c && (
            <dl className="space-y-3 text-sm">
              {[
                ["Delivered orders", num(c.delivered)],
                ["Average order value", etb(c.avg_order_value)],
                ["Unique customers", num(c.unique_customers)],
              ].map(([k, v]) => (
                <div key={k} className="flex justify-between border-b border-line pb-2 last:border-0">
                  <dt className="text-ink-soft">{k}</dt>
                  <dd className="font-semibold tabular-nums">{v}</dd>
                </div>
              ))}
            </dl>
          )}
        </Card>
      </div>

      <Card
        className="mt-6"
        title={
          <span className="flex items-center gap-2">
            <AlertTriangle className="size-4 text-red-600" /> Delayed orders (&gt;30 min)
          </span>
        }
        actions={
          <Link href="/admin/orders?delayed=1" className="text-xs font-semibold text-brand">
            View all
          </Link>
        }
      >
        {!delayed ? (
          <Spinner />
        ) : delayed.items.length === 0 ? (
          <Empty>No delayed orders right now 🎉</Empty>
        ) : (
          <Table head={["Order", "Store", "Status", "Driver", "Late by"]}>
            {delayed.items.map((o) => (
              <tr key={o.id}>
                <Td className="font-semibold">#{o.number}</Td>
                <Td>{o.store_name}</Td>
                <Td>
                  <Badge tone={ORDER_STATUS[o.status]?.tone}>{ORDER_STATUS[o.status]?.label}</Badge>
                </Td>
                <Td>{o.driver_name || "—"}</Td>
                <Td className="font-semibold text-red-600">{Math.max(0, -minutesUntil(o.promise_at))} min</Td>
              </tr>
            ))}
          </Table>
        )}
      </Card>
    </>
  );
}
