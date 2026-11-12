import type { MediaAsset } from "../api/schemas";

/** The picture to show large: the uncropped version near 960 px wide, else the biggest one that is not huge. */
export function previewUrl(asset: Pick<MediaAsset, "variants" | "thumb_url">): string | null {
  const orig = asset.variants.filter((v) => v.ratio === "orig").sort((a, b) => a.width - b.width);
  if (orig.length === 0) return asset.thumb_url ?? null;
  const target = orig.find((v) => v.width >= 960) ?? orig[orig.length - 1];
  return target.url;
}

/** The address to copy: the biggest uncropped version, or the social preview when there are no sizes. */
export function linkUrl(asset: Pick<MediaAsset, "variants" | "share_url" | "thumb_url">): string | null {
  const orig = asset.variants.filter((v) => v.ratio === "orig").sort((a, b) => b.width - a.width);
  return orig[0]?.url ?? asset.share_url ?? asset.thumb_url ?? null;
}
