"use client";

import useSWR from "swr";
import { Badge, Button, Empty, Modal, Spinner, useAction } from "./ui";
import { post } from "@/lib/api";
import type { Driver } from "@/lib/types";

/** Lets an admin assign or reassign a delivery partner to a delivery. */
export function AssignDriverModal({ deliveryId, onClose, onDone }: { deliveryId: string | null; onClose: () => void; onDone: () => void }) {
  const { data } = useSWR<Driver[]>(deliveryId ? `/admin/drivers/available?delivery_id=${deliveryId}` : null);
  const { busy, run } = useAction();
  const sorted = [...(data ?? [])].sort((a, b) => Number(b.is_online) - Number(a.is_online) || (a.distance_km ?? 999) - (b.distance_km ?? 999));
  return (
    <Modal open={!!deliveryId} onClose={onClose} title="Assign delivery partner">
      {!data ? (
        <Spinner />
      ) : sorted.length === 0 ? (
        <Empty>No approved delivery partners available.</Empty>
      ) : (
        <ul className="divide-y divide-line">
          {sorted.map((d) => (
            <li key={d.user_id} className="flex items-center gap-3 py-3">
              <div className="min-w-0 flex-1">
                <div className="truncate font-medium">{d.name || d.phone}</div>
                <div className="text-xs text-ink-faint">
                  {d.vehicle_type} {d.vehicle_plate && `· ${d.vehicle_plate}`} {d.distance_km != null && `· ${d.distance_km} km from store`}
                </div>
              </div>
              {d.busy ? <Badge tone="amber">On delivery</Badge> : d.is_online ? <Badge tone="green">Online</Badge> : <Badge>Offline</Badge>}
              <Button
                size="sm"
                disabled={d.busy}
                loading={busy === d.user_id}
                onClick={() =>
                  run(d.user_id, () => post(`/admin/deliveries/${deliveryId}/assign`, { driver_id: d.user_id }), `Assigned to ${d.name || d.phone}`).then(
                    (ok) => ok && onDone(),
                  )
                }
              >
                Assign
              </Button>
            </li>
          ))}
        </ul>
      )}
    </Modal>
  );
}
