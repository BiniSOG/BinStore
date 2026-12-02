"use client";

import { useState } from "react";
import useSWR from "swr";
import { PageHeader } from "@/components/shell";
import { Badge, Button, Card, Empty, Field, Input, Modal, Pager, Select, Spinner, Table, Td, Textarea, useAction } from "@/components/ui";
import { STATUS_TONE, date, label, timeAgo } from "@/lib/format";
import { post, type Paged, type User } from "@/lib/api";

export default function CustomersPage() {
  const [role, setRole] = useState("customer");
  const [status, setStatus] = useState("");
  const [q, setQ] = useState("");
  const [page, setPage] = useState(1);
  const [blocking, setBlocking] = useState<User | null>(null);
  const [reason, setReason] = useState("");
  const { data, mutate } = useSWR<Paged<User>>(`/admin/users?role=${role}&status=${status}&q=${encodeURIComponent(q)}&page=${page}&limit=25`);
  const { busy, run } = useAction();

  return (
    <>
      <PageHeader title="Users" description="View and block accounts. Blocked users are signed out immediately and cannot log in." />
      <Card
        title={`${data?.total ?? "…"} accounts`}
        actions={
          <>
            <Input placeholder="Name, phone or email" value={q} onChange={(e) => (setQ(e.target.value), setPage(1))} className="w-52" />
            <Select value={role} onChange={(e) => (setRole(e.target.value), setPage(1))} className="w-36">
              <option value="customer">Customers</option>
              <option value="merchant">Merchants</option>
              <option value="driver">Drivers</option>
            </Select>
            <Select value={status} onChange={(e) => (setStatus(e.target.value), setPage(1))} className="w-32">
              <option value="">Any status</option>
              <option value="active">Active</option>
              <option value="blocked">Blocked</option>
            </Select>
          </>
        }
      >
        {!data ? (
          <Spinner />
        ) : data.items.length === 0 ? (
          <Empty>No accounts found.</Empty>
        ) : (
          <Table head={["Name", "Phone", "Email", "Joined", "Last login", "Status", ""]}>
            {data.items.map((u) => (
              <tr key={u.id}>
                <Td className="font-medium">{u.name || "—"}</Td>
                <Td>{u.phone || "—"}</Td>
                <Td>{u.email || "—"}</Td>
                <Td className="text-ink-soft">{date(u.created_at)}</Td>
                <Td className="text-ink-soft">{timeAgo(u.last_login_at)}</Td>
                <Td>
                  <Badge tone={STATUS_TONE[u.status]}>{label(u.status)}</Badge>
                </Td>
                <Td>
                  {u.status === "active" ? (
                    <Button size="sm" variant="secondary" onClick={() => (setBlocking(u), setReason(""))}>
                      Block
                    </Button>
                  ) : (
                    <Button size="sm" variant="secondary" loading={busy === u.id} onClick={() => run(u.id, () => post(`/admin/users/${u.id}/unblock`), "Unblocked").then(() => mutate())}>
                      Unblock
                    </Button>
                  )}
                </Td>
              </tr>
            ))}
          </Table>
        )}
        {data && <Pager page={page} total={data.total} limit={data.limit} onPage={setPage} />}
      </Card>
      <Modal
        open={!!blocking}
        onClose={() => setBlocking(null)}
        title={`Block ${blocking?.name || blocking?.phone}`}
        footer={
          <Button variant="danger" loading={busy === "block"} onClick={() => run("block", () => post(`/admin/users/${blocking!.id}/block`, { reason }), "Account blocked").then((ok) => ok && void (setBlocking(null), mutate()))}>
            Block account
          </Button>
        }
      >
        <Field label="Internal reason">
          <Textarea rows={3} value={reason} onChange={(e) => setReason(e.target.value)} />
        </Field>
      </Modal>
    </>
  );
}
