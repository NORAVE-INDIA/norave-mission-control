"use client";

import Link from "next/link";

import { useSession } from "@/features/auth/components/session-provider";

import { useAmazonProduct } from "../api/hooks";
import { sizesText } from "../lib/text";

/** In the product editor: how the last Amazon check found this product, linking to the side by side view. */
export function AmazonCheckLink({ productId }: { productId: string }) {
  const { can } = useSession();
  const allowed = can("amazon.view");
  const view = useAmazonProduct(allowed ? productId : "", "");
  if (!allowed || !view.data) return null;
  const differing = view.data.sizes.filter((s) => s.state === "differs").length;
  const missing = view.data.sizes.filter((s) => s.state === "not_on_amazon").length;
  const ok = differing + missing === 0;
  return (
    <p className="text-sm">
      <span className={ok ? "text-success" : "text-danger"}>{ok ? "Matches Amazon" : sizesText(differing, missing)}</span>{" "}
      <Link href={`/amazon/products/${productId}`} className="text-foreground underline underline-offset-4">
        Compare with Amazon
      </Link>
    </p>
  );
}
