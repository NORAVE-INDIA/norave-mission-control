import { ApiError } from "@/lib/api/client";

/** The state of the files being added, as plain data so it can be tested without a browser. */
export type UploadStatus = "uploading" | "ready" | "processing" | "done" | "failed";

export type UploadItem = {
  key: string;
  name: string;
  size: number;
  previewUrl: string;
  status: UploadStatus;
  /** 0 to 1 while uploading. */
  progress: number;
  alt: string;
  error: string | null;
  assetId: string | null;
};

export type UploadAction =
  | { type: "add"; items: UploadItem[] }
  | { type: "progress"; key: string; progress: number }
  | { type: "uploaded"; key: string; assetId: string }
  | { type: "alt"; key: string; alt: string }
  | { type: "processing"; key: string }
  | { type: "done"; key: string }
  | { type: "failed"; key: string; error: string }
  | { type: "retry"; key: string; error: string }
  | { type: "remove"; key: string }
  | { type: "clear" };

function patch(items: UploadItem[], key: string, change: Partial<UploadItem>): UploadItem[] {
  return items.map((i) => (i.key === key ? { ...i, ...change } : i));
}

export function uploadReducer(items: UploadItem[], action: UploadAction): UploadItem[] {
  switch (action.type) {
    case "add":
      return [...items, ...action.items];
    case "progress":
      return patch(items, action.key, { progress: action.progress });
    case "uploaded":
      return patch(items, action.key, { status: "ready", progress: 1, assetId: action.assetId });
    case "alt":
      return patch(items, action.key, { alt: action.alt });
    case "processing":
      return patch(items, action.key, { status: "processing", error: null });
    case "done":
      return patch(items, action.key, { status: "done" });
    case "failed":
      return patch(items, action.key, { status: "failed", error: action.error });
    case "retry":
      // Back to ready, with the reason shown, so Add can be pressed again.
      return patch(items, action.key, { status: "ready", error: action.error });
    case "remove":
      return items.filter((i) => i.key !== action.key);
    case "clear":
      return [];
  }
}

/**
 * True when trying the same request again can work: the connection dropped, the request timed out
 * or the server had a problem. A refusal (4xx) stays refused.
 */
export function isRetryable(e: unknown): boolean {
  if (e instanceof ApiError) return e.status === 0 || e.status >= 500;
  return true;
}

export const ALT_MAX = 250;

/** An image can be saved when it is uploaded and described. */
export function canSave(item: UploadItem): boolean {
  return item.status === "ready" && item.alt.trim().length > 0 && item.alt.trim().length <= ALT_MAX;
}

export type UploadSummary = {
  total: number;
  uploading: number;
  ready: number;
  processing: number;
  done: number;
  failed: number;
  /** Ready images still missing a description. */
  needAlt: number;
  /** Nothing is moving: no file uploading and none being processed. */
  settled: boolean;
};

export function summarise(items: UploadItem[]): UploadSummary {
  const count = (s: UploadStatus) => items.filter((i) => i.status === s).length;
  const uploading = count("uploading");
  const processing = count("processing");
  return {
    total: items.length,
    uploading,
    ready: count("ready"),
    processing,
    done: count("done"),
    failed: count("failed"),
    needAlt: items.filter((i) => i.status === "ready" && i.alt.trim() === "").length,
    settled: uploading === 0 && processing === 0,
  };
}
