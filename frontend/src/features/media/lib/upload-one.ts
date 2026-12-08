import { confirmUpload, discardUpload, requestUpload } from "../api/hooks";
import type { MediaAsset } from "../api/schemas";
import { putFile } from "./put-file";

/**
 * One picture straight into the media library: a place to put it, the file sent with progress, then the server checks
 * and sizes it with its description. An upload that fails or is stopped after the server handed out its place is
 * thrown away there, so it never counts towards the pending limit.
 */
export async function uploadOne(file: File, altText: string, opts: { signal: AbortSignal; onProgress: (fraction: number) => void }): Promise<MediaAsset> {
  let ticketId: string | null = null;
  try {
    const ticket = await requestUpload(file, opts.signal);
    ticketId = ticket.id;
    await putFile({ url: ticket.upload_url, headers: ticket.headers, file, signal: opts.signal, onProgress: opts.onProgress });
    return await confirmUpload(ticket.id, altText, opts.signal);
  } catch (e) {
    // Best effort: a confirm the server refused has already been thrown away there.
    if (ticketId) void discardUpload(ticketId).catch(() => {});
    throw e;
  }
}
