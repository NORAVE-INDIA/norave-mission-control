"use client";

import { ScanBarcode } from "lucide-react";
import { useRouter } from "next/navigation";
import { useRef, useState } from "react";

import { BarcodeScanner } from "@/components/shared/barcode-scanner";
import { SwipeRow } from "@/components/shared/swipe-row";
import { DebouncedSearch } from "@/components/shared/debounced-search";
import { PxSelect } from "@/components/shared/px-select";
import { Button } from "@/components/ui/button";
import { Tabs, TabsList, TabsTab } from "@/components/ui/tabs";
import { ApiError, errorMessage } from "@/lib/api/client";
import { readBarcode } from "@/lib/barcode";

import { useCollections } from "../api/collection-hooks";
import { useSubBrands } from "../api/hooks";
import { findResult, lookupBarcode } from "../lib/find-barcode";
import { FORS, FOR_LABEL, type ForFilter, SORTS, TABS, tabOf, type StatusFilter, SORT_LABEL, STOCKS, STOCK_LABEL, type ProductFilters, type ProductSort, type ProductView, type StockFilter } from "../lib/product-filters";

const STOCK_ITEMS = STOCKS.map((s) => ({ value: s, label: STOCK_LABEL[s] }));
const FOR_ITEMS = FORS.map((s) => ({ value: s, label: FOR_LABEL[s] }));
const SORT_ITEMS = SORTS.map((s) => ({ value: s, label: SORT_LABEL[s] }));

type Props = { filters: ProductFilters; onChange: (patch: Partial<ProductFilters>) => void };

/** Live or Trash, search (a barcode typed or scanned opens its product), the stock, side of the store, sub brand and category filters (or In no category), and the sort order. */
export function ProductsToolbar({ filters, onChange }: Props) {
  const subBrands = useSubBrands();
  const collections = useCollections("live", "");
  const subBrandItems = [{ value: "", label: "All sub brands" }, ...(subBrands.data?.items ?? []).map((s) => ({ value: s.id, label: s.name }))];
  const collectionItems = [{ value: "", label: "All categories" }, { value: "none", label: "In no category" }, ...(collections.data?.items ?? []).map((c) => ({ value: c.id, label: c.name }))];
  const router = useRouter();
  const [scanning, setScanning] = useState(false);
  const [found, setFound] = useState("");
  // A scanned or typed barcode opens its product; a handheld scanner types 13 digits into the search, so a full valid
  // code there is looked up instead of searched as a name.
  // Only the latest look up may act: a slow answer after the person moved on is dropped.
  const latest = useRef(0);
  const find = async (code: string, typed?: string) => {
    const mine = ++latest.current;
    setFound("Looking up the barcode");
    try {
      const r = findResult(await lookupBarcode(code));
      if (mine !== latest.current) return;
      if ("open" in r) {
        setFound("");
        router.push(r.open);
      } else setFound(r.say);
    } catch (e) {
      if (mine !== latest.current) return;
      const unknown = e instanceof ApiError && e.status === 404;
      // A typed number that is no one's barcode, or whose look up failed, may still be part of a name or SKU, so it is
      // searched as usual.
      if (typed !== undefined) {
        setFound("");
        onChange({ q: typed });
        return;
      }
      setFound(unknown ? "No size has this barcode yet." : errorMessage(e));
    }
  };

  return (
    <div className="mb-5 flex flex-col gap-3 sm:mb-6">
      <div className="flex flex-col gap-3 lg:flex-row lg:items-end lg:justify-between">
        <SwipeRow watch={tabOf(filters)}>
        <Tabs value={tabOf(filters)} onValueChange={(v) => onChange(v === "trash" ? { view: "trash" as ProductView, status: "all" } : { view: "live" as ProductView, status: v as StatusFilter })}>
          <TabsList aria-label="Products by status">
            {TABS.map((t) => (
              <TabsTab key={t.value} value={t.value}>
                {t.label}
              </TabsTab>
            ))}
          </TabsList>
        </Tabs>
        </SwipeRow>
        <div className="flex items-center gap-2 lg:w-[26rem]">
          <DebouncedSearch
            value={filters.q}
            onCommit={(q) => {
              const { code } = readBarcode(q);
              if (code && /^[\d\s-]+$/.test(q.trim())) {
                void find(code, q);
                return;
              }
              latest.current++;
              setFound("");
              onChange({ q });
            }}
            label="Search products by name, web address, SKU or barcode"
            placeholder="Search name, SKU or barcode"
            className="min-w-0 flex-1"
          />
          <Button type="button" variant="outline" size="icon" aria-label="Find by scanning a barcode" className="size-11 shrink-0 sm:size-9" onClick={() => {
              latest.current++;
              setFound("");
              setScanning(true);
            }}>
            <ScanBarcode aria-hidden strokeWidth={1.5} />
          </Button>
        </div>
      </div>
      {found ? (
        <p role="status" aria-live="polite" className="border border-border bg-surface px-4 py-3 text-sm text-foreground">
          {found}
        </p>
      ) : null}
      <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 xl:grid-cols-5">
        <PxSelect label="Filter by stock" value={filters.stock} items={STOCK_ITEMS} onChange={(v) => onChange({ stock: v as StockFilter })} />
        <PxSelect label="Filter by side of the store" value={filters.for} items={FOR_ITEMS} onChange={(v) => onChange({ for: v as ForFilter })} />
        <PxSelect label="Filter by sub brand" value={filters.sub_brand} items={subBrandItems} onChange={(v) => onChange({ sub_brand: v })} />
        <PxSelect label="Filter by category" value={filters.collection} items={collectionItems} onChange={(v) => onChange({ collection: v })} />
        <div className="col-span-2 xl:col-span-1">
          <PxSelect label="Sort products" value={filters.sort} items={SORT_ITEMS} onChange={(v) => onChange({ sort: v as ProductSort })} />
        </div>
      </div>
      <BarcodeScanner
        open={scanning}
        title="Find by barcode"
        onClose={() => setScanning(false)}
        onRead={(code) => {
          setScanning(false);
          void find(code);
        }}
      />
    </div>
  );
}
