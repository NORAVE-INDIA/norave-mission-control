import type { ReadinessItem } from "../api/schemas";
import type { Target } from "./target";

/** What the publish controls need to know about a product or collection. Built by the editor from its loaded data. */
export type PublishFacts = {
  target: Target;
  name: string;
  /** draft, active or archived. */
  status: string;
  deleted: boolean;
  publishedVersion: number;
  hasChanges: boolean;
  /** The product or collection version the person is looking at. */
  version: number;
  readiness: readonly ReadinessItem[];
  /** The form has typed text that is not saved yet, so Publish would leave it out. */
  dirty: boolean;
  /** What Publish sends to guard against a change in between. Defaults to { version }. The site uses its draft revision. */
  lock?: { version?: number; revision?: number };
};

/** The things a person can ask for. One word each, handled in publish-dialogs. */
export type Ask = "publish" | "unpublish" | "archive" | "unarchive" | "discard" | "history" | "changes";

/** Which asks make sense for a state. The one table behind the menu and the buttons. */
export function allowedAsks(f: Pick<PublishFacts, "status" | "hasChanges" | "deleted" | "publishedVersion">): Ask[] {
  if (f.deleted) return [];
  const asks: Ask[] = [];
  if (f.status === "active") asks.push("unpublish", "archive");
  if (f.status === "draft") asks.push("archive");
  if (f.status === "archived") asks.push("unarchive");
  if (f.hasChanges && f.status !== "archived") asks.push("discard");
  asks.push("history");
  return asks;
}

/** Publish applies to a draft, or to a live item with changes waiting. */
export function canPublishNow(f: Pick<PublishFacts, "status" | "hasChanges" | "deleted">): boolean {
  if (f.deleted) return false;
  return f.status === "draft" || (f.status === "active" && f.hasChanges);
}
