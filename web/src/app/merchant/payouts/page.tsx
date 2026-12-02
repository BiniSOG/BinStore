"use client";

import useSWR from "swr";
import { PageHeader } from "@/components/shell";
import { Badge, Card, Empty, Spinner, Stat, Table, Td } from "@/components/ui";
import { STATUS_TONE, date, dateTime, etb, label } from "@/lib/format";

interface Earnings {
  summary: { gross_sales: number; commission: number; refunds: number; net: number; unsettled: number; paid_out: number; commission_rate: number };
  entries: { order_number: string; type: string; amount: number; settled: boolean; created_at: string }[];
}
interface Payout {
  id: string;
  period_start: string;
  period_end: string;
  gross_sales: number;
  commission: number;
  refunds: number;
  net_amount: number;
  status: string;
  reference: string;
  completed_at: string | null;
}

export default function MerchantPayouts() {
  const { data } = useSWR<Earnings>("/merchant/earnings", { refreshInterval: 30000 });
  const { data: payouts } = useSWR<Payout[]>("/merchant/payouts", { refreshInterval: 30000 });
  const s = data?.summary;
  return (
    <>
      <PageHeader title="Earnings & payouts" description={s ? `Payout = sales − ${(s.commission_rate * 100).toFixed(1)}% commission − refunds` : undefined} />
      {!s ? (
        <Spinner />
      ) : (
        <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
          <Stat label="Total sales" value={etb(s.gross_sales)} />
          <Stat label="Commission" value={etb(s.commission)} />
          <Stat label="Next payout (unsettled)" value={etb(s.unsettled)} />
          <Stat label="Paid out" value={etb(s.paid_out)} />
        </div>
      )}
      <div className="mt-6 grid gap-6 lg:grid-cols-2">
        <Card title="Payouts">
          {!payouts ? (
            <Spinner />
          ) : payouts.length === 0 ? (
            <Empty>No payouts yet.</Empty>
          ) : (
            <Table head={["Period", "Sales", "Payout", "Status"]}>
              {payouts.map((p) => (
                <tr key={p.id}>
                  <Td className="text-xs">
                    {date(p.period_start)} – {date(p.period_end)}
                  </Td>
                  <Td className="tabular-nums">{etb(p.gross_sales)}</Td>
                  <Td className="font-semibold tabular-nums">{etb(p.net_amount)}</Td>
                  <Td>
                    <Badge tone={STATUS_TONE[p.status]}>{label(p.status)}</Badge>
                    {p.completed_at && <div className="mt-1 text-xs text-ink-faint">Paid {dateTime(p.completed_at)} · {p.reference}</div>}
                  </Td>
                </tr>
              ))}
            </Table>
          )}
        </Card>
        <Card title="Ledger">
          {!data ? (
            <Spinner />
          ) : data.entries.length === 0 ? (
            <Empty>Earnings appear here when orders are delivered.</Empty>
          ) : (
            <Table head={["Order", "Type", "Amount", "When"]}>
              {data.entries.map((e, i) => (
                <tr key={i}>
                  <Td className="font-medium">#{e.order_number}</Td>
                  <Td>
                    <Badge tone={e.type === "sale" ? "green" : e.type === "refund" ? "red" : "gray"}>{label(e.type)}</Badge>
                    {e.settled && <span className="ml-1 text-xs text-ink-faint">paid</span>}
                  </Td>
                  <Td className={`tabular-nums ${e.amount < 0 ? "text-red-600" : ""}`}>{etb(e.amount)}</Td>
                  <Td className="text-xs text-ink-soft">{dateTime(e.created_at)}</Td>
                </tr>
              ))}
            </Table>
          )}
        </Card>
      </div>
    </>
  );
}
