"use client";

import { DebouncedSearch } from "@/components/shared/debounced-search";
import { PxSelect } from "@/components/shared/px-select";
import { Tabs, TabsList, TabsTab } from "@/components/ui/tabs";

import { useCollections } from "../api/collection-hooks";
import { useSubBrands } from "../api/hooks";
import { SORTS, TABS, tabOf, type StatusFilter, SORT_LABEL, STOCKS, STOCK_LABEL, type ProductFilters, type ProductSort, type ProductView, type StockFilter } from "../lib/product-filters";

const STOCK_ITEMS = STOCKS.map((s) => ({ value: s, label: STOCK_LABEL[s] }));
const SORT_ITEMS = SORTS.map((s) => ({ value: s, label: SORT_LABEL[s] }));

type Props = { filters: ProductFilters; onChange: (patch: Partial<ProductFilters>) => void };

/** Live or Trash, search, the stock, sub brand and collection filters, and the sort order. */
export function ProductsToolbar({ filters, onChange }: Props) {
  const subBrands = useSubBrands();
  const collections = useCollections("live", "");
  const subBrandItems = [{ value: "", label: "All sub brands" }, ...(subBrands.data?.items ?? []).map((s) => ({ value: s.id, label: s.name }))];
  const collectionItems = [{ value: "", label: "All collections" }, ...(collections.data?.items ?? []).map((c) => ({ value: c.id, label: c.name }))];

  return (
    <div className="mb-5 flex flex-col gap-3 sm:mb-6">
      <div className="flex flex-col gap-3 lg:flex-row lg:items-end lg:justify-between">
        {/* Five tabs are wider than a small phone, so they slide sideways inside this strip instead of pushing the page. */}
        <div className="min-w-0 overflow-x-auto [scrollbar-width:none]">
        <Tabs value={tabOf(filters)} onValueChange={(v) => onChange(v === "trash" ? { view: "trash" as ProductView, status: "all" } : { view: "live" as ProductView, status: v as StatusFilter })}>
          <TabsList aria-label="Products by status">
            {TABS.map((t) => (
              <TabsTab key={t.value} value={t.value}>
                {t.label}
              </TabsTab>
            ))}
          </TabsList>
        </Tabs>
        </div>
        <DebouncedSearch value={filters.q} onCommit={(q) => onChange({ q })} label="Search products by name, web address or SKU" placeholder="Search name, web address or SKU" className="lg:w-96" />
      </div>
      <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
        <PxSelect label="Filter by stock" value={filters.stock} items={STOCK_ITEMS} onChange={(v) => onChange({ stock: v as StockFilter })} />
        <PxSelect label="Filter by sub brand" value={filters.sub_brand} items={subBrandItems} onChange={(v) => onChange({ sub_brand: v })} />
        <PxSelect label="Filter by collection" value={filters.collection} items={collectionItems} onChange={(v) => onChange({ collection: v })} />
        <PxSelect label="Sort products" value={filters.sort} items={SORT_ITEMS} onChange={(v) => onChange({ sort: v as ProductSort })} />
      </div>
    </div>
  );
}
