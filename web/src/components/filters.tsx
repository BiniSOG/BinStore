"use client";

import useSWR from "swr";
import { Input, Select } from "./ui";
import { isoDay } from "@/lib/format";

export interface RangeFilter {
  from: string;
  to: string;
  subcity: string;
}

export function defaultRange(days = 30): RangeFilter {
  const to = new Date();
  const from = new Date(Date.now() - (days - 1) * 86400000);
  return { from: isoDay(from), to: isoDay(to), subcity: "" };
}

export const rangeQuery = (f: RangeFilter) => new URLSearchParams({ from: f.from, to: f.to, subcity: f.subcity }).toString();

/** Date range + sub city filter used by analytics and reports. */
export function RangeFilters({ value, onChange }: { value: RangeFilter; onChange: (v: RangeFilter) => void }) {
  const { data: subcities } = useSWR<string[]>("/admin/analytics/subcities");
  return (
    <div className="flex flex-wrap items-center gap-2">
      <Select value={value.subcity} onChange={(e) => onChange({ ...value, subcity: e.target.value })} className="w-44" aria-label="Sub city">
        <option value="">All sub cities</option>
        {(subcities ?? []).map((s) => (
          <option key={s}>{s}</option>
        ))}
      </Select>
      <Input type="date" value={value.from} max={value.to} onChange={(e) => onChange({ ...value, from: e.target.value })} className="w-40" aria-label="From" />
      <span className="text-ink-faint">→</span>
      <Input type="date" value={value.to} min={value.from} onChange={(e) => onChange({ ...value, to: e.target.value })} className="w-40" aria-label="To" />
    </div>
  );
}
