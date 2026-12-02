"use client";

import { useState } from "react";
import useSWR from "swr";
import { PageHeader } from "@/components/shell";
import { Badge, Button, Card, Field, Input, Spinner, useAction } from "@/components/ui";
import { patch } from "@/lib/api";
import type { Merchant } from "@/lib/types";

export default function StoreSettings() {
  const { data: m, mutate } = useSWR<Merchant>("/merchants/me");
  const [prep, setPrep] = useState<string | null>(null);
  const { busy, run } = useAction();
  if (!m) return <Spinner />;
  return (
    <>
      <PageHeader title="Store settings" />
      <div className="grid gap-6 lg:grid-cols-2">
        <Card title="Availability">
          <div className="flex items-center justify-between gap-4">
            <div>
              <div className="flex items-center gap-2 font-medium">
                Store is {m.is_open ? "open" : "closed"} {m.is_open ? <Badge tone="green">Accepting orders</Badge> : <Badge tone="red">Hidden from customers</Badge>}
              </div>
              <p className="mt-1 text-sm text-ink-soft">Close the store temporarily when you can&apos;t fulfil orders.</p>
            </div>
            <Button
              variant={m.is_open ? "secondary" : "primary"}
              loading={busy === "open"}
              onClick={() => run("open", () => patch("/merchants/me", { is_open: !m.is_open }), m.is_open ? "Store closed" : "Store open").then(() => mutate())}
            >
              {m.is_open ? "Close store" : "Open store"}
            </Button>
          </div>
        </Card>
        <Card title="Preparation time">
          <div className="flex items-end gap-2">
            <Field label="Minutes to pick & pack an order" hint="Used for customer ETAs and promise times">
              <Input type="number" min={1} max={60} value={prep ?? m.prep_minutes} onChange={(e) => setPrep(e.target.value)} />
            </Field>
            <Button loading={busy === "prep"} onClick={() => run("prep", () => patch("/merchants/me", { prep_minutes: Number(prep ?? m.prep_minutes) }), "Saved").then(() => mutate())}>
              Save
            </Button>
          </div>
        </Card>
        <Card title="Store profile" className="lg:col-span-2">
          <dl className="grid gap-x-6 gap-y-3 text-sm sm:grid-cols-2">
            {[
              ["Business name", m.business_name],
              ["Owner", m.owner_name],
              ["Phone", m.phone],
              ["Business license", m.business_license_no],
              ["Address", `${m.address}, ${m.subcity}`],
              ["Commission", `${(m.commission_rate * 100).toFixed(1)}%`],
            ].map(([k, v]) => (
              <div key={k}>
                <dt className="text-xs text-ink-faint">{k}</dt>
                <dd className="font-medium">{v}</dd>
              </div>
            ))}
          </dl>
        </Card>
      </div>
    </>
  );
}
