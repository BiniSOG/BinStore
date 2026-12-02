"use client";

import { Suspense, useRef, useState } from "react";
import { useSearchParams } from "next/navigation";
import useSWR from "swr";
import { Download, ImageIcon, Plus, Upload } from "lucide-react";
import { PageHeader } from "@/components/shell";
import { Badge, Button, Card, Empty, Field, Input, Modal, Pager, Select, Spinner, Table, Tabs, Td, Textarea, useAction } from "@/components/ui";
import { etb } from "@/lib/format";
import { del, download, patch, postForm, put, post, uploadFile, type Paged } from "@/lib/api";
import type { Category, Product } from "@/lib/types";

type StockTab = "" | "low" | "out";
interface BulkResult {
  created: number;
  updated: number;
  failed: number;
  errors: { row: number; sku: string; message: string }[];
}

function ProductsInner() {
  const params = useSearchParams();
  const [stock, setStock] = useState<StockTab>((params.get("stock") as StockTab) ?? "");
  const [q, setQ] = useState("");
  const [page, setPage] = useState(1);
  const [edit, setEdit] = useState<Partial<Product> | null>(null);
  const [bulk, setBulk] = useState<BulkResult | null>(null);
  const fileRef = useRef<HTMLInputElement>(null);
  const { data, mutate } = useSWR<Paged<Product>>(`/merchant/products?stock=${stock}&q=${encodeURIComponent(q)}&page=${page}&limit=25`);
  const { data: cats } = useSWR<Category[]>("/categories");
  const { busy, run } = useAction();

  const setStockValue = (p: Product, value: number) => run(`s${p.id}`, () => patch(`/merchant/products/${p.id}/stock`, { stock: value })).then(() => mutate());

  return (
    <>
      <PageHeader
        title="Products & stock"
        description="Products with stock 0 are shown as “Out of Stock” to customers automatically. Low stock (< 5) is highlighted."
        actions={
          <>
            <Button variant="secondary" loading={busy === "tpl"} onClick={() => run("tpl", () => download("/merchant/products/template.csv", "products-template.csv"))}>
              <Download className="size-4" /> CSV template
            </Button>
            <Button variant="secondary" loading={busy === "bulk"} onClick={() => fileRef.current?.click()}>
              <Upload className="size-4" /> Bulk upload
            </Button>
            <input
              ref={fileRef}
              type="file"
              accept=".csv,text/csv"
              className="hidden"
              onChange={(e) => {
                const f = e.target.files?.[0];
                e.target.value = "";
                if (!f) return;
                const fd = new FormData();
                fd.append("file", f);
                run("bulk", async () => {
                  setBulk(await postForm<BulkResult>("/merchant/products/bulk", fd));
                  mutate();
                });
              }}
            />
            <Button onClick={() => setEdit({ is_active: true, low_stock_threshold: 5, stock: 0 })}>
              <Plus className="size-4" /> Add product
            </Button>
          </>
        }
      />
      <Card
        title={
          <Tabs<StockTab>
            value={stock}
            onChange={(t) => (setStock(t), setPage(1))}
            options={[
              { value: "", label: "All" },
              { value: "low", label: "Low stock" },
              { value: "out", label: "Out of stock" },
            ]}
          />
        }
        actions={<Input placeholder="Search name or SKU" value={q} onChange={(e) => (setQ(e.target.value), setPage(1))} className="w-52" />}
      >
        {!data ? (
          <Spinner />
        ) : data.items.length === 0 ? (
          <Empty>No products. Add one or bulk upload a CSV.</Empty>
        ) : (
          <Table head={["Product", "SKU", "Category", "Price", "Stock", "Status", ""]}>
            {data.items.map((p) => (
              <tr key={p.id} className={p.stock > 0 && p.low_stock ? "bg-yellow-50" : ""}>
                <Td>
                  <div className="flex items-center gap-3">
                    {p.image_url ? (
                      // eslint-disable-next-line @next/next/no-img-element
                      <img src={p.image_url} alt="" className="size-10 rounded-lg border border-line object-cover" />
                    ) : (
                      <span className="grid size-10 place-items-center rounded-lg bg-muted">
                        <ImageIcon className="size-4 text-ink-faint" />
                      </span>
                    )}
                    <div>
                      <div className="font-medium">{p.name}</div>
                      <div className="text-xs text-ink-faint">
                        {p.unit} {p.shelf_location && `· Shelf ${p.shelf_location}`}
                      </div>
                    </div>
                  </div>
                </Td>
                <Td className="font-mono text-xs">{p.sku}</Td>
                <Td className="text-ink-soft">{p.category_name || "—"}</Td>
                <Td className="tabular-nums">
                  {etb(p.price)}
                  {p.mrp > p.price && <div className="text-xs text-ink-faint line-through">{etb(p.mrp)}</div>}
                </Td>
                <Td>
                  <StockEditor product={p} busy={busy === `s${p.id}`} onSave={(v) => setStockValue(p, v)} />
                </Td>
                <Td>
                  <div className="flex flex-wrap gap-1">
                    {p.stock === 0 ? <Badge tone="red">Out of stock</Badge> : p.low_stock ? <Badge tone="yellow">Low stock</Badge> : <Badge tone="green">In stock</Badge>}
                    {!p.is_active && <Badge>Hidden</Badge>}
                  </div>
                </Td>
                <Td>
                  <div className="flex gap-1">
                    <Button size="sm" variant="secondary" onClick={() => setEdit(p)}>
                      Edit
                    </Button>
                    <Button size="sm" variant="ghost" onClick={() => confirm(`Delete ${p.name}?`) && run(p.id, () => del(`/merchant/products/${p.id}`), "Deleted").then(() => mutate())}>
                      Delete
                    </Button>
                  </div>
                </Td>
              </tr>
            ))}
          </Table>
        )}
        {data && <Pager page={page} total={data.total} limit={data.limit} onPage={setPage} />}
      </Card>
      {edit && <ProductModal key={edit.id ?? "new"} product={edit} categories={cats ?? []} onClose={() => setEdit(null)} onSaved={() => (setEdit(null), mutate())} />}
      <Modal open={!!bulk} onClose={() => setBulk(null)} title="Bulk upload result">
        {bulk && (
          <div className="space-y-3 text-sm">
            <div className="flex gap-2">
              <Badge tone="green">{bulk.created} created</Badge>
              <Badge tone="blue">{bulk.updated} updated</Badge>
              <Badge tone={bulk.failed ? "red" : "gray"}>{bulk.failed} failed</Badge>
            </div>
            {bulk.errors.length > 0 && (
              <ul className="max-h-60 space-y-1 overflow-y-auto rounded-lg bg-red-50 p-3 text-xs text-red-800">
                {bulk.errors.map((e, i) => (
                  <li key={i}>
                    Row {e.row} {e.sku && `(${e.sku})`}: {e.message}
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}
      </Modal>
    </>
  );
}

function StockEditor({ product, busy, onSave }: { product: Product; busy: boolean; onSave: (v: number) => void }) {
  const [v, setV] = useState(String(product.stock));
  const dirty = v !== String(product.stock);
  return (
    <div className="flex items-center gap-1">
      <Input type="number" min={0} value={v} onChange={(e) => setV(e.target.value)} className="h-8 w-20" aria-label="Stock" />
      {dirty && (
        <Button size="sm" loading={busy} onClick={() => onSave(Math.max(0, Number(v) || 0))}>
          Save
        </Button>
      )}
    </div>
  );
}

function ProductModal({ product, categories, onClose, onSaved }: { product: Partial<Product>; categories: Category[]; onClose: () => void; onSaved: () => void }) {
  const [p, setP] = useState<Partial<Product>>(product);
  const { busy, run } = useAction();
  const n = (k: keyof Product) => (e: { target: { value: string } }) => setP({ ...p, [k]: Number(e.target.value) });
  const s = (k: keyof Product) => (e: { target: { value: string } }) => setP({ ...p, [k]: e.target.value });
  const save = () =>
    run("save", () => (p.id ? put(`/merchant/products/${p.id}`, p) : post("/merchant/products", p)), p.id ? "Product updated" : "Product live in the app").then((ok) => ok && onSaved());

  return (
    <Modal
      open
      wide
      onClose={onClose}
      title={p.id ? `Edit ${p.name}` : "Add product"}
      footer={
        <Button loading={busy === "save"} onClick={save}>
          Save product
        </Button>
      }
    >
      <div className="grid gap-4 sm:grid-cols-3">
        <div className="sm:col-span-2">
          <Field label="Name">
            <Input value={p.name ?? ""} onChange={s("name")} />
          </Field>
        </div>
        <Field label="SKU">
          <Input value={p.sku ?? ""} onChange={s("sku")} className="font-mono" />
        </Field>
        <Field label="Category">
          <Select value={p.category_id ?? ""} onChange={(e) => setP({ ...p, category_id: e.target.value || null })}>
            <option value="">—</option>
            {categories.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </Select>
        </Field>
        <Field label="Price (ETB)">
          <Input type="number" min={0} step="0.01" value={p.price ?? ""} onChange={n("price")} />
        </Field>
        <Field label="MRP (ETB)" hint="Shown struck-through if higher">
          <Input type="number" min={0} step="0.01" value={p.mrp ?? ""} onChange={n("mrp")} />
        </Field>
        <Field label="Unit">
          <Input value={p.unit ?? ""} onChange={s("unit")} placeholder="500 g, 1 L, 12 pcs" />
        </Field>
        <Field label="Stock">
          <Input type="number" min={0} value={p.stock ?? 0} onChange={n("stock")} />
        </Field>
        <Field label="Low-stock alert at">
          <Input type="number" min={0} value={p.low_stock_threshold ?? 5} onChange={n("low_stock_threshold")} />
        </Field>
        <Field label="Shelf location">
          <Input value={p.shelf_location ?? ""} onChange={s("shelf_location")} placeholder="Aisle A, shelf 3" />
        </Field>
        <div className="sm:col-span-2">
          <Field label="Description">
            <Textarea rows={3} value={p.description ?? ""} onChange={s("description")} />
          </Field>
        </div>
        <Field label="Image">
          <div className="flex items-center gap-2">
            {p.image_url && (
              // eslint-disable-next-line @next/next/no-img-element
              <img src={p.image_url} alt="" className="size-12 rounded-lg border border-line object-cover" />
            )}
            <Input
              type="file"
              accept="image/*"
              className="pt-2"
              onChange={async (e) => {
                const f = e.target.files?.[0];
                if (f) await run("img", async () => setP({ ...p, image_url: await uploadFile(f, "product") }), "Image uploaded");
              }}
            />
          </div>
        </Field>
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" className="accent-brand" checked={p.is_active ?? true} onChange={(e) => setP({ ...p, is_active: e.target.checked })} /> Visible to customers
        </label>
      </div>
    </Modal>
  );
}

export default function ProductsPage() {
  return (
    <Suspense>
      <ProductsInner />
    </Suspense>
  );
}
