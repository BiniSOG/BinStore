"use client";

import { useState } from "react";
import useSWR from "swr";
import { PageHeader } from "@/components/shell";
import { Badge, Button, Card, Empty, Field, Input, Modal, Pager, Spinner, Tabs, Textarea, useAction } from "@/components/ui";
import { STATUS_TONE, dateTime, etb, label } from "@/lib/format";
import { post, privateUrl, type Paged } from "@/lib/api";

interface Issue {
  id: string;
  order_id: string;
  order_number: string;
  type: string;
  description: string;
  photo_urls: string[];
  refund_amount: number;
  status: string;
  resolution_note: string;
  created_at: string;
}

export default function IssuesPage() {
  const [status, setStatus] = useState("open");
  const [page, setPage] = useState(1);
  const { data, mutate } = useSWR<Paged<Issue>>(`/admin/issues?status=${status}&page=${page}&limit=20`);
  const [act, setAct] = useState<{ issue: Issue; action: "refund" | "reject" | "resolve" } | null>(null);
  const [amount, setAmount] = useState("");
  const [note, setNote] = useState("");
  const { busy, run } = useAction();

  return (
    <>
      <PageHeader title="Support issues" description="Item issues with photo evidence are refunded automatically; everything else waits for review here." />
      <Card
        title={
          <Tabs
            value={status}
            onChange={(v) => (setStatus(v), setPage(1))}
            options={[
              { value: "open", label: "Open" },
              { value: "refund_pending", label: "Refund pending" },
              { value: "refunded", label: "Refunded" },
              { value: "", label: "All" },
            ]}
          />
        }
      >
        {!data ? (
          <Spinner />
        ) : data.items.length === 0 ? (
          <Empty>Nothing to review.</Empty>
        ) : (
          <div className="divide-y divide-line">
            {data.items.map((i) => (
              <div key={i.id} className="flex flex-wrap gap-4 py-4">
                <div className="flex gap-2">
                  {i.photo_urls.map((u) => (
                    <a key={u} href={privateUrl(u)} target="_blank" rel="noreferrer">
                      {/* eslint-disable-next-line @next/next/no-img-element */}
                      <img src={privateUrl(u)} alt="Evidence" className="size-16 rounded-lg border border-line object-cover" />
                    </a>
                  ))}
                </div>
                <div className="min-w-60 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-semibold">#{i.order_number}</span>
                    <Badge tone="orange">{label(i.type)}</Badge>
                    <Badge tone={STATUS_TONE[i.status]}>{label(i.status)}</Badge>
                  </div>
                  <p className="mt-1 text-sm text-ink-soft">{i.description || "No description"}</p>
                  <p className="mt-1 text-xs text-ink-faint">
                    {dateTime(i.created_at)} · Claimed {etb(i.refund_amount)} {i.resolution_note && `· ${i.resolution_note}`}
                  </p>
                </div>
                {i.status === "open" && (
                  <div className="flex items-start gap-2">
                    <Button size="sm" onClick={() => (setAct({ issue: i, action: "refund" }), setAmount(String(i.refund_amount || "")), setNote(""))}>
                      Refund
                    </Button>
                    <Button size="sm" variant="secondary" onClick={() => (setAct({ issue: i, action: "resolve" }), setNote(""))}>
                      Resolve
                    </Button>
                    <Button size="sm" variant="ghost" onClick={() => (setAct({ issue: i, action: "reject" }), setNote(""))}>
                      Reject
                    </Button>
                  </div>
                )}
              </div>
            ))}
          </div>
        )}
        {data && <Pager page={page} total={data.total} limit={data.limit} onPage={setPage} />}
      </Card>
      <Modal
        open={!!act}
        onClose={() => setAct(null)}
        title={act ? `${label(act.action)} issue on #${act.issue.order_number}` : ""}
        footer={
          <Button
            loading={busy === "go"}
            variant={act?.action === "reject" ? "danger" : "primary"}
            onClick={() =>
              run("go", () => post(`/admin/issues/${act!.issue.id}/resolve`, { action: act!.action, amount: Number(amount) || 0, note }), "Issue updated").then(
                (ok) => ok && void (setAct(null), mutate()),
              )
            }
          >
            Confirm
          </Button>
        }
      >
        <div className="space-y-4">
          {act?.action === "refund" && (
            <Field label="Refund amount (ETB)">
              <Input type="number" min={0} value={amount} onChange={(e) => setAmount(e.target.value)} />
            </Field>
          )}
          <Field label="Note to customer">
            <Textarea rows={3} value={note} onChange={(e) => setNote(e.target.value)} />
          </Field>
        </div>
      </Modal>
    </>
  );
}
