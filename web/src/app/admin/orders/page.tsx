"use client";

import { Suspense, useState } from "react";
import { useSearchParams } from "next/navigation";
import useSWR from "swr";
import { AlertTriangle } from "lucide-react";
import { PageHeader } from "@/components/shell";
import { AssignDriverModal } from "@/components/assign-driver";
import { Badge, Button, Card, Empty, Field, Input, Modal, Pager, Select, Spinner, Table, Td, Textarea, useAction } from "@/components/ui";
import { ORDER_STATUS, dateTime, etb, label } from "@/lib/format";
import { get, post, type Paged } from "@/lib/api";
import type { Delivery, Order } from "@/lib/types";

function OrdersInner() {
  const params = useSearchParams();
  const [status, setStatus] = useState("");
  const [delayed, setDelayed] = useState(params.get("delayed") === "1");
  const [q, setQ] = useState("");
  const [page, setPage] = useState(1);
  const [openId, setOpenId] = useState<string | null>(null);
  const query = new URLSearchParams({ status, q, page: String(page), limit: "20", ...(delayed ? { delayed: "true" } : {}) });
  const { data, mutate } = useSWR<Paged<Order>>(`/admin/orders?${query}`, { refreshInterval: 15000 });

  return (
    <>
      <PageHeader title="Orders" description="All orders across the network. Delayed orders (> 30 min) are flagged." />
      <Card
        title={`${data?.total ?? "…"} orders`}
        actions={
          <>
            <Input placeholder="Order # or phone" value={q} onChange={(e) => (setQ(e.target.value), setPage(1))} className="w-44" />
            <Select value={status} onChange={(e) => (setStatus(e.target.value), setPage(1))} className="w-44">
              <option value="">All statuses</option>
              <option value="active">Active</option>
              {Object.entries(ORDER_STATUS).map(([k, v]) => (
                <option key={k} value={k}>
                  {v.label}
                </option>
              ))}
            </Select>
            <label className="flex items-center gap-2 text-xs font-medium">
              <input type="checkbox" checked={delayed} onChange={(e) => (setDelayed(e.target.checked), setPage(1))} className="accent-red-600" /> Delayed only
            </label>
          </>
        }
      >
        {!data ? (
          <Spinner />
        ) : data.items.length === 0 ? (
          <Empty>No orders match these filters.</Empty>
        ) : (
          <Table head={["Order", "Placed", "Customer", "Store", "Total", "Payment", "Status", ""]}>
            {data.items.map((o) => (
              <tr key={o.id} className={o.is_delayed && !["delivered", "cancelled", "rejected"].includes(o.status) ? "bg-red-50/60" : ""}>
                <Td className="font-semibold">
                  <span className="flex items-center gap-1.5">
                    {o.is_delayed && !["delivered", "cancelled", "rejected"].includes(o.status) && <AlertTriangle className="size-3.5 text-red-600" />}#{o.number}
                  </span>
                </Td>
                <Td className="text-ink-soft">{dateTime(o.placed_at ?? o.created_at)}</Td>
                <Td>
                  {o.customer_name || "—"}
                  <div className="text-xs text-ink-faint">{o.subcity}</div>
                </Td>
                <Td>{o.store_name}</Td>
                <Td className="tabular-nums">{etb(o.total)}</Td>
                <Td>
                  <span className="capitalize">{o.payment_method}</span>
                  <div className="text-xs text-ink-faint">{label(o.payment_status)}</div>
                </Td>
                <Td>
                  <Badge tone={ORDER_STATUS[o.status]?.tone}>{ORDER_STATUS[o.status]?.label}</Badge>
                </Td>
                <Td>
                  <Button size="sm" variant="secondary" onClick={() => setOpenId(o.id)}>
                    Details
                  </Button>
                </Td>
              </tr>
            ))}
          </Table>
        )}
        {data && <Pager page={page} total={data.total} limit={data.limit} onPage={setPage} />}
      </Card>
      <OrderDetail id={openId} onClose={() => setOpenId(null)} onChanged={() => mutate()} />
    </>
  );
}

