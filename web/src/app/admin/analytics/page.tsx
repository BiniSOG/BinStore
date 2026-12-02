"use client";

import { useState } from "react";
import useSWR from "swr";
import { Bar, BarChart, CartesianGrid, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { PageHeader } from "@/components/shell";
import { Card, Empty, Spinner, Stat, Table, Td } from "@/components/ui";
import { RangeFilters, defaultRange, rangeQuery } from "@/components/filters";
import { etb, num } from "@/lib/format";

interface Point {
  date: string;
  orders: number;
  gmv: number;
  cancelled: number;
  avg_delivery_minutes: number;
}
interface StoreRow {
  store_id: string;
  store_name: string;
  orders: number;
  gmv: number;
  avg_delivery_minutes: number;
  cancelled: number;
}

export default function AnalyticsPage() {
  const [f, setF] = useState(defaultRange(14));
  const q = rangeQuery(f);
  const { data: kpi } = useSWR<{ current: Record<string, number> }>(`/admin/analytics/kpis?${q}`);
  const { data: series } = useSWR<Point[]>(`/admin/analytics/timeseries?${q}`);
  const { data: stores } = useSWR<StoreRow[]>(`/admin/analytics/stores?${q}`);
  const c = kpi?.current;

  return (
    <>
      <PageHeader title="Analytics" description="Filter by sub city and date — all metrics update together." actions={<RangeFilters value={f} onChange={setF} />} />
      {c && (
        <div className="mb-6 grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-6">
          <Stat label="GMV" value={etb(c.gmv)} />
          <Stat label="Orders" value={num(c.orders)} />
          <Stat label="On-time %" value={`${c.on_time_pct}%`} />
          <Stat label="Avg. delivery" value={`${c.avg_delivery_minutes} min`} />
          <Stat label="Cancellation rate" value={`${c.cancellation_rate}%`} />
          <Stat label="Discounts given" value={etb(c.discounts_given)} />
        </div>
      )}
      <div className="grid gap-6 lg:grid-cols-2">
        <Card title="Orders & cancellations">
          {!series ? (
            <Spinner />
          ) : series.length === 0 ? (
            <Empty>No data.</Empty>
          ) : (
            <div className="h-64">
              <ResponsiveContainer>
                <BarChart data={series}>
                  <CartesianGrid stroke="#e3e8e5" vertical={false} />
                  <XAxis dataKey="date" tickFormatter={(d: string) => d.slice(5)} tick={{ fontSize: 11 }} axisLine={false} tickLine={false} />
                  <YAxis tick={{ fontSize: 11 }} axisLine={false} tickLine={false} width={30} />
                  <Tooltip />
                  <Bar dataKey="orders" fill="#0b7a3e" radius={[4, 4, 0, 0]} />
                  <Bar dataKey="cancelled" fill="#e5484d" radius={[4, 4, 0, 0]} />
                </BarChart>
              </ResponsiveContainer>
            </div>
          )}
        </Card>
        <Card title="Average delivery time (min)">
          {!series ? (
            <Spinner />
          ) : series.length === 0 ? (
            <Empty>No data.</Empty>
          ) : (
            <div className="h-64">
              <ResponsiveContainer>
                <LineChart data={series}>
                  <CartesianGrid stroke="#e3e8e5" vertical={false} />
                  <XAxis dataKey="date" tickFormatter={(d: string) => d.slice(5)} tick={{ fontSize: 11 }} axisLine={false} tickLine={false} />
                  <YAxis tick={{ fontSize: 11 }} axisLine={false} tickLine={false} width={30} />
                  <Tooltip />
                  <Line dataKey="avg_delivery_minutes" stroke="#d99a00" strokeWidth={2} dot={false} />
                </LineChart>
              </ResponsiveContainer>
            </div>
          )}
        </Card>
      </div>
      <Card title="Top stores" className="mt-6">
        {!stores ? (
          <Spinner />
        ) : stores.length === 0 ? (
          <Empty>No data.</Empty>
        ) : (
          <Table head={["Store", "Orders", "GMV", "Avg. delivery", "Cancelled"]}>
            {stores.map((s) => (
              <tr key={s.store_id}>
                <Td className="font-medium">{s.store_name}</Td>
                <Td>{num(s.orders)}</Td>
                <Td className="tabular-nums">{etb(s.gmv)}</Td>
                <Td>{s.avg_delivery_minutes} min</Td>
                <Td>{s.cancelled}</Td>
              </tr>
            ))}
          </Table>
        )}
      </Card>
    </>
  );
}
