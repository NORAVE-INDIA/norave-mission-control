"use client";

import { MarkAllSeen, NewsElsewhere } from "@/features/news/components/news-bits";
import { ClipboardCheck, Package, PackagePlus, Plus, SearchX } from "lucide-react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useCallback, useMemo, useState } from "react";

import { EmptyState } from "@/components/shared/empty-state";
import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { PageHeader } from "@/components/shared/page-header";
import { Reveal } from "@/components/shared/reveal";
import { Pagination } from "@/components/shared/pagination";
import { Button } from "@/components/ui/button";
import { useSession } from "@/features/auth/components/session-provider";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { useProducts, useRestoreProduct } from "../api/hooks";
import type { ProductSummary } from "../api/schemas";
import { DEFAULT_FILTERS, hasFilters, parseFilters, toSearch, type ProductFilters } from "../lib/product-filters";
import { NewProductDialog } from "./new-product-dialog";
import { AddToCategory } from "./add-to-category";
import { CategoryCell, NameCell, PriceText, ProductCard, SellCell, StatusBadge, StockCell, UpdatedText } from "./product-row-parts";
import { StarButton } from "./star-button";
import { StockInDialog } from "./stock-in-dialog";
import { ProductsToolbar } from "./products-toolbar";
import { RestoreDialog } from "./restore-dialog";

const BUTTON = "h-11 px-4 sm:h-9";
/** Columns that only fit from 1536 px; below that the row keeps name, price, stock and status. */
const WIDE_ONLY = "hidden 2xl:table-cell";