function OrderDetail({ id, onClose, onChanged }: { id: string | null; onClose: () => void; onChanged: () => void }) {
  const { data: o, mutate } = useSWR<Order>(id ? `/admin/orders/${id}` : null, { refreshInterval: 10000 });
  const [assignFor, setAssignFor] = useState<string | null>(null);
  const [cancelling, setCancelling] = useState(false);
  const [reason, setReason] = useState("");
  const { busy, run } = useAction();

  const openAssign = async () => {
    const res = await get<Paged<Delivery>>(`/admin/deliveries?order_id=${id}`);
    if (res.items[0]) setAssignFor(res.items[0].id);
  };
  const canAssign = o && ["packed", "driver_assigned", "on_the_way"].includes(o.status);
  const canCancel = o && !["delivered", "cancelled", "rejected"].includes(o.status);

  return (
    <>
      <Modal
        open={!!id}
        onClose={onClose}
        wide
        title={o ? `Order #${o.number}` : "Order"}
        footer={
          o && (
            <>
              {canCancel && (
                <Button variant="danger" onClick={() => setCancelling(true)}>
                  Cancel & refund
                </Button>
              )}
              {canAssign && <Button onClick={openAssign}>{o.driver_id ? "Reassign driver" : "Assign driver"}</Button>}
            </>
          )
        }
      >
        {!o ? (
          <Spinner />
        ) : (
          <div className="grid gap-6 md:grid-cols-2">
            <div className="space-y-4 text-sm">
              <div className="flex flex-wrap gap-2">
                <Badge tone={ORDER_STATUS[o.status]?.tone}>{ORDER_STATUS[o.status]?.label}</Badge>
                {o.is_delayed && <Badge tone="red">Delayed</Badge>}
                <Badge tone="gray">{label(o.payment_status)}</Badge>
              </div>
              <dl className="grid grid-cols-2 gap-x-4 gap-y-2">
                <dt className="text-ink-faint">Customer</dt>
                <dd>
                  {o.customer_name} <span className="text-ink-faint">{o.customer_phone}</span>
                </dd>
                <dt className="text-ink-faint">Store</dt>
                <dd>{o.store_name}</dd>
                <dt className="text-ink-faint">Deliver to</dt>
                <dd>
                  {o.drop_address?.line1}, {o.subcity}
                </dd>
                <dt className="text-ink-faint">Driver</dt>
                <dd>{o.driver_name ? `${o.driver_name} · ${o.driver_vehicle}` : "—"}</dd>
                <dt className="text-ink-faint">Promised by</dt>
                <dd>{dateTime(o.promise_at)}</dd>
                {o.reason && (
                  <>
                    <dt className="text-ink-faint">Reason</dt>
                    <dd>{o.reason}</dd>
                  </>
                )}
              </dl>
              <div className="rounded-xl bg-muted p-3">
                {o.items.map((i) => (
                  <div key={i.id} className="flex justify-between py-1">
                    <span>
                      {i.quantity} × {i.name}
                    </span>
                    <span className="tabular-nums">{etb(i.line_total)}</span>
                  </div>
                ))}
                <div className="mt-2 space-y-1 border-t border-line pt-2 text-xs text-ink-soft">
                  <div className="flex justify-between">
                    <span>Discount {o.coupon_code && `(${o.coupon_code})`}</span>
                    <span>−{etb(o.discount)}</span>
                  </div>
                  <div className="flex justify-between">
                    <span>Delivery fee</span>
                    <span>{etb(o.delivery_fee)}</span>
                  </div>
                  <div className="flex justify-between">
                    <span>Tip</span>
                    <span>{etb(o.tip)}</span>
                  </div>
                  {o.refunded_amount > 0 && (
                    <div className="flex justify-between text-violet-700">
                      <span>Refunded</span>
                      <span>−{etb(o.refunded_amount)}</span>
                    </div>
                  )}
                  <div className="flex justify-between text-sm font-semibold text-ink">
                    <span>Total</span>
                    <span>{etb(o.total)}</span>
                  </div>
                </div>
              </div>
              {o.rating && (
                <p className="text-sm">
                  Rated {"★".repeat(o.rating.stars)} {o.rating.feedback && `— “${o.rating.feedback}”`}
                </p>
              )}
            </div>
            <div>
              <h4 className="mb-3 text-xs font-semibold tracking-wide text-ink-faint uppercase">Timeline</h4>
              <ol className="relative space-y-4 border-l border-line pl-5">
                {o.timeline?.map((t, i) => (
                  <li key={i}>
                    <span className="absolute -left-1.5 mt-1 size-3 rounded-full border-2 border-white bg-brand" />
                    <div className="text-sm font-medium">{ORDER_STATUS[t.status]?.label ?? t.status}</div>
                    <div className="text-xs text-ink-faint">
                      {dateTime(t.created_at)} · {t.actor} {t.note && `· ${t.note}`}
                    </div>
                  </li>
                ))}
              </ol>
            </div>
          </div>
        )}
      </Modal>
      <Modal
        open={cancelling}
        onClose={() => setCancelling(false)}
        title="Cancel order"
        footer={
          <Button
            variant="danger"
            loading={busy === "cancel"}
            onClick={() =>
              run("cancel", () => post(`/admin/orders/${id}/cancel`, { reason }), "Order cancelled; refund requested").then((ok) => {
                if (ok) {
                  setCancelling(false);
                  mutate();
                  onChanged();
                }
              })
            }
          >
            Cancel order
          </Button>
        }
      >
        <Field label="Reason (shared with customer)">
          <Textarea rows={3} value={reason} onChange={(e) => setReason(e.target.value)} />
        </Field>
      </Modal>
      <AssignDriverModal
        deliveryId={assignFor}
        onClose={() => setAssignFor(null)}
        onDone={() => {
          setAssignFor(null);
          setTimeout(() => (mutate(), onChanged()), 800);
        }}
      />
    </>
  );
}

export default function OrdersPage() {
  return (
    <Suspense>
      <OrdersInner />
    </Suspense>
  );
}
