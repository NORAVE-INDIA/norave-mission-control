import { FolderLock } from "lucide-react";

import { Panel } from "@/components/shared/panel";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";

import type { VaultItem } from "../api/schemas";
import { groupByCategory } from "../lib/group";
import { VaultRow } from "./vault-row";

type Props = {
  items: readonly VaultItem[];
  canReveal: boolean;
  canManage: boolean;
  onReveal: (item: VaultItem) => void;
  onEdit: (item: VaultItem) => void;
  onDelete: (item: VaultItem) => void;
};

/** Items grouped by category, each group in its own panel. */
export function VaultList({ items, ...actions }: Props) {
  return (
    <div className="flex flex-col gap-6">
      {groupByCategory(items).map((g) => (
        <Panel key={g.category} title={g.category} icon={FolderLock} description={g.items.length === 1 ? "1 item" : `${g.items.length} items`} className="[&>div]:p-0">
          <ul className="divide-y divide-border">
            {g.items.map((item) => (
              <VaultRow key={item.id} item={item} {...actions} />
            ))}
          </ul>
        </Panel>
      ))}
    </div>
  );
}

/** Rows shaped like the real ones while the list loads. */
export function VaultListSkeleton() {
  return (
    <div aria-hidden className="flex flex-col gap-6">
      {[3, 2].map((rows, g) => (
        <section key={g} className="border border-border bg-background">
          <div className="flex flex-col gap-1.5 border-b border-border px-4 py-3 sm:px-5">
            <Skeleton className="h-3.5 w-24" />
            <Skeleton className="h-3 w-14" />
          </div>
          <div className="divide-y divide-border">
            {Array.from({ length: rows }, (_, i) => (
              <div key={i} className="flex flex-col gap-3 px-4 py-4 sm:px-5 md:flex-row md:items-center md:gap-6">
                <div className="flex flex-1 flex-col gap-2">
                  <Skeleton className={`h-3.5 ${skeletonWidth(g * 3 + i)} max-w-56`} />
                  <Skeleton className={`h-3 ${skeletonWidth(g * 3 + i + 2)} max-w-72`} />
                  <Skeleton className={`h-3 ${skeletonWidth(g * 3 + i + 4)} max-w-60`} />
                </div>
                <div className="flex items-center justify-between gap-3">
                  <Skeleton className="h-4 w-20" />
                  <Skeleton className="h-11 w-24 sm:h-9" />
                </div>
              </div>
            ))}
          </div>
        </section>
      ))}
    </div>
  );
}
