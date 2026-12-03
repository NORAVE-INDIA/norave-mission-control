import type { Seen } from "./read-gate";

/** The reader file, served by Mission Control itself (public/vendor), never from another site. */
export const READER_WASM = "/vendor/zxing_reader-3.1.7.wasm";

const FORMATS: ("ean_13" | "upc_a")[] = ["ean_13", "upc_a"];

type Box = { x: number; y: number; width: number; height: number };
type Detected = { rawValue: string; boundingBox?: Box };
export type Detector = { detect(source: HTMLVideoElement): Promise<Detected[]> };
type DetectorClass = { new (o: { formats: string[] }): Detector; getSupportedFormats(): Promise<string[]> };

let ready: Promise<Detector> | null = null;

/**
 * The barcode reader: the browser's own where it reads EAN-13 (Chrome on a Mac and on Android), else the WebAssembly
 * reader (Safari on iPhone and Mac), loaded once and only when a scanner first opens. Both run the same checks after.
 */
export function getDetector(): Promise<Detector> {
  ready ??= (async () => {
    const native = (globalThis as { BarcodeDetector?: DetectorClass }).BarcodeDetector;
    if (native) {
      const formats = await native.getSupportedFormats().catch(() => [] as string[]);
      if (formats.includes("ean_13")) return new native({ formats: FORMATS });
    }
    const mod = await import("barcode-detector/ponyfill");
    mod.prepareZXingModule({ overrides: { locateFile: (path: string, prefix: string) => (path.endsWith(".wasm") ? READER_WASM : prefix + path) } });
    return new mod.BarcodeDetector({ formats: FORMATS }) as unknown as Detector;
  })();
  // A reader that failed to load is tried afresh next time.
  ready.catch(() => {
    ready = null;
  });
  return ready;
}

/** One frame's readings, with each code's middle as a share of the picture, for the nearest to the middle rule. */
export async function readFrame(detector: Detector, video: HTMLVideoElement): Promise<Seen[]> {
  const found = await detector.detect(video);
  const w = video.videoWidth || 1;
  const h = video.videoHeight || 1;
  return found.map((d) =>
    d.boundingBox ? { raw: d.rawValue, x: (d.boundingBox.x + d.boundingBox.width / 2) / w, y: (d.boundingBox.y + d.boundingBox.height / 2) / h } : { raw: d.rawValue },
  );
}
