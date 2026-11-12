"use client";

import { ShieldOff } from "lucide-react";
import Link from "next/link";

import { buttonVariants } from "@/components/ui/button";
import { useSession } from "@/features/auth/components/session-provider";
import type { Permission } from "@/features/auth/api/schemas";
import { cn } from "@/lib/utils";

import { EmptyState } from "./empty-state";

/** Shows its children only when the role allows it, otherwise a kind explanation. */
export function PermissionGate({ permission, children }: { permission: Permission; children: React.ReactNode }) {
  const { can } = useSession();
  if (can(permission)) return <>{children}</>;
  return (
    <div className="border border-border">
      <EmptyState
        icon={ShieldOff}
        title="Your role does not allow this"
        text="Ask an owner if you need access to this page."
        action={
          <Link href="/" className={cn(buttonVariants({ variant: "outline" }), "h-11 px-4 sm:h-9")}>
            Back to the dashboard
          </Link>
        }
      />
    </div>
  );
}
