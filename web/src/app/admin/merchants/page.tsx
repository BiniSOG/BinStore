"use client";

import { useState } from "react";
import useSWR from "swr";
import { FileText, MapPin } from "lucide-react";
import { PageHeader } from "@/components/shell";
import { Badge, Button, Card, Empty, Field, Input, Modal, Pager, Spinner, Tabs, Textarea, useAction } from "@/components/ui";
import { STATUS_TONE, date, label } from "@/lib/format";
import { post, privateUrl, type Paged } from "@/lib/api";
import type { Merchant } from "@/lib/types";

type Tab = "pending" | "approved" | "suspended" | "rejected" | "";
type Act = { m: Merchant; kind: "approve" | "reject" | "suspend" | "reinstate" } | null;

export default function MerchantsPage() {
  const [tab, setTab] = useState<Tab>("pending");
  const [q, setQ] = useState("");
  const [page, setPage] = useState(1);
  const [act, setAct] = useState<Act>(null);
  const { data, mutate } = useSWR<Paged<Merchant>>(`/admin/merchants?status=${tab}&q=${encodeURIComponent(q)}&page=${page}&limit=12`);

  return (
    <>
      <PageHeader title="Merchants" description="Review KYC submissions, approve dark stores and manage suspensions. Suspended stores' products are hidden from customers." />
      <Card
        title={
          <Tabs<Tab>
            value={tab}
            onChange={(t) => (setTab(t), setPage(1))}
            options={[
              { value: "pending", label: "KYC review" },
              { value: "approved", label: "Approved" },
              { value: "suspended", label: "Suspended" },
              { value: "rejected", label: "Rejected" },
              { value: "", label: "All" },
            ]}
          />
        }
        actions={<Input placeholder="Search store or phone" value={q} onChange={(e) => setQ(e.target.value)} className="w-52" />}
      >
        {!data ? (
          <Spinner />
        ) : data.items.length === 0 ? (
          <Empty>No merchants here.</Empty>
        ) : (
          <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
            {data.items.map((m) => (
              <div key={m.id} className="flex flex-col rounded-xl border border-line p-4">
                <div className="flex items-start justify-between gap-2">
                  <div>
                    <div className="font-semibold">{m.business_name}</div>
                    <div className="text-xs text-ink-faint">
                      {m.owner_name} · {m.phone}
                    </div>
                  </div>
                  <Badge tone={STATUS_TONE[m.status]}>{label(m.status)}</Badge>
                </div>
                <div className="mt-3 space-y-1 text-xs text-ink-soft">
                  <div className="flex items-center gap-1.5">
                    <MapPin className="size-3.5" /> {m.address}, {m.subcity}
                  </div>
                  <div>License: {m.business_license_no} {m.tin && `· TIN ${m.tin}`}</div>
                  <div>
                    Applied {date(m.created_at)} · Commission {(m.commission_rate * 100).toFixed(1)}%
                  </div>
                  {m.status_reason && <div className="text-red-600">Reason: {m.status_reason}</div>}
                </div>
                <div className="mt-3 flex flex-wrap gap-2">
                  {m.documents.map((d) => (
                    <a key={d.id} href={privateUrl(d.url)} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 rounded-md bg-muted px-2 py-1 text-xs font-medium hover:bg-brand-soft">
                      <FileText className="size-3.5" /> {label(d.doc_type)}
                    </a>
                  ))}
                </div>
                <div className="mt-auto flex gap-2 pt-4">
                  {m.status === "pending" && (
                    <>
                      <Button size="sm" onClick={() => setAct({ m, kind: "approve" })}>
                        Approve
                      </Button>
                      <Button size="sm" variant="secondary" onClick={() => setAct({ m, kind: "reject" })}>
                        Reject
                      </Button>
                    </>
                  )}
                  {m.status === "approved" && (
                    <Button size="sm" variant="danger" onClick={() => setAct({ m, kind: "suspend" })}>
                      Suspend
                    </Button>
                  )}
                  {m.status === "suspended" && (
                    <Button size="sm" onClick={() => setAct({ m, kind: "reinstate" })}>
                      Reinstate
                    </Button>
                  )}
                </div>
              </div>
            ))}
          </div>
        )}
        {data && <Pager page={page} total={data.total} limit={data.limit} onPage={setPage} />}
      </Card>
      <ActionModal act={act} onClose={() => setAct(null)} onDone={() => (setAct(null), mutate())} />
    </>
  );
}

function ActionModal({ act, onClose, onDone }: { act: Act; onClose: () => void; onDone: () => void }) {
  const [reason, setReason] = useState("");
  const [rate, setRate] = useState("10");
  const { busy, run } = useAction();
  if (!act) return null;
  const needsReason = act.kind === "reject" || act.kind === "suspend";
  const submit = () =>
    run(
      "go",
      () => post(`/admin/merchants/${act.m.id}/${act.kind}`, act.kind === "approve" ? { commission_rate: Number(rate) / 100 } : { reason }),
      `${act.m.business_name}: ${act.kind}d`,
    ).then((ok) => ok && onDone());
  return (
    <Modal
      open
      onClose={onClose}
      title={`${label(act.kind)} ${act.m.business_name}`}
      footer={
        <Button variant={needsReason ? "danger" : "primary"} loading={busy === "go"} onClick={submit}>
          Confirm
        </Button>
      }
    >
      {act.kind === "approve" && (
        <Field label="Commission rate (%)" hint="Payout = sales − commission">
          <Input type="number" min={0} max={50} step={0.5} value={rate} onChange={(e) => setRate(e.target.value)} />
        </Field>
      )}
      {needsReason && (
        <Field label="Reason (sent to the merchant)">
          <Textarea rows={3} value={reason} onChange={(e) => setReason(e.target.value)} />
        </Field>
      )}
      {act.kind === "reinstate" && <p className="text-sm">The store will be visible to customers again.</p>}
    </Modal>
  );
}
