"use client";

import { useState } from "react";
import useSWR from "swr";
import { Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { PageHeader } from "@/components/shell";
import { Card, Empty, Spinner, Stat, Table, Tabs, Td } from "@/components/ui";
import { etb, num } from "@/lib/format";

interface Bucket {
  period: string;
  orders: number;
  sales: number;
  items: number;
  cancelled: number;
  avg_order: number;
}
interface Report {
  buckets: Bucket[];
  totals: Bucket;
  top_products: { product_id: string; name: string; sku: string; quantity: number; revenue: number }[];
}

export default function MerchantReports() {
  const [period, setPeriod] = useState<"daily" | "weekly">("daily");
  const { data } = useSWR<Report>(`/merchant/reports/sales?period=${period}`);
  const fmt = (p: string) => new Date(p).toLocaleDateString("en-GB", { day: "2-digit", month: "short" });

  return (
    <>
      <PageHeader
        title="Sales reports"
        description={period === "daily" ? "Last 14 days" : "Last 12 weeks"}
        actions={
          <Tabs
            value={period}
            onChange={setPeriod}
            options={[
              { value: "daily", label: "Daily" },
              { value: "weekly", label: "Weekly" },
            ]}
          />
        }
      />
      {!data ? (
        <Spinner />
      ) : (
        <>
          <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
            <Stat label="Sales" value={etb(data.totals.sales)} />
            <Stat label="Orders" value={num(data.totals.orders)} />
            <Stat label="Items sold" value={num(data.totals.items)} />
            <Stat label="Avg. order value" value={etb(data.totals.avg_order)} sub={`${data.totals.cancelled} cancelled`} />
          </div>
          <Card title="Sales" className="mt-6">
            {data.buckets.length === 0 ? (
              <Empty>No sales in this period.</Empty>
            ) : (
              <div className="h-72">
                <ResponsiveContainer>
                  <BarChart data={data.buckets.map((b) => ({ ...b, label: fmt(b.period) }))}>
                    <CartesianGrid stroke="#e3e8e5" vertical={false} />
                    <XAxis dataKey="label" tick={{ fontSize: 11 }} axisLine={false} tickLine={false} />
                    <YAxis tick={{ fontSize: 11 }} axisLine={false} tickLine={false} width={60} />
                    <Tooltip formatter={(v, n) => (n === "sales" ? etb(Number(v)) : v)} />
                    <Bar dataKey="sales" fill="#0b7a3e" radius={[4, 4, 0, 0]} />
                  </BarChart>
                </ResponsiveContainer>
              </div>
            )}
          </Card>
          <div className="mt-6 grid gap-6 lg:grid-cols-2">
            <Card title={`${period === "daily" ? "Daily" : "Weekly"} summary`}>
              {data.buckets.length === 0 ? (
                <Empty>No data.</Empty>
              ) : (
                <Table head={["Period", "Orders", "Items", "Sales", "Avg."]}>
                  {[...data.buckets].reverse().map((b) => (
                    <tr key={b.period}>
                      <Td>{period === "weekly" ? `Week of ${fmt(b.period)}` : fmt(b.period)}</Td>
                      <Td>{b.orders}</Td>
                      <Td>{b.items}</Td>
                      <Td className="tabular-nums">{etb(b.sales)}</Td>
                      <Td className="tabular-nums">{etb(b.avg_order)}</Td>
                    </tr>
                  ))}
                </Table>
              )}
            </Card>
            <Card title="Best sellers">
              {data.top_products.length === 0 ? (
                <Empty>No data.</Empty>
              ) : (
                <Table head={["Product", "Units", "Revenue"]}>
                  {data.top_products.map((p) => (
                    <tr key={p.product_id}>
                      <Td className="font-medium">{p.name}</Td>
                      <Td>{p.quantity}</Td>
                      <Td className="tabular-nums">{etb(p.revenue)}</Td>
                    </tr>
                  ))}
                </Table>
              )}
            </Card>
          </div>
        </>
      )}
    </>
  );
}
