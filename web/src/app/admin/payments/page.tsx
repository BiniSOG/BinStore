"use client";

import { useState } from "react";
import useSWR from "swr";
import { PageHeader } from "@/components/shell";
import { Badge, Button, Card, Empty, Field, Input, Modal, Pager, Select, Spinner, Stat, Table, Tabs, Td, useAction } from "@/components/ui";
import { STATUS_TONE, dateTime, date, etb, label } from "@/lib/format";
import { post, type Paged } from "@/lib/api";

interface Balance {
  merchant_id: string;
  merchant_name: string;
  commission_rate: number;
  orders: number;
  gross_sales: number;
  commission: number;
  refunds: number;
  net: number;
  unsettled: number;
  paid_out: number;
}
interface Payout {
  id: string;
  merchant_name: string;
  period_start: string;
  period_end: string;
  gross_sales: number;
  commission: number;
  refunds: number;
  net_amount: number;
  status: string;
  reference: string;
  created_at: string;
  completed_at: string | null;
}
interface Payment {
  id: string;
  order_number: string;
  amount: number;
  method: string;
  status: string;
  refunded_amount: number;
  failure_reason: string;
  created_at: string;
}

type Tab = "commissions" | "payouts" | "transactions";

export default function PaymentsPage() {
  const [tab, setTab] = useState<Tab>("commissions");
  return (
    <>
      <PageHeader title="Payments & payouts" description="Merchant payout = sales − commission − refunds." />
      <div className="mb-4">
        <Tabs<Tab>
          value={tab}
          onChange={setTab}
          options={[
            { value: "commissions", label: "Commissions" },
            { value: "payouts", label: "Payouts" },
            { value: "transactions", label: "Transactions" },
          ]}
        />
      </div>
      {tab === "commissions" && <Commissions />}
      {tab === "payouts" && <Payouts />}
      {tab === "transactions" && <Transactions />}
    </>
  );
}

function Commissions() {
  const { data, mutate } = useSWR<{ merchants: Balance[]; totals: Balance }>("/admin/commissions");
  const { busy, run } = useAction();
  if (!data) return <Spinner />;
  const t = data.totals;
  return (
    <>
      <div className="mb-4 grid grid-cols-2 gap-3 lg:grid-cols-4">
        <Stat label="Merchant sales" value={etb(t.gross_sales)} />
        <Stat label="Commission earned" value={etb(t.commission)} />
        <Stat label="Refunds charged back" value={etb(t.refunds)} />
        <Stat label="Unsettled payable" value={etb(t.unsettled)} />
      </div>
      <Card title="By merchant">
        {data.merchants.length === 0 ? (
          <Empty>No merchants yet.</Empty>
        ) : (
          <Table head={["Merchant", "Rate", "Orders", "Sales", "Commission", "Refunds", "Unsettled", "Paid out", ""]}>
            {data.merchants.map((m) => (
              <tr key={m.merchant_id}>
                <Td className="font-medium">{m.merchant_name}</Td>
                <Td>{(m.commission_rate * 100).toFixed(1)}%</Td>
                <Td>{m.orders}</Td>
                <Td className="tabular-nums">{etb(m.gross_sales)}</Td>
                <Td className="tabular-nums">{etb(m.commission)}</Td>
                <Td className="tabular-nums">{etb(m.refunds)}</Td>
                <Td className="font-semibold tabular-nums">{etb(m.unsettled)}</Td>
                <Td className="tabular-nums text-ink-soft">{etb(m.paid_out)}</Td>
                <Td>
                  <Button
                    size="sm"
                    disabled={m.unsettled <= 0}
                    loading={busy === m.merchant_id}
                    onClick={() => run(m.merchant_id, () => post("/admin/payouts", { merchant_id: m.merchant_id }), "Payout created — mark it paid after the transfer").then(() => mutate())}
                  >
                    Create payout
                  </Button>
                </Td>
              </tr>
            ))}
          </Table>
        )}
      </Card>
    </>
  );
}

