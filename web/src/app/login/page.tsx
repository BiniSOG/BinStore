"use client";

import { Suspense, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { ShieldCheck, Store } from "lucide-react";
import { Button, Field, Input, Tabs, errorText } from "@/components/ui";
import { Logo } from "@/components/logo";
import { post, type Session } from "@/lib/api";
import { useSession } from "@/lib/session";

type Mode = "merchant" | "admin";

function LoginInner() {
  const [mode, setMode] = useState<Mode>("merchant");
  return (
    <div className="grid min-h-screen lg:grid-cols-2">
      <aside className="hidden flex-col justify-between bg-brand p-10 text-white lg:flex">
        <Logo light />
        <div className="space-y-4">
          <h1 className="text-4xl font-bold leading-tight">Groceries in minutes.<br />Run it all from one console.</h1>
          <p className="max-w-md text-white/80">Manage your dark store inventory and orders, or oversee the whole BinStore network — merchants, riders, payments and performance.</p>
        </div>
        <p className="text-xs text-white/60">© {new Date().getFullYear()} BinStore</p>
      </aside>
      <main className="flex items-center justify-center p-6">
        <div className="w-full max-w-sm space-y-6">
          <div className="lg:hidden">
            <Logo />
          </div>
          <div>
            <h2 className="text-2xl font-bold">Sign in</h2>
            <p className="text-sm text-ink-soft">Choose how you work with BinStore.</p>
          </div>
          <Tabs<Mode>
            value={mode}
            onChange={setMode}
            options={[
              { value: "merchant", label: (<span className="flex items-center gap-1.5"><Store className="size-3.5" /> Store manager</span>) },
              { value: "admin", label: (<span className="flex items-center gap-1.5"><ShieldCheck className="size-3.5" /> Admin</span>) },
            ]}
          />
          {mode === "merchant" ? <MerchantLogin /> : <AdminLogin />}
        </div>
      </main>
    </div>
  );
}

function useFinish() {
  const { signIn } = useSession();
  const router = useRouter();
  const params = useSearchParams();
  return (s: Session) => {
    signIn(s);
    const next = params.get("next");
    router.replace(next && next.startsWith(`/${s.user.role}`) ? next : s.user.role === "admin" ? "/admin" : "/merchant");
  };
}

function AdminLogin() {
  const finish = useFinish();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  return (
    <form
      className="space-y-4"
      onSubmit={async (e) => {
        e.preventDefault();
        setBusy(true);
        setError("");
        try {
          finish(await post<Session>("/auth/admin/login", { email, password }));
        } catch (err) {
          setError(errorText(err));
        } finally {
          setBusy(false);
        }
      }}
    >
      <Field label="Email">
        <Input type="email" required value={email} onChange={(e) => setEmail(e.target.value)} placeholder="admin@binstore.et" autoComplete="username" />
      </Field>
      <Field label="Password" error={error}>
        <Input type="password" required value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="current-password" />
      </Field>
      <Button className="w-full" loading={busy}>
        Sign in
      </Button>
    </form>
  );
}

function MerchantLogin() {
  const finish = useFinish();
  const [channel, setChannel] = useState<"sms" | "email">("sms");
  const [dest, setDest] = useState("");
  const [code, setCode] = useState("");
  const [sent, setSent] = useState(false);
  const [devCode, setDevCode] = useState<string | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const request = async () => {
    setBusy(true);
    setError("");
    try {
      const r = await post<{ dev_code?: string }>("/auth/otp/request", { channel, destination: dest, role: "merchant" });
      setSent(true);
      setDevCode(r.dev_code ?? null);
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <form
      className="space-y-4"
      onSubmit={async (e) => {
        e.preventDefault();
        if (!sent) return request();
        setBusy(true);
        setError("");
        try {
          finish(await post<Session>("/auth/otp/verify", { channel, destination: dest, role: "merchant", code }));
        } catch (err) {
          setError(errorText(err));
        } finally {
          setBusy(false);
        }
      }}
    >
      <Tabs
        value={channel}
        onChange={(v) => {
          setChannel(v);
          setSent(false);
          setDest("");
        }}
        options={[
          { value: "sms", label: "Phone" },
          { value: "email", label: "Email" },
        ]}
      />
      <Field label={channel === "sms" ? "Phone number" : "Email"} error={!sent ? error : undefined}>
        <Input
          required
          disabled={sent}
          value={dest}
          onChange={(e) => setDest(e.target.value)}
          type={channel === "sms" ? "tel" : "email"}
          placeholder={channel === "sms" ? "09XX XXX XXX" : "you@store.et"}
        />
      </Field>
      {sent && (
        <Field label="Verification code" error={error} hint={devCode ? `Development code: ${devCode}` : "Enter the 6-digit code we sent you"}>
          <Input required inputMode="numeric" maxLength={6} value={code} onChange={(e) => setCode(e.target.value)} placeholder="••••••" autoFocus />
        </Field>
      )}
      <Button className="w-full" loading={busy}>
        {sent ? "Verify & continue" : "Send code"}
      </Button>
      {sent && (
        <button type="button" className="w-full text-center text-xs font-medium text-brand" onClick={request}>
          Resend code
        </button>
      )}
      <p className="text-center text-xs text-ink-faint">New store? Sign in with your phone, then complete your store registration.</p>
    </form>
  );
}

export default function LoginPage() {
  return (
    <Suspense>
      <LoginInner />
    </Suspense>
  );
}
