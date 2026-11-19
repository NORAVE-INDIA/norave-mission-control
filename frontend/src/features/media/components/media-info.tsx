import { Info, Link2 } from "lucide-react";

import { TitleIcon } from "@/components/shared/title-icon";
import { formatDateIst, formatClock } from "@/lib/format";

import type { MediaAsset } from "../api/schemas";
import { formatBytes, typeLabel } from "../lib/files";

function stamp(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? "Unknown" : `${formatDateIst(d)}, ${formatClock(d)}`;
}

/** Size, type, who added it and when. */
export function MediaInfo({ asset }: { asset: MediaAsset }) {
  const rows: [string, string][] = [
    ["File name", asset.original_filename],
    ["Dimensions", asset.width && asset.height ? `${asset.width} by ${asset.height} px` : "Unknown"],
    ["Size", asset.bytes ? formatBytes(asset.bytes) : "Unknown"],
    ["Type", typeLabel(asset.content_type)],
    ["Added by", asset.uploaded_by_name || "Unknown"],
    ["Added on", stamp(asset.created_at)],
  ];
  if (asset.deleted_at) rows.push(["Deleted on", stamp(asset.deleted_at)]);
  return (
    <section aria-labelledby="media-info-title" className="border-t border-border px-4 py-5 sm:px-5">
      <h3 id="media-info-title" className="flex items-center gap-2 mb-3 text-sm font-medium text-foreground"><TitleIcon icon={Info} />
        Details
      </h3>
      <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2.5 text-sm">
        {rows.map(([k, v]) => (
          <div key={k} className="col-span-2 grid grid-cols-subgrid">
            <dt className="text-muted-foreground">{k}</dt>
            <dd className="min-w-0 text-foreground tabular-nums [overflow-wrap:anywhere]">{v}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

/** The places that use this image, in plain words. */
export function UsedIn({ asset }: { asset: MediaAsset }) {
  return (
    <section aria-labelledby="media-used-title" className="border-t border-border px-4 py-5 sm:px-5">
      <h3 id="media-used-title" className="flex items-center gap-2 mb-3 text-sm font-medium text-foreground"><TitleIcon icon={Link2} />
        Used in
      </h3>
      {asset.usages.length === 0 ? (
        <p className="text-sm text-muted-foreground">Not used anywhere yet.</p>
      ) : (
        <ul className="flex flex-col gap-1.5 text-sm text-foreground">
          {asset.usages.map((u) => (
            <li key={`${u.entity}-${u.entity_id}-${u.field}`}>{u.label}</li>
          ))}
        </ul>
      )}
    </section>
  );
}
