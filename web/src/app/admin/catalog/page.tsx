"use client";

import { useState } from "react";
import useSWR from "swr";
import { Plus } from "lucide-react";
import { PageHeader } from "@/components/shell";
import { Badge, Button, Card, Empty, Field, Input, Modal, Spinner, Table, Td, useAction } from "@/components/ui";
import { del, post, put, uploadFile } from "@/lib/api";
import type { Category } from "@/lib/types";

const blank: Partial<Category> = { name: "", slug: "", color: "#E8F5E9", sort_order: 0, is_active: true, icon_url: "" };

export default function CatalogPage() {
  const { data, mutate } = useSWR<Category[]>("/admin/categories");
  const [edit, setEdit] = useState<Partial<Category> | null>(null);
  const { busy, run } = useAction();

  const save = () =>
    run("save", () => (edit!.id ? put(`/admin/categories/${edit!.id}`, edit) : post("/admin/categories", edit)), "Category saved — visible to customers now").then(
      (ok) => ok && void (setEdit(null), mutate()),
    );

  return (
    <>
      <PageHeader
        title="Categories"
        description="Categories appear in the customer app immediately."
        actions={
          <Button onClick={() => setEdit({ ...blank })}>
            <Plus className="size-4" /> New category
          </Button>
        }
      >
      </PageHeader>
      <Card>
        {!data ? (
          <Spinner />
        ) : data.length === 0 ? (
          <Empty>No categories yet.</Empty>
        ) : (
          <Table head={["", "Name", "Slug", "Order", "Status", ""]}>
            {data.map((c) => (
              <tr key={c.id}>
                <Td>
                  <span className="grid size-9 place-items-center overflow-hidden rounded-lg" style={{ background: c.color }}>
                    {/* eslint-disable-next-line @next/next/no-img-element */}
                    {c.icon_url ? <img src={c.icon_url} alt="" className="size-7 object-contain" /> : <span className="text-xs font-bold">{c.name[0]}</span>}
                  </span>
                </Td>
                <Td className="font-medium">{c.name}</Td>
                <Td className="text-ink-soft">{c.slug}</Td>
                <Td>{c.sort_order}</Td>
                <Td>{c.is_active ? <Badge tone="green">Visible</Badge> : <Badge>Hidden</Badge>}</Td>
                <Td>
                  <div className="flex gap-2">
                    <Button size="sm" variant="secondary" onClick={() => setEdit(c)}>
                      Edit
                    </Button>
                    <Button
                      size="sm"
                      variant="ghost"
                      loading={busy === c.id}
                      onClick={() => confirm(`Delete ${c.name}?`) && run(c.id, () => del(`/admin/categories/${c.id}`), "Deleted").then(() => mutate())}
                    >
                      Delete
                    </Button>
                  </div>
                </Td>
              </tr>
            ))}
          </Table>
        )}
      </Card>
      <Modal
        open={!!edit}
        onClose={() => setEdit(null)}
        title={edit?.id ? "Edit category" : "New category"}
        footer={
          <Button loading={busy === "save"} onClick={save}>
            Save
          </Button>
        }
      >
        {edit && (
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label="Name">
              <Input value={edit.name} onChange={(e) => setEdit({ ...edit, name: e.target.value })} />
            </Field>
            <Field label="Slug" hint="Leave empty to generate">
              <Input value={edit.slug} onChange={(e) => setEdit({ ...edit, slug: e.target.value })} />
            </Field>
            <Field label="Tile color">
              <Input type="color" value={edit.color} onChange={(e) => setEdit({ ...edit, color: e.target.value })} className="p-1" />
            </Field>
            <Field label="Sort order">
              <Input type="number" value={edit.sort_order} onChange={(e) => setEdit({ ...edit, sort_order: Number(e.target.value) })} />
            </Field>
            <Field label="Icon image">
              <Input
                type="file"
                accept="image/*"
                className="pt-2"
                onChange={async (e) => {
                  const f = e.target.files?.[0];
                  if (f) await run("up", async () => setEdit({ ...edit, icon_url: await uploadFile(f, "category") }), "Icon uploaded");
                }}
              />
            </Field>
            <label className="flex items-center gap-2 self-end pb-2 text-sm">
              <input type="checkbox" checked={edit.is_active} onChange={(e) => setEdit({ ...edit, is_active: e.target.checked })} className="accent-brand" /> Visible to customers
            </label>
          </div>
        )}
      </Modal>
    </>
  );
}
