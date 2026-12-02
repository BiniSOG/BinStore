"use client";

import { useState } from "react";
import { CheckCircle2, LocateFixed, Upload } from "lucide-react";
import { Button, Field, Input, Select, errorText, useToast } from "@/components/ui";
import { Logo } from "@/components/logo";
import { ApiError, post, uploadFile } from "@/lib/api";
import { useSession } from "@/lib/session";
import type { Merchant } from "@/lib/types";

const SUBCITIES = ["Addis Ketema", "Akaky Kaliti", "Arada", "Bole", "Gullele", "Kirkos", "Kolfe Keranio", "Lemi Kura", "Lideta", "Nifas Silk-Lafto", "Yeka"];

type DocType = "business_license" | "national_id" | "tin_certificate";
const DOCS: { type: DocType; label: string; required: boolean }[] = [
  { type: "business_license", label: "Business license", required: true },
  { type: "national_id", label: "Owner's ID (Kebele / national ID / passport)", required: true },
  { type: "tin_certificate", label: "TIN certificate", required: false },
];

export function RegisterStore({ existing, onDone }: { existing?: Merchant; onDone: () => void }) {
  const { session, signOut } = useSession();
  const toast = useToast();
  const [form, setForm] = useState({
    business_name: existing?.business_name ?? "",
    owner_name: existing?.owner_name ?? session?.user.name ?? "",
    phone: existing?.phone ?? session?.user.phone ?? "",
    email: existing?.email ?? session?.user.email ?? "",
    business_license_no: existing?.business_license_no ?? "",
    tin: existing?.tin ?? "",
    address: existing?.address ?? "",
    subcity: existing?.subcity ?? "Bole",
    lat: existing?.lat ? String(existing.lat) : "",
    lng: existing?.lng ? String(existing.lng) : "",
  });
  const [docs, setDocs] = useState<Partial<Record<DocType, string>>>({});
  const [uploading, setUploading] = useState<DocType | null>(null);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const set = (k: keyof typeof form) => (e: { target: { value: string } }) => setForm({ ...form, [k]: e.target.value });

  const locate = () =>
    navigator.geolocation?.getCurrentPosition(
      (p) => setForm((f) => ({ ...f, lat: p.coords.latitude.toFixed(6), lng: p.coords.longitude.toFixed(6) })),
      () => toast("Location unavailable — enter coordinates manually", "err"),
      { enableHighAccuracy: true },
    );

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setErrors({});
    try {
      await post("/merchants/register", {
        ...form,
        lat: Number(form.lat),
        lng: Number(form.lng),
        documents: Object.entries(docs).map(([doc_type, url]) => ({ doc_type, url })),
      });
      toast("Application submitted for review");
      onDone();
    } catch (err) {
      if (err instanceof ApiError && err.details) setErrors(err.details);
      toast(errorText(err), "err");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="min-h-screen px-4 py-10">
      <form onSubmit={submit} className="mx-auto max-w-2xl space-y-6">
        <div className="flex items-center justify-between">
          <Logo />
          <button type="button" onClick={signOut} className="text-sm text-ink-soft">
            Sign out
          </button>
        </div>
        <div>
          <h1 className="text-2xl font-bold">Register your dark store</h1>
          <p className="text-sm text-ink-soft">Business license, owner ID and phone number are mandatory. An admin reviews every application.</p>
        </div>

        <section className="grid gap-4 rounded-2xl border border-line bg-surface p-6 sm:grid-cols-2">
          <Field label="Store / business name" error={errors.business_name}>
            <Input value={form.business_name} onChange={set("business_name")} required />
          </Field>
          <Field label="Owner full name" error={errors.owner_name}>
            <Input value={form.owner_name} onChange={set("owner_name")} required />
          </Field>
          <Field label="Phone number" error={errors.phone}>
            <Input value={form.phone} onChange={set("phone")} required type="tel" />
          </Field>
          <Field label="Email (optional)">
            <Input value={form.email} onChange={set("email")} type="email" />
          </Field>
          <Field label="Business license number" error={errors.business_license_no}>
            <Input value={form.business_license_no} onChange={set("business_license_no")} required />
          </Field>
          <Field label="TIN (optional)">
            <Input value={form.tin} onChange={set("tin")} />
          </Field>
        </section>

        <section className="grid gap-4 rounded-2xl border border-line bg-surface p-6 sm:grid-cols-2">
          <div className="sm:col-span-2">
            <Field label="Store address" error={errors.address}>
              <Input value={form.address} onChange={set("address")} required placeholder="Street, building, landmark" />
            </Field>
          </div>
          <Field label="Sub city">
            <Select value={form.subcity} onChange={set("subcity")}>
              {SUBCITIES.map((s) => (
                <option key={s}>{s}</option>
              ))}
            </Select>
          </Field>
          <div className="flex items-end gap-2">
            <Field label="Latitude" error={errors.location}>
              <Input value={form.lat} onChange={set("lat")} required inputMode="decimal" placeholder="8.9950" />
            </Field>
            <Field label="Longitude">
              <Input value={form.lng} onChange={set("lng")} required inputMode="decimal" placeholder="38.7890" />
            </Field>
            <Button type="button" variant="secondary" onClick={locate} title="Use my location">
              <LocateFixed className="size-4" />
            </Button>
          </div>
        </section>

        <section className="space-y-3 rounded-2xl border border-line bg-surface p-6">
          <h2 className="text-sm font-semibold">KYC documents</h2>
          {DOCS.map((d) => (
            <div key={d.type} className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-dashed border-line p-3">
              <div>
                <div className="text-sm font-medium">
                  {d.label} {d.required && <span className="text-red-600">*</span>}
                </div>
                {errors[`documents.${d.type}`] && <div className="text-xs text-red-600">{errors[`documents.${d.type}`]}</div>}
              </div>
              {docs[d.type] ? (
                <span className="flex items-center gap-1 text-sm font-medium text-brand">
                  <CheckCircle2 className="size-4" /> Uploaded
                </span>
              ) : (
                <label className="inline-flex h-8 cursor-pointer items-center gap-2 rounded-lg border border-line px-3 text-xs font-semibold hover:bg-muted">
                  <Upload className="size-3.5" /> {uploading === d.type ? "Uploading…" : "Upload"}
                  <input
                    type="file"
                    accept="image/*,application/pdf"
                    className="hidden"
                    onChange={async (e) => {
                      const f = e.target.files?.[0];
                      if (!f) return;
                      setUploading(d.type);
                      try {
                        const url = await uploadFile(f, "kyc");
                        setDocs((x) => ({ ...x, [d.type]: url }));
                      } catch (err) {
                        toast(errorText(err), "err");
                      } finally {
                        setUploading(null);
                      }
                    }}
                  />
                </label>
              )}
            </div>
          ))}
        </section>

        <Button className="w-full" loading={busy}>
          Submit for approval
        </Button>
      </form>
    </div>
  );
}
