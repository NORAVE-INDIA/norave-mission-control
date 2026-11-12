/** The whole upload may take this long. */
export const UPLOAD_TIMEOUT_MS = 120_000;
/** No progress for this long means the connection has stalled. */
export const UPLOAD_STALL_MS = 60_000;

/**
 * Sends a file to its upload address with real progress. fetch cannot report
 * upload progress, so this uses XMLHttpRequest. Resolves when the store has it.
 */
export function putFile(opts: {
  url: string;
  headers: Record<string, string>;
  file: Blob;
  onProgress: (fraction: number) => void;
  signal: AbortSignal;
  timeoutMs?: number;
  stallMs?: number;
}): Promise<void> {
  const { url, headers, file, onProgress, signal, timeoutMs = UPLOAD_TIMEOUT_MS, stallMs = UPLOAD_STALL_MS } = opts;
  return new Promise<void>((resolve, reject) => {
    if (signal.aborted) {
      reject(new DOMException("Cancelled", "AbortError"));
      return;
    }
    const xhr = new XMLHttpRequest();
    xhr.open("PUT", url);
    xhr.timeout = timeoutMs;
    for (const [k, v] of Object.entries(headers)) xhr.setRequestHeader(k, v);
    let stalled = false;
    let stallTimer: ReturnType<typeof setTimeout> | undefined;
    const watch = () => {
      clearTimeout(stallTimer);
      stallTimer = setTimeout(() => {
        stalled = true;
        xhr.abort();
      }, stallMs);
    };
    watch();
    xhr.upload.onprogress = (e) => {
      watch();
      if (e.lengthComputable && e.total > 0) onProgress(Math.min(1, e.loaded / e.total));
    };
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) {
        onProgress(1);
        resolve();
      } else if (xhr.status === 403) {
        reject(new Error("The upload link ran out or did not match the file. Please try again."));
      } else {
        reject(new Error("The upload did not go through. Please try again."));
      }
    };
    xhr.onerror = () => reject(new Error("The connection dropped during the upload. Please try again."));
    xhr.ontimeout = () => reject(new Error("The upload took too long. Check the connection and try again."));
    const stop = () => xhr.abort();
    signal.addEventListener("abort", stop, { once: true });
    xhr.onabort = () =>
      reject(stalled ? new Error("The upload stopped moving. Check the connection and try again.") : new DOMException("Cancelled", "AbortError"));
    xhr.onloadend = () => {
      clearTimeout(stallTimer);
      signal.removeEventListener("abort", stop);
    };
    xhr.send(file);
  });
}
