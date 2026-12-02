"use client";

import { useState } from "react";
import useSWR from "swr";
import { FileText } from "lucide-react";
import { PageHeader } from "@/components/shell";
import { Badge, Button, Card, Empty, Field, Input, Modal, Pager, Spinner, Table, Tabs, Td, Textarea, useAction } from "@/components/ui";
import { STATUS_TONE, dateTime, label, timeAgo } from "@/lib/format";
import { post, privateUrl, type Paged } from "@/lib/api";
import type { Driver } from "@/lib/types";

type Tab = "pending" | "approved" | "rejected" | "";

export default function DriversPage() {
  const [tab, setTab] = useState<Tab>("pending");
  const [q, setQ] = useState("");
  const [page, setPage] = useState(1);
  const [reject, setReject] = useState<Driver | null>(null);
  const [reason, setReason] = useState("");
  const { data, mutate } = useSWR<Paged<Driver>>(`/admin/drivers?kyc_status=${tab}&q=${encodeURIComponent(q)}&page=${page}&limit=20`, { refreshInterval: 20000 });
  const { busy, run } = useAction();

  return (
    <>
      <PageHeader title="Delivery partners" description="KYC is mandatory before a partner's first delivery. Partners with 3 cancellations in a week are blocked for 2 days." />
      <Card
        title={
          <Tabs<Tab>
            value={tab}
            onChange={(t) => (setTab(t), setPage(1))}
            options={[
              { value: "pending", label: "KYC review" },
              { value: "approved", label: "Approved" },
              { value: "rejected", label: "Rejected" },
              { value: "", label: "All" },
            ]}
          />
        }
        actions={<Input placeholder="Search name or phone" value={q} onChange={(e) => setQ(e.target.value)} className="w-52" />}
      >
        {!data ? (
          <Spinner />
        ) : data.items.length === 0 ? (
          <Empty>No delivery partners here.</Empty>
        ) : (
          <Table head={["Partner", "Vehicle", "KYC documents", "Status", "Last seen", ""]}>
            {data.items.map((d) => (
              <tr key={d.user_id}>
                <Td>
                  <div className="font-medium">{d.name || "—"}</div>
                  <div className="text-xs text-ink-faint">{d.phone}</div>
                </Td>
                <Td className="capitalize">
                  {d.vehicle_type.replace("_", " ")}
                  <div className="text-xs text-ink-faint">{d.vehicle_plate}</div>
                </Td>
                <Td>
                  <div className="flex flex-wrap gap-1.5">
                    {(d.documents ?? []).map((doc) => (
                      <a key={doc.id} href={privateUrl(doc.url)} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 rounded bg-muted px-1.5 py-0.5 text-xs hover:bg-brand-soft">
                        <FileText className="size-3" /> {label(doc.doc_type)}
                      </a>
                    ))}
                  </div>
                </Td>
                <Td>
                  <div className="flex flex-wrap gap-1">
                    <Badge tone={STATUS_TONE[d.kyc_status]}>KYC {label(d.kyc_status)}</Badge>
                    {d.is_blocked && <Badge tone="red">Blocked until {dateTime(d.blocked_until)}</Badge>}
                    {d.is_online && <Badge tone="green">Online</Badge>}
                    {d.busy && <Badge tone="amber">On delivery</Badge>}
                  </div>
                </Td>
                <Td className="text-ink-soft">{timeAgo(d.last_seen_at)}</Td>
                <Td>
                  <div className="flex gap-2">
                    {d.kyc_status === "pending" && (
                      <>
                        <Button size="sm" loading={busy === d.user_id} onClick={() => run(d.user_id, () => post(`/admin/drivers/${d.user_id}/kyc/approve`), "KYC approved").then(() => mutate())}>
                          Approve
                        </Button>
                        <Button size="sm" variant="secondary" onClick={() => (setReject(d), setReason(""))}>
                          Reject
                        </Button>
                      </>
                    )}
                    {d.is_blocked && (
                      <Button size="sm" variant="secondary" loading={busy === `u${d.user_id}`} onClick={() => run(`u${d.user_id}`, () => post(`/admin/drivers/${d.user_id}/unblock`), "Unblocked").then(() => mutate())}>
                        Unblock
                      </Button>
                    )}
                  </div>
                </Td>
              </tr>
            ))}
          </Table>
        )}
        {data && <Pager page={page} total={data.total} limit={data.limit} onPage={setPage} />}
      </Card>
      <Modal
        open={!!reject}
        onClose={() => setReject(null)}
        title={`Reject KYC — ${reject?.name}`}
        footer={
          <Button
            variant="danger"
            loading={busy === "rej"}
            onClick={() => run("rej", () => post(`/admin/drivers/${reject!.user_id}/kyc/reject`, { reason }), "KYC rejected").then((ok) => ok && void (setReject(null), mutate()))}
          >
            Reject
          </Button>
        }
      >
        <Field label="What needs fixing? (sent to the partner)">
          <Textarea rows={3} value={reason} onChange={(e) => setReason(e.target.value)} placeholder="e.g. Driving license photo is blurry" />
        </Field>
      </Modal>
    </>
  );
}
