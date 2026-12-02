"use client";

import { useEffect, useState } from "react";
import useSWR from "swr";
import { Bike, Clock, MapPin, PackageCheck } from "lucide-react";
import { PageHeader } from "@/components/shell";
import { Badge, Button, Card, Empty, Field, Modal, Pager, Spinner, Tabs, Textarea, useAction } from "@/components/ui";
import { ORDER_STATUS, dateTime, etb, minutesUntil } from "@/lib/format";
import { post, type Paged } from "@/lib/api";
import type { Order } from "@/lib/types";

type Tab = "active" | "past";

function useNow(ms = 30000) {
  const [, setT] = useState(0);
  useEffect(() => {
    const i = setInterval(() => setT((x) => x + 1), ms);
    return () => clearInterval(i);
  }, [ms]);
}

export default function MerchantOrders() {
  const [tab, setTab] = useState<Tab>("active");
  const [page, setPage] = useState(1);
  const { data, mutate } = useSWR<Paged<Order>>(`/merchant/orders?tab=${tab}&page=${page}&limit=20`, { refreshInterval: 8000 });
  const [rejecting, setRejecting] = useState<Order | null>(null);
  const [reason, setReason] = useState("");
  const { busy, run } = useAction();
  useNow();

  const act = (o: Order, action: "accept" | "packed", msg: string) => run(o.id + action, () => post(`/merchant/orders/${o.id}/${action}`), msg).then(() => mutate());

  return (
    <>
      <PageHeader title="Orders" description="Active orders are sorted by promise time — the most urgent are at the top." />
      <div className="mb-4">
        <Tabs<Tab>
          value={tab}
          onChange={(t) => (setTab(t), setPage(1))}
          options={[
            { value: "active", label: "Active" },
            { value: "past", label: "Past" },
          ]}
        />
      </div>
      {!data ? (
        <Spinner />
      ) : data.items.length === 0 ? (
        <Card>
          <Empty>{tab === "active" ? "No active orders. New orders appear here instantly with a sound alert." : "No past orders yet."}</Empty>
        </Card>
      ) : (
        <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          {data.items.map((o) => {
            const m = minutesUntil(o.promise_at);
            const urgent = tab === "active" && m < 5;
            return (
              <div key={o.id} className={`flex flex-col rounded-2xl border bg-surface p-4 shadow-sm ${urgent ? "border-red-300" : "border-line"}`}>
                <div className="flex items-center justify-between">
                  <span className="text-lg font-bold">#{o.number}</span>
                  <Badge tone={ORDER_STATUS[o.status]?.tone}>{ORDER_STATUS[o.status]?.label}</Badge>
                </div>
                {tab === "active" ? (
                  <div className={`mt-1 flex items-center gap-1.5 text-sm font-semibold ${urgent ? "text-red-600" : "text-ink-soft"}`}>
                    <Clock className="size-4" /> {m >= 0 ? `Promise in ${m} min` : `${-m} min past promise`}
                  </div>
                ) : (
                  <div className="mt-1 text-xs text-ink-faint">{dateTime(o.placed_at)}</div>
                )}
                <ul className="my-3 space-y-1 rounded-xl bg-muted p-3 text-sm">
                  {o.items.map((i) => (
                    <li key={i.id} className="flex justify-between gap-2">
                      <span>
                        <b>{i.quantity}×</b> {i.name} <span className="text-ink-faint">{i.unit}</span>
                      </span>
                      <span className="tabular-nums text-ink-soft">{etb(i.line_total)}</span>
                    </li>
                  ))}
                </ul>
                <div className="space-y-1 text-xs text-ink-soft">
                  <div className="flex items-center gap-1.5">
                    <MapPin className="size-3.5" /> {o.subcity || o.drop_address?.line1}
                  </div>
                  {o.driver_name && (
                    <div className="flex items-center gap-1.5">
                      <Bike className="size-3.5" /> {o.driver_name} · {o.driver_vehicle}
                    </div>
                  )}
                  {o.notes && <div className="rounded bg-amber-50 p-2 text-amber-800">Note: {o.notes}</div>}
                  {o.reason && <div className="text-red-600">Reason: {o.reason}</div>}
                </div>
                <div className="mt-3 flex items-center justify-between border-t border-line pt-3">
                  <span className="font-semibold tabular-nums">{etb(o.subtotal)}</span>
                  <div className="flex gap-2">
                    {o.status === "placed" && (
                      <>
                        <Button size="sm" variant="secondary" onClick={() => (setRejecting(o), setReason(""))}>
                          Reject
                        </Button>
                        <Button size="sm" loading={busy === o.id + "accept"} onClick={() => act(o, "accept", `#${o.number} accepted`)}>
                          Accept
                        </Button>
                      </>
                    )}
                    {o.status === "confirmed" && (
                      <Button size="sm" loading={busy === o.id + "packed"} onClick={() => act(o, "packed", `#${o.number} ready for pickup`)}>
                        <PackageCheck className="size-4" /> Mark packed
                      </Button>
                    )}
                    {o.status === "packed" && <span className="text-xs font-medium text-ink-faint">Finding a rider…</span>}
                    {o.status === "driver_assigned" && <span className="text-xs font-medium text-ink-faint">Rider on the way to store</span>}
                  </div>
                </div>
              </div>
            );
          })}
        </div>
      )}
      {data && <Pager page={page} total={data.total} limit={data.limit} onPage={setPage} />}
      <Modal
        open={!!rejecting}
        onClose={() => setRejecting(null)}
        title={`Reject #${rejecting?.number}`}
        footer={
          <Button
            variant="danger"
            loading={busy === "reject"}
            onClick={() => run("reject", () => post(`/merchant/orders/${rejecting!.id}/reject`, { reason }), "Order rejected — customer will be refunded").then((ok) => ok && void (setRejecting(null), mutate()))}
          >
            Reject order
          </Button>
        }
      >
        <p className="mb-3 text-sm text-ink-soft">The customer is refunded automatically and notified.</p>
        <Field label="Reason">
          <Textarea rows={3} value={reason} onChange={(e) => setReason(e.target.value)} placeholder="e.g. Items out of stock" />
        </Field>
      </Modal>
    </>
  );
}
