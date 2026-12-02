"use client";

import Link from "next/link";
import useSWR from "swr";
import { PageHeader } from "@/components/shell";
import { Badge, Card, Empty, Spinner, Stat } from "@/components/ui";
import { ORDER_STATUS, etb, minutesUntil } from "@/lib/format";
import type { Paged } from "@/lib/api";
import type { Order, Product } from "@/lib/types";

interface Dash {
  today_orders: number;
  today_sales: number;
  pending_accept: number;
  to_pack: number;
  awaiting_rider: number;
  rating: number;
  rating_count: number;
}

export default function MerchantDashboard() {
  const { data: d } = useSWR<Dash>("/merchant/dashboard", { refreshInterval: 15000 });
  const { data: inv } = useSWR<{ total: number; low_stock: number; out_of_stock: number }>("/merchant/inventory/summary", { refreshInterval: 30000 });
  const { data: active } = useSWR<Paged<Order>>("/merchant/orders?tab=active&limit=6", { refreshInterval: 10000 });
  const { data: low } = useSWR<Paged<Product>>("/merchant/products?stock=low&limit=6", { refreshInterval: 30000 });

  return (
    <>
      <PageHeader title="Today" description="Live view of your store." />
      {!d ? (
        <Spinner />
      ) : (
        <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
          <Stat label="Sales today" value={etb(d.today_sales)} sub={`${d.today_orders} orders`} />
          <Stat label="Waiting for you" value={d.pending_accept + d.to_pack} sub={`${d.pending_accept} to accept · ${d.to_pack} to pack`} tone={d.pending_accept ? "bad" : undefined} />
          <Stat label="Awaiting pickup" value={d.awaiting_rider} sub="Packed orders" />
          <Stat label="Rating" value={d.rating_count ? `${d.rating} ★` : "—"} sub={`${d.rating_count} ratings`} />
        </div>
      )}
      <div className="mt-6 grid gap-6 lg:grid-cols-2">
        <Card title="Active orders (by promise time)" actions={<Link className="text-xs font-semibold text-brand" href="/merchant/orders">Open queue</Link>}>
          {!active ? (
            <Spinner />
          ) : active.items.length === 0 ? (
            <Empty>No active orders.</Empty>
          ) : (
            <ul className="divide-y divide-line">
              {active.items.map((o) => {
                const m = minutesUntil(o.promise_at);
                return (
                  <li key={o.id} className="flex items-center gap-3 py-3 text-sm">
                    <span className="font-semibold">#{o.number}</span>
                    <Badge tone={ORDER_STATUS[o.status]?.tone}>{ORDER_STATUS[o.status]?.label}</Badge>
                    <span className="text-ink-soft">{o.item_count} items</span>
                    <span className={`ml-auto font-semibold tabular-nums ${m < 5 ? "text-red-600" : "text-ink"}`}>{m >= 0 ? `${m} min left` : `${-m} min late`}</span>
                  </li>
                );
              })}
            </ul>
          )}
        </Card>
        <Card
          title={`Low stock (${inv?.low_stock ?? 0}) · Out of stock (${inv?.out_of_stock ?? 0})`}
          actions={<Link className="text-xs font-semibold text-brand" href="/merchant/products?stock=low">Restock</Link>}
        >
          {!low ? (
            <Spinner />
          ) : low.items.length === 0 ? (
            <Empty>Stock levels look healthy.</Empty>
          ) : (
            <ul className="divide-y divide-line">
              {low.items.map((p) => (
                <li key={p.id} className="flex items-center justify-between bg-yellow-50 px-2 py-2.5 text-sm">
                  <span className="font-medium">{p.name}</span>
                  <span className="font-semibold text-amber-700">{p.stock} left</span>
                </li>
              ))}
            </ul>
          )}
        </Card>
      </div>
    </>
  );
}
