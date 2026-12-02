"use client";

import { useState } from "react";
import useSWR from "swr";
import { Plus } from "lucide-react";
import { PageHeader } from "@/components/shell";
import { Badge, Button, Card, Empty, Field, Input, Modal, Select, Spinner, Table, Td, Textarea, useAction } from "@/components/ui";
import { date, etb } from "@/lib/format";
import { del, post, put } from "@/lib/api";
import type { Coupon } from "@/lib/types";

const blank: Partial<Coupon> = {
  code: "",
  title: "",
  description: "",
  discount_type: "percent",
  discount_value: 10,
  max_discount: 0,
  min_order: 0,
  usage_limit: 0,
  per_user_limit: 1,
  first_order_only: false,
  is_public: true,
  is_active: true,
};

const toLocal = (s?: string | null) => (s ? new Date(s).toISOString().slice(0, 16) : "");

function describe(c: Coupon) {
  if (c.discount_type === "free_delivery") return "Free delivery";
  if (c.discount_type === "flat") return `${etb(c.discount_value)} off`;
  return `${c.discount_value}% off${c.max_discount ? ` (max ${etb(c.max_discount)})` : ""}`;
}

export default function CouponsPage() {
  const { data, mutate } = useSWR<Coupon[]>("/admin/coupons");
  const [edit, setEdit] = useState<Partial<Coupon> | null>(null);
  const { busy, run } = useAction();
  const now = Date.now();

  const save = () => {
    const body = { ...edit, starts_at: edit!.starts_at || new Date().toISOString(), ends_at: edit!.ends_at || null };
    return run("save", () => (edit!.id ? put(`/admin/coupons/${edit!.id}`, body) : post("/admin/coupons", body)), "Coupon saved — live in the app").then(
      (ok) => ok && void (setEdit(null), mutate()),
    );
  };

  return (
    <>
      <PageHeader
        title="Coupons & promotions"
        actions={
          <Button onClick={() => setEdit({ ...blank })}>
            <Plus className="size-4" /> New coupon
          </Button>
        }
      />
      <Card>
        {!data ? (
          <Spinner />
        ) : data.length === 0 ? (
          <Empty>No coupons yet.</Empty>
        ) : (
          <Table head={["Code", "Offer", "Min order", "Valid", "Used", "Status", ""]}>
            {data.map((c) => {
              const expired = c.ends_at && new Date(c.ends_at).getTime() < now;
              return (
                <tr key={c.id}>
                  <Td>
                    <span className="rounded-md border border-dashed border-brand bg-brand-soft px-2 py-0.5 font-mono text-xs font-bold text-brand">{c.code}</span>
                    <div className="mt-1 text-xs text-ink-faint">{c.title}</div>
                  </Td>
                  <Td>
                    {describe(c)}
                    {c.first_order_only && <div className="text-xs text-ink-faint">First order only</div>}
                  </Td>
                  <Td>{c.min_order ? etb(c.min_order) : "—"}</Td>
                  <Td className="text-xs text-ink-soft">
                    {date(c.starts_at)} → {c.ends_at ? date(c.ends_at) : "no end"}
                  </Td>
                  <Td>
                    {c.used_count}
                    {c.usage_limit ? ` / ${c.usage_limit}` : ""}
                  </Td>
                  <Td>{!c.is_active ? <Badge>Inactive</Badge> : expired ? <Badge tone="amber">Expired</Badge> : <Badge tone="green">Live</Badge>}</Td>
                  <Td>
                    <div className="flex gap-2">
                      <Button size="sm" variant="secondary" onClick={() => setEdit(c)}>
                        Edit
                      </Button>
                      {c.is_active && (
                        <Button size="sm" variant="ghost" loading={busy === c.id} onClick={() => run(c.id, () => del(`/admin/coupons/${c.id}`), "Deactivated").then(() => mutate())}>
                          Deactivate
                        </Button>
                      )}
                    </div>
                  </Td>
                </tr>
              );
            })}
          </Table>
        )}
      </Card>
      <Modal
        open={!!edit}
        onClose={() => setEdit(null)}
        wide
        title={edit?.id ? `Edit ${edit.code}` : "New coupon"}
        footer={
          <Button loading={busy === "save"} onClick={save}>
            Save coupon
          </Button>
        }
      >
        {edit && (
          <div className="grid gap-4 sm:grid-cols-3">
            <Field label="Code">
              <Input value={edit.code} onChange={(e) => setEdit({ ...edit, code: e.target.value.toUpperCase() })} className="font-mono" />
            </Field>
            <Field label="Title">
              <Input value={edit.title} onChange={(e) => setEdit({ ...edit, title: e.target.value })} />
            </Field>
            <Field label="Type">
              <Select value={edit.discount_type} onChange={(e) => setEdit({ ...edit, discount_type: e.target.value as Coupon["discount_type"] })}>
                <option value="percent">Percent off</option>
                <option value="flat">Flat amount off</option>
                <option value="free_delivery">Free delivery</option>
              </Select>
            </Field>
            {edit.discount_type !== "free_delivery" && (
              <Field label={edit.discount_type === "percent" ? "Percent" : "Amount (ETB)"}>
                <Input type="number" min={0} value={edit.discount_value} onChange={(e) => setEdit({ ...edit, discount_value: Number(e.target.value) })} />
              </Field>
            )}
            {edit.discount_type === "percent" && (
              <Field label="Max discount (ETB, 0 = none)">
                <Input type="number" min={0} value={edit.max_discount} onChange={(e) => setEdit({ ...edit, max_discount: Number(e.target.value) })} />
              </Field>
            )}
            <Field label="Minimum order (ETB)">
              <Input type="number" min={0} value={edit.min_order} onChange={(e) => setEdit({ ...edit, min_order: Number(e.target.value) })} />
            </Field>
            <Field label="Starts">
              <Input type="datetime-local" value={toLocal(edit.starts_at)} onChange={(e) => setEdit({ ...edit, starts_at: e.target.value ? new Date(e.target.value).toISOString() : undefined })} />
            </Field>
            <Field label="Ends (optional)">
              <Input type="datetime-local" value={toLocal(edit.ends_at)} onChange={(e) => setEdit({ ...edit, ends_at: e.target.value ? new Date(e.target.value).toISOString() : null })} />
            </Field>
            <Field label="Total uses (0 = unlimited)">
              <Input type="number" min={0} value={edit.usage_limit} onChange={(e) => setEdit({ ...edit, usage_limit: Number(e.target.value) })} />
            </Field>
            <Field label="Uses per customer">
              <Input type="number" min={0} value={edit.per_user_limit} onChange={(e) => setEdit({ ...edit, per_user_limit: Number(e.target.value) })} />
            </Field>
            <div className="space-y-2 self-end pb-1 text-sm sm:col-span-2">
              {(
                [
                  ["first_order_only", "First order only"],
                  ["is_public", "Show in app's offers list"],
                  ["is_active", "Active"],
                ] as const
              ).map(([k, l]) => (
                <label key={k} className="mr-4 inline-flex items-center gap-2">
                  <input type="checkbox" className="accent-brand" checked={!!edit[k]} onChange={(e) => setEdit({ ...edit, [k]: e.target.checked })} /> {l}
                </label>
              ))}
            </div>
            <div className="sm:col-span-3">
              <Field label="Description">
                <Textarea rows={2} value={edit.description} onChange={(e) => setEdit({ ...edit, description: e.target.value })} />
              </Field>
            </div>
          </div>
        )}
      </Modal>
    </>
  );
}
