"use client";

import { useState } from "react";
import useSWR from "swr";
import { PageHeader } from "@/components/shell";
import { AssignDriverModal } from "@/components/assign-driver";
import { Badge, Button, Card, Empty, Pager, Spinner, Table, Tabs, Td } from "@/components/ui";
import { STATUS_TONE, etb, label, timeAgo } from "@/lib/format";
import type { Paged } from "@/lib/api";
import type { Delivery } from "@/lib/types";

type Tab = "needs" | "active" | "all";

export default function DeliveriesPage() {
  const [tab, setTab] = useState<Tab>("needs");
  const [page, setPage] = useState(1);
  const [assign, setAssign] = useState<string | null>(null);
  const q = tab === "needs" ? "needs_admin=true" : tab === "active" ? "status=active" : "";
  const { data, mutate } = useSWR<Paged<Delivery>>(`/admin/deliveries?${q}&page=${page}&limit=20`, { refreshInterval: 5000 });

  return (
    <>
      <PageHeader
        title="Dispatch"
        description="Orders are offered to the nearest rider for 25 seconds, then reallocated. When nobody responds they land here for manual assignment."
      />
      <Card
        title={
          <Tabs<Tab>
            value={tab}
            onChange={(t) => (setTab(t), setPage(1))}
            options={[
              { value: "needs", label: "Needs assignment" },
              { value: "active", label: "In progress" },
              { value: "all", label: "All" },
            ]}
          />
        }
      >
        {!data ? (
          <Spinner />
        ) : data.items.length === 0 ? (
          <Empty>{tab === "needs" ? "Every packed order has a rider 🎉" : "No deliveries."}</Empty>
        ) : (
          <Table head={["Order", "Pickup", "Drop-off", "Distance", "Payout", "Status", "Rider", ""]}>
            {data.items.map((d) => (
              <tr key={d.id} className={d.needs_admin ? "bg-amber-50/60" : ""}>
                <Td className="font-semibold">
                  #{d.order_number}
                  <div className="text-xs font-normal text-ink-faint">{timeAgo(d.created_at)}</div>
                </Td>
                <Td>{d.store_name}</Td>
                <Td className="max-w-48 truncate">
                  {d.drop_address}
                  <div className="text-xs text-ink-faint">{d.subcity}</div>
                </Td>
                <Td>{d.distance_km} km</Td>
                <Td className="tabular-nums">{etb(d.payout)}</Td>
                <Td>
                  <Badge tone={STATUS_TONE[d.status]}>{label(d.status)}</Badge>
                  {d.needs_admin && <div className="mt-1 text-xs text-amber-700">{d.attempts} offers unanswered</div>}
                </Td>
                <Td>{d.driver_name || "—"}</Td>
                <Td>
                  {!["delivered", "cancelled"].includes(d.status) && (
                    <Button size="sm" variant={d.needs_admin ? "primary" : "secondary"} onClick={() => setAssign(d.id)}>
                      {d.driver_id ? "Reassign" : "Assign"}
                    </Button>
                  )}
                </Td>
              </tr>
            ))}
          </Table>
        )}
        {data && <Pager page={page} total={data.total} limit={data.limit} onPage={setPage} />}
      </Card>
      <AssignDriverModal
        deliveryId={assign}
        onClose={() => setAssign(null)}
        onDone={() => {
          setAssign(null);
          mutate();
        }}
      />
    </>
  );
}