function Payouts() {
  const [status, setStatus] = useState("pending");
  const { data, mutate } = useSWR<Payout[]>(`/admin/payouts?status=${status}`);
  const [complete, setComplete] = useState<Payout | null>(null);
  const [ref, setRef] = useState("");
  const { busy, run } = useAction();
  return (
    <Card
      title="Payouts"
      actions={
        <Select value={status} onChange={(e) => setStatus(e.target.value)} className="w-36">
          <option value="pending">Pending</option>
          <option value="completed">Completed</option>
          <option value="">All</option>
        </Select>
      }
    >
      {!data ? (
        <Spinner />
      ) : data.length === 0 ? (
        <Empty>No payouts.</Empty>
      ) : (
        <Table head={["Merchant", "Period", "Sales", "Commission", "Refunds", "Payout", "Status", ""]}>
          {data.map((p) => (
            <tr key={p.id}>
              <Td className="font-medium">{p.merchant_name}</Td>
              <Td className="text-xs text-ink-soft">
                {date(p.period_start)} – {date(p.period_end)}
              </Td>
              <Td className="tabular-nums">{etb(p.gross_sales)}</Td>
              <Td className="tabular-nums">−{etb(p.commission)}</Td>
              <Td className="tabular-nums">−{etb(p.refunds)}</Td>
              <Td className="font-semibold tabular-nums">{etb(p.net_amount)}</Td>
              <Td>
                <Badge tone={STATUS_TONE[p.status]}>{label(p.status)}</Badge>
                {p.reference && <div className="mt-1 text-xs text-ink-faint">Ref {p.reference}</div>}
              </Td>
              <Td>
                {p.status === "pending" && (
                  <Button size="sm" onClick={() => (setComplete(p), setRef(""))}>
                    Mark paid
                  </Button>
                )}
              </Td>
            </tr>
          ))}
        </Table>
      )}
      <Modal
        open={!!complete}
        onClose={() => setComplete(null)}
        title={`Mark ${etb(complete?.net_amount)} as paid`}
        footer={
          <Button loading={busy === "c"} onClick={() => run("c", () => post(`/admin/payouts/${complete!.id}/complete`, { reference: ref }), "Payout completed; merchant notified").then((ok) => ok && void (setComplete(null), mutate()))}>
            Confirm transfer
          </Button>
        }
      >
        <Field label="Bank transfer reference">
          <Input value={ref} onChange={(e) => setRef(e.target.value)} placeholder="e.g. CBE FT2612345" />
        </Field>
      </Modal>
    </Card>
  );
}

function Transactions() {
  const [status, setStatus] = useState("");
  const [method, setMethod] = useState("");
  const [page, setPage] = useState(1);
  const { data } = useSWR<Paged<Payment>>(`/admin/payments?status=${status}&method=${method}&page=${page}&limit=25`);
  return (
    <Card
      title="Customer payments"
      actions={
        <>
          <Select value={method} onChange={(e) => (setMethod(e.target.value), setPage(1))} className="w-36">
            <option value="">All methods</option>
            <option value="telebirr">TeleBirr</option>
            <option value="chapa">Chapa</option>
            <option value="arifpay">ArifPay</option>
          </Select>
          <Select value={status} onChange={(e) => (setStatus(e.target.value), setPage(1))} className="w-40">
            <option value="">All statuses</option>
            {["pending", "succeeded", "failed", "refunded", "partially_refunded"].map((s) => (
              <option key={s} value={s}>
                {label(s)}
              </option>
            ))}
          </Select>
        </>
      }
    >
      {!data ? (
        <Spinner />
      ) : data.items.length === 0 ? (
        <Empty>No transactions.</Empty>
      ) : (
        <Table head={["Order", "Date", "Method", "Amount", "Refunded", "Status"]}>
          {data.items.map((p) => (
            <tr key={p.id}>
              <Td className="font-medium">#{p.order_number}</Td>
              <Td className="text-ink-soft">{dateTime(p.created_at)}</Td>
              <Td className="capitalize">{p.method}</Td>
              <Td className="tabular-nums">{etb(p.amount)}</Td>
              <Td className="tabular-nums">{p.refunded_amount ? etb(p.refunded_amount) : "—"}</Td>
              <Td>
                <Badge tone={STATUS_TONE[p.status]}>{label(p.status)}</Badge>
                {p.failure_reason && <div className="mt-1 text-xs text-red-600">{p.failure_reason}</div>}
              </Td>
            </tr>
          ))}
        </Table>
      )}
      {data && <Pager page={page} total={data.total} limit={data.limit} onPage={setPage} />}
    </Card>
  );
}
