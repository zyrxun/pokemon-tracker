"use client";

import { useTransition } from "react";
import { RefreshCw } from "lucide-react";
import { useRouter } from "next/navigation";

function relativeTime(iso: string): string {
  const diff = Date.now() - new Date(iso).getTime();
  const mins = Math.floor(diff / 60_000);
  if (mins < 1) return "just now";
  if (mins < 60) return `${mins}m ago`;
  const hrs = Math.floor(mins / 60);
  if (hrs < 24) return `${hrs}h ago`;
  return `${Math.floor(hrs / 24)}d ago`;
}

export function LastSynced({ snappedAt }: { snappedAt: string }) {
  const router = useRouter();
  const [pending, startTransition] = useTransition();

  function refresh() {
    startTransition(() => {
      router.refresh();
    });
  }

  return (
    <div className="flex items-center gap-1.5" style={{ color: "var(--muted-foreground)" }}>
      <span className="text-[10px]">
        {snappedAt ? `Updated ${relativeTime(snappedAt)}` : "No data yet"}
      </span>
      <button
        onClick={refresh}
        disabled={pending}
        aria-label="Refresh"
        className="transition-opacity disabled:opacity-40"
        style={{ color: "var(--muted-foreground)" }}
      >
        <RefreshCw
          size={11}
          className={pending ? "animate-spin" : ""}
        />
      </button>
    </div>
  );
}
