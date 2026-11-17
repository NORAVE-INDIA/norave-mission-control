import { Archive, CircleDot, FilePen, Globe, Trash2, type LucideIcon } from "lucide-react";

import { Badge } from "@/components/ui/badge";

export type PublishState = "draft" | "published" | "changes" | "archived" | "trash";

type Input = { status: string; hasChanges?: boolean; deleted?: boolean };

/** One state from the server's status and flags. Anything unknown reads as a draft, the quietest. */
export function publishState({ status, hasChanges, deleted }: Input): PublishState {
  if (deleted) return "trash";
  if (status === "archived") return "archived";
  if (status === "active") return hasChanges ? "changes" : "published";
  return "draft";
}

/** The words and the icon of each state. The one table to change a label. */
const STATE: Record<PublishState, { label: string; icon: LucideIcon; variant: "default" | "outline" | "secondary" }> = {
  draft: { label: "Draft", icon: FilePen, variant: "outline" },
  published: { label: "Published", icon: Globe, variant: "default" },
  changes: { label: "Published with changes", icon: CircleDot, variant: "secondary" },
  archived: { label: "Archived", icon: Archive, variant: "outline" },
  trash: { label: "In trash", icon: Trash2, variant: "outline" },
};

/** Draft, Published, Published with changes, Archived or In trash. Always a word, never colour alone. */
export function PublishStatus(props: Input & { className?: string }) {
  const s = STATE[publishState(props)];
  const Icon = s.icon;
  return (
    <Badge variant={s.variant} className={props.className}>
      <Icon aria-hidden strokeWidth={1.5} />
      {s.label}
    </Badge>
  );
}
