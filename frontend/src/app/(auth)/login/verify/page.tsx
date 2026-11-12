import type { Metadata } from "next";
import { Suspense } from "react";

import { AuthCardSkeleton } from "@/features/auth/components/auth-card-skeleton";
import { VerifyForm } from "@/features/auth/components/verify-form";

export const metadata: Metadata = { title: "Enter your code" };

export default function VerifyPage() {
  return (
    <Suspense fallback={<AuthCardSkeleton />}>
      <VerifyForm />
    </Suspense>
  );
}
