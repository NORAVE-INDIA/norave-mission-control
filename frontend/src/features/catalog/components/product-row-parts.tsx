import { ImageOff, Users, Venus } from "lucide-react";
import Link from "next/link";
import { memo } from "react";

import { StockBadge, leftText } from "@/components/shared/stock-badge";
import { Badge } from "@/components/ui/badge";
import { PublishStatus } from "@/components/shared/publish-status";
import { Button } from "@/components/ui/button";
import { formatStamp } from "@/lib/format";
import { formatPaiseRange } from "@/lib/money";
import { cn } from "@/lib/utils";
import { RowDot } from "@/features/news/components/news-bits";

import type { ProductSummary } from "../api/schemas";
import { sellStateLabel } from "../lib/sell-state";

/** The small picture of a product, or a quiet placeholder when it has none. */
export function ProductThumb({ url, size = "size-12" }: { url?: string | null; size?: string }) {
  return (
    <div className={`${size} shrink-0 overflow-hidden bg-surface-strong ring-1 ring-border`}>
      {url ? (
        // Served from the media bucket, already resized.
        // eslint-disable-next-line @next/next/no-img-element
        <img src={url} alt="" width={320} height={320} loading="lazy" decoding="async" className="size-full object-cover" />
      ) : (
        <div className="flex size-full items-center justify-center">
          <ImageOff aria-hidden strokeWidth={1.25} className="size-4 text-muted-foreground" />
        </div>
      )}
    </div>
  );
}

/** "₹499", "₹499 to ₹899" or "No price yet", with a Sale mark. */
export function PriceText({ product }: { product: ProductSummary }) {
  const { price_min_paise: min, price_max_paise: max } = product;
  if (min == null || max == null) return <span className="text-sm text-muted-foreground">No price yet</span>;
  return (
    <span className="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm text-foreground tabular-nums">
      {formatPaiseRange(min, max)}
      {product.on_sale ? <Badge variant="outline">Sale</Badge> : null}
    </span>
  );
}

/** The stock badge with how many are left for low and no stock. */
export function StockCell({ product }: { product: ProductSummary }) {
  const left = leftText(product.stock_state, product.available_total);
  return (
    <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
      <StockBadge state={product.stock_state} />
      {product.stock_state === "ok" ? <span className="text-xs text-muted-foreground tabular-nums">{product.available_total} available</span> : left ? <span className="text-xs text-muted-foreground tabular-nums">{left}</span> : null}
    </span>
  );
}

/** How the product is sold, in words. */
export function SellCell({ product }: { product: ProductSummary }) {
  return <span className="text-sm whitespace-nowrap text-foreground">{sellStateLabel(product.sell_state)}</span>;
}

export function StatusBadge({ product }: { product: ProductSummary }) {
  return <PublishStatus status={product.status} hasChanges={product.has_unpublished_changes} deleted={!!product.deleted_at} />;
}

/** A small diamond and the words "Has changes" for a live product with edits waiting. */
function ChangesDot() {
  return (
    <p className="mt-0.5 flex items-center gap-1.5 text-xs text-foreground">
      <span aria-hidden className="size-1.5 rotate-45 bg-foreground" />
      Has changes
    </p>
  );
}

/** The name as a link, with the web address small underneath. */
export function NameCell({ product }: { product: ProductSummary }) {
  return (
    <div className="flex min-w-0 items-center gap-3">
      <ProductThumb url={product.image_url} />
      {/* Capped, so a long name or web address ends in "..." instead of widening the table. */}
      <div className="min-w-0 max-w-60">
        <span className="flex min-w-0 items-center gap-2">
          <Link href={`/products/${product.id}`} title={product.name} className="block truncate text-sm font-medium text-foreground underline-offset-4 hover:underline focus-visible:underline">
            {product.name}
          </Link>
          <RowDot tab="/products" row={product.id} />
        </span>
        <div className="flex min-w-0 items-center gap-2">
          <p className="truncate text-xs text-muted-foreground">{product.slug}</p>
          <SideMark madeFor={product.made_for} />
        </div>
        {product.has_unpublished_changes ? <ChangesDot /> : null}
      </div>
    </div>
  );
}

/** The categories a product is in, or a plain warning when it is in none (a live piece there is hard to find). */
export function CategoryCell({ product }: { product: ProductSummary }) {
  const names = product.categories ?? [];
  if (names.length === 0) return <span className={cn("whitespace-nowrap text-sm", product.status === "active" && !product.deleted_at ? "text-danger" : "text-muted-foreground")}>No category</span>;
  const text = names.join(", ");
  return (
    <span title={text} className="block max-w-44 truncate text-sm text-muted-foreground">
      {text}
    </span>
  );
}

/** Marks a piece on the women's side or on both; one for men only needs no mark. */
function SideMark({ madeFor }: { madeFor: string }) {
  if (madeFor !== "women" && madeFor !== "everyone") return null;
  const Icon = madeFor === "women" ? Venus : Users;
  return (
    <span className="flex shrink-0 items-center gap-1 text-xs text-foreground">
      <Icon aria-hidden strokeWidth={1.5} className="size-3" />
      {madeFor === "women" ? "Women" : "Everyone"}
    </span>
  );
}

type CardProps = { product: ProductSummary; restore?: (product: ProductSummary) => void; star?: React.ReactNode };

/** The phone card: picture left, then name, price and stock. The whole card is the link, at least 44 px tall. */
export const ProductCard = memo(function ProductCard({ product, restore, star }: CardProps) {
  return (
    <div className="flex items-center gap-3">
      <Link href={`/products/${product.id}`} className="flex min-h-14 min-w-0 flex-1 items-center gap-3 outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background">
        <ProductThumb url={product.image_url} size="size-16" />
        <span className="flex min-w-0 flex-1 flex-col gap-1.5">
          <span className="flex min-w-0 items-center gap-2">
            <span className="truncate text-sm font-medium text-foreground">{product.name}</span>
            <RowDot tab="/products" row={product.id} />
          </span>
          <SideMark madeFor={product.made_for} />
          <PriceText product={product} />
          <SellCell product={product} />
          <StockCell product={product} />
          <CategoryCell product={product} />
          <span className="text-xs text-muted-foreground">{product.variant_count === 1 ? "1 variant" : `${product.variant_count} variants`}</span>
        </span>
      </Link>
      {star}
      {restore && product.deleted_at ? (
        <Button type="button" variant="outline" className="h-11 shrink-0 px-3" onClick={() => restore(product)}>
          Restore
        </Button>
      ) : null}
    </div>
  );
});

export function UpdatedText({ product }: { product: ProductSummary }) {
  return <span className="text-sm text-muted-foreground">{formatStamp(product.deleted_at ?? product.updated_at)}</span>;
}
