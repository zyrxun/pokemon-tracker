"use client";

import { useOptimistic, useTransition } from "react";
import { Star } from "lucide-react";
import { addToWatchlist, removeFromWatchlist } from "@/lib/actions";
import { toProductId } from "@/lib/utils";

interface Props {
  productName: string;
  isWatched: boolean;
}

export function StarButton({ productName, isWatched }: Props) {
  const [optimistic, setOptimistic] = useOptimistic(isWatched);
  const [, startTransition] = useTransition();

  function toggle(e: React.MouseEvent) {
    e.preventDefault();
    e.stopPropagation();
    startTransition(async () => {
      setOptimistic(!optimistic);
      if (optimistic) {
        await removeFromWatchlist(toProductId(productName));
      } else {
        await addToWatchlist(productName);
      }
    });
  }

  return (
    <button
      onClick={toggle}
      className="relative z-10 p-1.5 rounded-md transition-colors shrink-0"
      style={{ color: optimistic ? "#f59e0b" : "var(--muted-foreground)" }}
      aria-label={optimistic ? "Remove from watchlist" : "Add to watchlist"}
    >
      <Star size={14} fill={optimistic ? "#f59e0b" : "none"} />
    </button>
  );
}
