"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";
import { Spinner } from "@/components/ui";
import { useSession } from "@/lib/session";

export default function Home() {
  const { session, ready } = useSession();
  const router = useRouter();
  useEffect(() => {
    if (!ready) return;
    router.replace(!session ? "/login" : session.user.role === "admin" ? "/admin" : "/merchant");
  }, [ready, session, router]);
  return <Spinner />;
}
