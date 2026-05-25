"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { TrendingUp, Store, Wallet, Bell } from "lucide-react";

const tabs = [
  { href: "/", label: "Market", Icon: TrendingUp },
  { href: "/retail", label: "Retail", Icon: Store },
  { href: "/portfolio", label: "Portfolio", Icon: Wallet },
  { href: "/alerts", label: "Alerts", Icon: Bell },
];

export function BottomNav() {
  const pathname = usePathname();
  return (
    <nav className="glass-nav fixed bottom-0 inset-x-0 z-50 safe-bottom">
      <div className="flex justify-around items-center h-16 max-w-lg mx-auto px-6">
        {tabs.map(({ href, label, Icon }) => {
          const active = pathname === href;
          return (
            <Link
              key={href}
              href={href}
              className="flex flex-col items-center gap-0.5 px-5 py-2 transition-colors"
              style={{ color: active ? "var(--accent)" : "var(--muted-foreground)" }}
            >
              <Icon size={22} strokeWidth={active ? 2.5 : 1.5} />
              <span className="text-[10px] font-medium tracking-wide">{label}</span>
            </Link>
          );
        })}
      </div>
    </nav>
  );
}
