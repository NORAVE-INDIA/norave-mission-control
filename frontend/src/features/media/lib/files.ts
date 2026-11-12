/** What the browser may send and how big. The same rules and words as the server. */
export const MAX_BYTES = 15 * 1024 * 1024;
export const ACCEPT = "image/jpeg,image/png,image/webp";

const ALLOWED = new Set(["image/jpeg", "image/png", "image/webp"]);
const HEIC_TYPES = new Set(["image/heic", "image/heif", "image/heic-sequence", "image/heif-sequence"]);

export const MSG_TYPE = "Only JPEG, PNG and WebP images can be uploaded.";
export const MSG_HEIC = "iPhone HEIC photos are not supported yet. Share the photo as JPEG and try again.";
export const MSG_SIZE = "Images can be at most 15 MB.";
export const MSG_EMPTY = "That file is empty.";

type FileLike = { name: string; type: string; size: number };

/** A plain sentence when the file cannot be uploaded, otherwise null. The server checks the real bytes again. */
export function checkFile(file: FileLike): string | null {
  const type = file.type.toLowerCase();
  const name = file.name.toLowerCase();
  if (HEIC_TYPES.has(type) || /\.(heic|heif)$/.test(name)) return MSG_HEIC;
  if (!ALLOWED.has(type)) return MSG_TYPE;
  if (file.size <= 0) return MSG_EMPTY;
  if (file.size > MAX_BYTES) return MSG_SIZE;
  return null;
}

/** 340 KB, 2.4 MB. */
export function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB`;
  const mb = bytes / (1024 * 1024);
  return `${mb >= 10 ? Math.round(mb) : Math.round(mb * 10) / 10} MB`;
}

const TYPE_LABEL: Record<string, string> = { "image/jpeg": "JPEG", "image/png": "PNG", "image/webp": "WebP" };

export function typeLabel(contentType: string | null | undefined): string {
  return contentType ? (TYPE_LABEL[contentType.toLowerCase()] ?? contentType) : "Unknown";
}

/** "3 images", "1 image". */
export function imageCount(n: number): string {
  return `${n} ${n === 1 ? "image" : "images"}`;
}
