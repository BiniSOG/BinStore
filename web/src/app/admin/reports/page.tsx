"use client";

import { useState } from "react";
import useSWR from "swr";
import { Download } from "lucide-react";
import { PageHeader } from "@/components/shell";
import { Button, Card, Empty, Spinner, Table, Td, useAction } from "@/components/ui";
import { RangeFilters, defaultRange, rangeQuery } from "@/components/filters";
import { etb, num } from "@/lib/format";
import { download } from "@/lib/api";

interface Sku {
  sku: string;
  name: string;
  quantity: number;
  revenue: number;
  orders: number;
}

export default function ReportsPage() {
  const [f, setF] = useState(defaultRange(30));
  const q = rangeQuery(f);
  const { data } = useSWR<Sku[]>(`/admin/reports/top-skus?${q}&limit=50`);
  const { busy, run } = useAction();

  return (
    <>
      <PageHeader title="Reports" description="Generate downloadable reports for any date range and sub city." actions={<RangeFilters value={f} onChange={setF} />} />
      <div className="grid gap-6">
        <Card
          title="Top selling SKUs"
          actions={
            <Button size="sm" variant="secondary" loading={busy === "sku"} onClick={() => run("sku", () => download(`/admin/reports/top-skus?${q}&format=csv&limit=500`, "top-selling-skus.csv"))}>
              <Download className="size-4" /> Download CSV
            </Button>
          }
        >
          {!data ? (
            <Spinner />
          ) : data.length === 0 ? (
            <Empty>No sales in this period.</Empty>
          ) : (
            <Table head={["#", "SKU", "Product", "Units sold", "Orders", "Revenue"]}>
              {data.map((s, i) => (
                <tr key={s.sku + i}>
                  <Td className="text-ink-faint">{i + 1}</Td>
                  <Td className="font-mono text-xs">{s.sku || "—"}</Td>
                  <Td className="font-medium">{s.name}</Td>
                  <Td className="tabular-nums">{num(s.quantity)}</Td>
                  <Td className="tabular-nums">{num(s.orders)}</Td>
                  <Td className="tabular-nums">{etb(s.revenue)}</Td>
                </tr>
              ))}
            </Table>
          )}
        </Card>
        <Card title="Custom exports">
          <div className="flex flex-wrap items-center justify-between gap-4">
            <div>
              <div className="font-medium">Order-level report</div>
              <p className="text-sm text-ink-soft">Every order with store, sub city, amounts, delivery time and on-time flag.</p>
            </div>
            <Button variant="secondary" loading={busy === "orders"} onClick={() => run("orders", () => download(`/admin/reports/orders?${q}`, "orders-report.csv"))}>
              <Download className="size-4" /> Orders CSV
            </Button>
          </div>
        </Card>
      </div>
    </>
  );
}