/** The products list. The address holds the page, size, search, filters, sort and the live or trash tab. */
export function ProductsView() {
  const { can } = useSession();
  const canManage = can("catalog.manage");
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const filters = parseFilters(params);
  const list = useProducts(filters, can("catalog.view"));
  const [creating, setCreating] = useState(false);
  const [stockIn, setStockIn] = useState(false);
  const [counting, setCounting] = useState(false);
  const [restoring, setRestoring] = useState<{ id: string; name: string } | null>(null);
  const [notice, showNotice] = useTransientMessage(5000);
  const restore = useRestoreProduct();

  const go = useCallback(
    (next: ProductFilters) => {
      const q = toSearch(next);
      router.replace(q ? `${pathname}?${q}` : pathname, { scroll: false });
    },
    [router, pathname],
  );
  const now = () => parseFilters(new URLSearchParams(window.location.search));
  // Changing the search, a filter, the sort or the tab goes back to page one.
  const change = useCallback((patch: Partial<ProductFilters>) => go({ ...now(), page: 1, ...patch }), [go]);
  const open = useCallback((p: ProductSummary) => router.push(`/products/${p.id}`), [router]);
  const askRestore = useCallback((p: ProductSummary) => setRestoring({ id: p.id, name: p.name }), []);

  const trash = filters.view === "trash";
  const columns = useMemo<Column<ProductSummary>[]>(
    () => [
      ...(trash ? [] : [{ id: "star", header: "Trending", className: "w-16", cell: (p: ProductSummary) => <StarButton id={p.id} name={p.name} madeFor={p.made_for} onNotice={showNotice} /> }]),
      { id: "name", header: "Product", cell: (p) => <NameCell product={p} /> },
      ...(trash ? [] : [{ id: "category", header: "Category", cell: (p: ProductSummary) => <CategoryCell product={p} /> }]),
      { id: "sub", header: "Sub brand", className: WIDE_ONLY, cell: (p) => <span className="text-sm text-muted-foreground">{p.sub_brand_name ?? "None"}</span> },
      { id: "price", header: "Price", cell: (p) => <PriceText product={p} /> },
      {
        id: "stock",
        header: "Stock",
        cell: (p) => (
          <span className="flex flex-col gap-1">
            <StockCell product={p} />
            <SellCell product={p} />
          </span>
        ),
      },
      { id: "variants", header: "Variants", className: cn("tabular-nums", WIDE_ONLY), cell: (p) => <span className="text-sm text-muted-foreground">{p.variant_count}</span> },
      { id: "updated", header: trash ? "Deleted" : "Updated", className: trash ? undefined : WIDE_ONLY, cell: (p) => <UpdatedText product={p} /> },
      {
        id: "status",
        header: "Status",
        className: "text-right",
        cell: (p) =>
          trash && canManage ? (
            <Button type="button" variant="outline" className="h-9 px-3" onClick={() => askRestore(p)}>
              Restore
            </Button>
          ) : (
            <StatusBadge product={p} />
          ),
      },
    ],
    [trash, canManage, askRestore, showNotice],
  );

  const data = list.data;
  const pastEnd = data !== undefined && data.total > 0 && data.items.length === 0 && filters.page > 1;
  const newButton = canManage ? (
    <Button className={cn(BUTTON, "col-span-2 w-full sm:w-auto")} onClick={() => setCreating(true)}>
      <Plus aria-hidden strokeWidth={1.5} />
      New product
    </Button>
  ) : undefined;

  // Put many products in one category at once (E3a), for the roles that change categories.
  const categoryButton = canManage && !trash ? <AddToCategory homeless={filters.collection === "none"} onDone={showNotice} className="col-span-2 w-full sm:w-auto" /> : undefined;

  // Stock in by scanning (S17), for the roles that change stock. On a phone the two stock buttons share a row.
  const stockInButton = can("stock.adjust") ? (
    <Button variant="outline" className={cn(BUTTON, "w-full sm:w-auto")} onClick={() => setStockIn(true)}>
      <PackagePlus aria-hidden strokeWidth={1.5} />
      Stock in
    </Button>
  ) : undefined;
  // Stock count by scanning the shelf (Phase 3), for the same roles.
  const countButton = can("stock.adjust") ? (
    <Button variant="outline" className={cn(BUTTON, "w-full sm:w-auto")} onClick={() => setCounting(true)}>
      <ClipboardCheck aria-hidden strokeWidth={1.5} />
      Stock count
    </Button>
  ) : undefined;

  return (
    <>
      <PageHeader title="Products" description="Everything the store sells. A product shows on the store once it is published." action={<span className="grid w-full grid-cols-2 gap-2 sm:flex sm:w-auto sm:flex-wrap sm:items-center"><span className="col-span-2 empty:hidden sm:contents"><MarkAllSeen tab="/products" /></span>{stockInButton}{countButton}{categoryButton}{newButton}</span>} />
      {!newButton || !stockInButton ? (
        <p className="-mt-3 mb-4 text-sm text-muted-foreground">
          {[!newButton && "New products and their categories are changed by owners, admins and editors.", !stockInButton && "Stock in and stock counts are done by owners, admins and operations."].filter(Boolean).join(" ")}
        </p>
      ) : null}
      {stockInButton ? <StockInDialog open={stockIn} onClose={() => setStockIn(false)} onDone={showNotice} /> : null}
      {countButton ? <StockInDialog mode="count" open={counting} onClose={() => setCounting(false)} onDone={showNotice} /> : null}
      <ProductsToolbar filters={filters} onChange={change} />
      <p role="status" aria-live="polite" className="sr-only">
        {notice}
      </p>
      <Reveal show={!!notice}>
        <p aria-hidden className="mb-4 border border-border bg-surface px-4 py-3 text-sm text-foreground">
          {notice}
        </p>
      </Reveal>

      {data ? <NewsElsewhere tab="/products" shown={data.items.map((p) => p.id)} onOpen={(id) => router.push(`/products/${id}`)} /> : null}
      <div className={cn("border border-border", list.isFetching && !list.isPending && "opacity-70 transition-opacity")} aria-busy={list.isFetching}>
        {list.isPending ? (
          <EntityTableSkeleton columns={5} wide />
        ) : list.isError && !data ? (
          <EmptyState icon={Package} title="The products did not load" text={errorMessage(list.error)} action={<Button variant="outline" className={BUTTON} onClick={() => void list.refetch()}>Try again</Button>} />
        ) : data && data.items.length === 0 ? (
          pastEnd ? (
            <EmptyState icon={Package} title="That page is past the end" action={<Button variant="outline" className={BUTTON} onClick={() => go({ ...filters, page: 1 })}>Go to the first page</Button>} />
          ) : hasFilters(filters) ? (
            <EmptyState icon={SearchX} title="No products match" text="Nothing fits those filters. Try a different word or clear them." action={<Button variant="outline" className={BUTTON} onClick={() => go({ ...DEFAULT_FILTERS, view: filters.view, size: filters.size })}>Clear filters</Button>} />
          ) : trash ? (
            <EmptyState icon={Package} title="Trash is empty" text="Deleted products wait here so you can bring them back." />
          ) : filters.status !== "all" ? (
            <EmptyState icon={Package} title="Nothing here" text="No products have this status yet." />
          ) : (
            <EmptyState icon={Package} title="No products yet" text={canManage ? "Add the first product. It starts as a draft." : "Ask an owner or admin to add the first product."} action={newButton} />
          )
        ) : data ? (
          <>
            <EntityTable wide label={trash ? "Deleted products" : "Products"} columns={columns} rows={data.items} rowKey={(p) => p.id} onRowClick={open} renderCard={(p) => <ProductCard product={p} restore={trash && canManage ? askRestore : undefined} star={trash ? undefined : <StarButton id={p.id} name={p.name} madeFor={p.made_for} onNotice={showNotice} />} />} />
            <Pagination page={filters.page} size={filters.size} total={data.total} onPageChange={(page) => go({ ...filters, page })} onSizeChange={(size) => go({ ...filters, size, page: 1 })} />
          </>
        ) : null}
      </div>

      <NewProductDialog open={creating} onOpenChange={setCreating} />
      <RestoreDialog target={restoring} noun="product" run={(id, slug) => restore.mutateAsync({ id, slug })} onClose={() => setRestoring(null)} onRestored={(p) => showNotice(`${p.name} is back as a draft.`)} />
    </>
  );
}
