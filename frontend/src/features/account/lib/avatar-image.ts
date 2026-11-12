import type { CropRect } from "@/features/media/api/schemas";

/** The largest side a saved profile picture has. Sharp at three times the biggest size it is shown at. */
export const AVATAR_SIDE = 512;
/** The smallest crop worth keeping, in pixels of the photo. */
export const AVATAR_MIN_SIDE = 16;
/** The photo itself never leaves the browser, so this only guards the browser's memory. */
export const PHOTO_MAX_BYTES = 60 * 1024 * 1024;
export const PHOTO_ACCEPT = "image/jpeg,image/png,image/webp";
/** The biggest canvas used while shrinking. Small enough for phones, big enough for a clean result. */
const WORK_MAX = 2048;

const ALLOWED = new Set(["image/jpeg", "image/png", "image/webp"]);
const HEIC = /\.(heic|heif)$/i;

export const MSG_PHOTO_TYPE = "Choose a JPEG, PNG or WebP photo.";
export const MSG_PHOTO_HEIC = "iPhone HEIC photos are not supported yet. Share the photo as JPEG and try again.";
export const MSG_PHOTO_SIZE = "This photo is too large to open. Choose one under 60 MB.";
export const MSG_PHOTO_READ = "This photo could not be opened. Try saving it again as JPEG or PNG.";
export const MSG_PHOTO_SMALL = "This photo is too small. Choose a larger one.";

/** A plain sentence when the photo cannot be used, otherwise null. */
export function checkPhoto(file: { name: string; type: string; size: number }): string | null {
  const type = file.type.toLowerCase();
  if (type.startsWith("image/hei") || HEIC.test(file.name)) return MSG_PHOTO_HEIC;
  if (!ALLOWED.has(type)) return MSG_PHOTO_TYPE;
  if (file.size <= 0) return MSG_PHOTO_READ;
  if (file.size > PHOTO_MAX_BYTES) return MSG_PHOTO_SIZE;
  return null;
}

/** An opened photo: what is drawn from, its upright size, and an address for showing it. */
export type Picture = {
  source: CanvasImageSource;
  width: number;
  height: number;
  url: string;
  release: () => void;
};

async function decodeWithImage(url: string): Promise<HTMLImageElement> {
  const img = new Image();
  img.decoding = "async";
  img.src = url;
  await img.decode();
  return img;
}

/**
 * Opens a photo upright (EXIF rotation applied, the same way the page shows it).
 * createImageBitmap first, an image element when the browser cannot (some phones refuse huge photos).
 */
export async function loadPicture(blob: Blob): Promise<Picture> {
  const url = URL.createObjectURL(blob);
  try {
    const bitmap = await createImageBitmap(blob, { imageOrientation: "from-image" });
    return {
      source: bitmap,
      width: bitmap.width,
      height: bitmap.height,
      url,
      release: () => {
        bitmap.close();
        URL.revokeObjectURL(url);
      },
    };
  } catch {
    try {
      const img = await decodeWithImage(url);
      return { source: img, width: img.naturalWidth, height: img.naturalHeight, url, release: () => URL.revokeObjectURL(url) };
    } catch (e) {
      URL.revokeObjectURL(url);
      throw e;
    }
  }
}

/** The side of the saved picture for a crop this many photo pixels wide: the crop itself, never past 512, never enlarged. */
export function outputSide(cropSidePx: number): number {
  return Math.max(1, Math.min(AVATAR_SIDE, Math.floor(cropSidePx)));
}

/**
 * The first canvas size: the output doubled until it would pass the crop or the
 * working limit. Every step after it halves exactly, which keeps edges smooth.
 */
export function firstStep(cropSidePx: number, out: number): number {
  let side = out;
  while (side * 2 <= Math.min(cropSidePx, WORK_MAX)) side *= 2;
  return side;
}

function canvas(side: number): { el: HTMLCanvasElement; ctx: CanvasRenderingContext2D } {
  const el = document.createElement("canvas");
  el.width = side;
  el.height = side;
  const ctx = el.getContext("2d");
  if (!ctx) throw new Error(MSG_PHOTO_READ);
  ctx.imageSmoothingEnabled = true;
  ctx.imageSmoothingQuality = "high";
  return { el, ctx };
}

function toBlob(el: HTMLCanvasElement, type: string, quality?: number): Promise<Blob | null> {
  return new Promise((resolve) => el.toBlob(resolve, type, quality));
}

/**
 * Cuts the crop out of the photo and shrinks it to the saved size in halving
 * steps. Answers a WebP, or a PNG where the browser cannot make WebP (older
 * Safari). The server re-encodes it either way.
 */
export async function renderAvatar(pic: Picture, crop: CropRect): Promise<Blob> {
  const sx = crop.x * pic.width;
  const sy = crop.y * pic.height;
  const side = Math.min(crop.w * pic.width, crop.h * pic.height);
  if (side < AVATAR_MIN_SIDE) throw new Error(MSG_PHOTO_SMALL);
  const out = outputSide(side);

  let size = firstStep(side, out);
  let cur = canvas(size);
  cur.ctx.drawImage(pic.source, sx, sy, side, side, 0, 0, size, size);
  while (size > out) {
    const next = Math.max(out, Math.floor(size / 2));
    const step = canvas(next);
    step.ctx.drawImage(cur.el, 0, 0, size, size, 0, 0, next, next);
    cur.el.width = 0; // frees the bigger canvas straight away on phones
    cur = step;
    size = next;
  }

  const webp = await toBlob(cur.el, "image/webp", 0.92);
  const blob = webp && webp.type === "image/webp" ? webp : await toBlob(cur.el, "image/png");
  cur.el.width = 0;
  if (!blob) throw new Error(MSG_PHOTO_READ);
  return blob;
}
