"use client";

import { CameraOff, FlipHorizontal2 } from "lucide-react";
import { motion, useReducedMotion } from "motion/react";
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";

import { PxSelect } from "@/components/shared/px-select";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { ease } from "@/lib/motion";
import { pushScanTarget } from "@/lib/scan/handheld";
import { createReadGate, mirrorFor } from "@/lib/scan/read-gate";
import { getDetector, readFrame, type Detector } from "@/lib/scan/reader";
import { cn } from "@/lib/utils";

type Props = {
  open: boolean;
  onClose: () => void;
  onRead: (code: string) => void;
  title?: string;
  description?: string;
  /** Shown under the camera while it is open (Scan sizes in order puts its progress and Save here). */
  children?: ReactNode;
  /** False turns the camera off while the dialog stays open (nothing left to read); true starts it again. */
  reading?: boolean;
};

type Status = "starting" | "live" | "paused" | "denied" | "busy" | "none" | "insecure" | "failed" | "reader";

const WORDS: Record<Exclude<Status, "starting" | "live" | "paused">, string> = {
  denied: "The camera is not allowed for Mission Control. Allow it from the camera mark in the address bar, then press Try again.",
  busy: "Another app is using the camera. Close it and press Try again.",
  none: "No camera was found. Type the number under the stripes instead.",
  insecure: "The camera opens only on Mission Control's secure address. Open Mission Control the usual way and scan there.",
  failed: "The camera could not start. Press Try again, or type the number instead.",
  reader: "The scanner could not load just now. Press Try again, or type the number instead.",
};
/** Readings that fail in a row before the reader is called broken, rather than just not seeing a code. */
const READER_FAILS = 10;
const HOLD_BACK = "Hold the label a little further back, about a hand's length.";
const FLIP_KEY = "norave.scan.flip";
const CAMERA_KEY = "norave.scan.camera";
const EVERY_MS = 150;
const HINT_AFTER_MS = 4000;

function remembered(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

function remember(key: string, value: string) {
  try {
    localStorage.setItem(key, value);
  } catch {
    // A private window keeps nothing; the choice simply lasts this visit.
  }
}

function forget(key: string) {
  try {
    localStorage.removeItem(key);
  } catch {
    // Nothing kept, nothing to forget.
  }
}

function statusOf(e: unknown): Status {
  const name = e instanceof DOMException ? e.name : "";
  if (name === "NotAllowedError" || name === "SecurityError") return "denied";
  if (name === "NotReadableError" || name === "AbortError") return "busy";
  if (name === "NotFoundError") return "none";
  return "failed";
}

/**
 * The barcode scanner (S17b), one for every place that scans. It opens the camera only while it is open and ends every
 * camera track the moment it closes, the tab is hidden or the page is left, so the camera light goes off. A code counts
 * after two matching frames with a valid last digit. The view of a camera facing the person is flipped like a mirror;
 * the reader always reads the picture the right way round.
 */
export function BarcodeScanner({ open, onClose, onRead, title = "Scan barcode", description = "Hold the barcode inside the frame. It reads by itself.", children, reading = true }: Props) {
  // A handheld scanner's code goes to the scanner that is open, the same as a camera read (Phase 1).
  const readRef = useRef(onRead);
  useEffect(() => {
    readRef.current = onRead;
  });
  // While it waits (reading off, for example during Save) a scan is held back here, never sent to the page beneath.
  const readingRef = useRef(reading);
  useEffect(() => {
    readingRef.current = reading;
  });
  useEffect(() => {
    if (!open) return;
    return pushScanTarget((code) => {
      if (readingRef.current) readRef.current(code);
    });
  }, [open]);
  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="gap-3 sm:max-w-md">
        <DialogHeader className="pr-8">
          <DialogTitle className="font-display text-lg">{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
        {open && reading ? <ScannerBody onRead={onRead} /> : null}
        {open ? children : null}
      </DialogContent>
    </Dialog>
  );
}

function ScannerBody({ onRead }: { onRead: (code: string) => void }) {
  const video = useRef<HTMLVideoElement>(null);
  const stream = useRef<MediaStream | null>(null);
  const read = useRef(onRead);
  const reduce = useReducedMotion();
  const [status, setStatus] = useState<Status>("starting");
  const [mirror, setMirror] = useState(true);
  const [cameras, setCameras] = useState<{ value: string; label: string }[]>([]);
  const [camera, setCamera] = useState(() => remembered(CAMERA_KEY) ?? "");
  const [hint, setHint] = useState("");
  const [hit, setHit] = useState(0);
  // The camera actually running, for the picker (the browser may choose a different one than asked).
  const [showing, setShowing] = useState("");
  useEffect(() => {
    read.current = onRead;
  }, [onRead]);

  // Each start gets a number; a camera that answers after a newer start, or after closing, is stopped at once.
  const run = useRef(0);
  const stop = useCallback(() => {
    run.current++;
    stream.current?.getTracks().forEach((t) => t.stop());
    stream.current = null;
  }, []);

  const start = useCallback(async () => {
    stop();
    const mine = run.current;
    if (!window.isSecureContext || !navigator.mediaDevices?.getUserMedia) {
      setStatus("insecure");
      return;
    }
    setStatus("starting");
    try {
      const s = await navigator.mediaDevices.getUserMedia({
        video: camera ? { deviceId: { exact: camera } } : { facingMode: { ideal: "environment" }, width: { ideal: 1280 } },
        audio: false,
      });
      if (mine !== run.current) {
        s.getTracks().forEach((t) => t.stop());
        return;
      }
      stream.current = s;
      const track = s.getVideoTracks()[0];
      const settings = track?.getSettings();
      // A camera picked by name rarely says which way it faces; its name usually does ("Back Camera").
      const facing = settings?.facingMode ?? (/back|rear|environment/i.test(track?.label ?? "") ? "environment" : undefined);
      const saved = remembered(FLIP_KEY);
      setMirror(mirrorFor(facing, saved === "flip" || saved === "plain" ? saved : null));
      if (video.current) {
        video.current.srcObject = s;
        await video.current.play().catch(() => {});
      }
      const devices = await navigator.mediaDevices.enumerateDevices().catch(() => []);
      const list = devices.filter((d) => d.kind === "videoinput").map((d, i) => ({ value: d.deviceId, label: d.label || `Camera ${i + 1}` }));
      setCameras(list.length > 1 ? list : []);
      setShowing(settings?.deviceId ?? "");
      setStatus("live");
    } catch (e) {
      if (mine !== run.current) return;
      // A remembered camera that is gone (unplugged, renamed) is forgotten, and the usual camera opens instead.
      if (camera && e instanceof DOMException && (e.name === "OverconstrainedError" || e.name === "NotFoundError")) {
        forget(CAMERA_KEY);
        setCamera("");
        return;
      }
      setStatus(statusOf(e));
    }
  }, [camera, stop]);

  // The camera runs only while this is on screen and the tab is in view. Hidden, it stops and the reading pauses.
  useEffect(() => {
    // Starting the camera is the outside system this effect keeps in step with; its status is that system's answer.
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void start();
    // Only a camera that was running when the tab hid starts again when it comes back.
    let paused = false;
    const onVisible = () => {
      if (document.visibilityState === "hidden") {
        if (!stream.current) return;
        paused = true;
        stop();
        setStatus("paused");
      } else if (paused) {
        paused = false;
        void start();
      }
    };
    document.addEventListener("visibilitychange", onVisible);
    return () => {
      document.removeEventListener("visibilitychange", onVisible);
      stop();
    };
  }, [start, stop]);

  // Read a frame every 150 ms while live; a code counts through the gate, and a hint shows when nothing reads.
  useEffect(() => {
    if (status !== "live") return;
    const gate = createReadGate();
    let detector: Detector | null = null;
    let busy = false;
    let lastRead = Date.now();
    let alive = true;
    let fails = 0;
    // A reader that cannot load, or fails frame after frame, releases the camera and says so.
    const broken = () => {
      if (!alive) return;
      stop();
      setStatus("reader");
    };
    getDetector()
      .then((d) => (detector = d))
      .catch(broken);
    const timer = setInterval(() => {
      const v = video.current;
      if (!detector || busy || !v || v.readyState < 2) return;
      busy = true;
      readFrame(detector, v)
        .then((seen) => {
          if (!alive) return;
          fails = 0;
          if (seen.length) lastRead = Date.now();
          setHint(Date.now() - lastRead > HINT_AFTER_MS ? HOLD_BACK : "");
          const code = gate.frame(seen);
          if (!code) return;
          navigator.vibrate?.(40);
          setHit((n) => n + 1);
          read.current(code);
        })
        .catch(() => {
          if (++fails >= READER_FAILS) broken();
        })
        .finally(() => {
          busy = false;
        });
    }, EVERY_MS);
    return () => {
      alive = false;
      clearInterval(timer);
    };
  }, [status, stop]);

  const problem = status !== "starting" && status !== "live" && status !== "paused" ? WORDS[status] : "";
  return (
    <div className="grid gap-3">
      {problem ? (
        <div className="flex items-center gap-3 border border-border bg-surface px-4 py-5">
          <CameraOff aria-hidden className="size-5 shrink-0 text-muted-foreground" strokeWidth={1.5} />
          <span className="text-sm text-muted-foreground">The camera is off.</span>
        </div>
      ) : null}
      {/* Kept mounted while the camera is off, so a Try again has its view ready; only hidden. */}
      <div className={cn("relative aspect-[4/3] w-full overflow-hidden bg-black", problem && "hidden")}>
        <video ref={video} muted playsInline aria-label="Camera view" className={cn("size-full object-cover", mirror && "-scale-x-100")} />
        {problem ? null : (
          // The frame tightens for a moment on a read. It flips with the view, so it always sits where the code is.
          <motion.div
            key={hit}
            aria-hidden
            className={cn("pointer-events-none absolute inset-x-[15%] inset-y-[30%]", mirror && "-scale-x-100")}
            initial={hit && !reduce ? { scale: 0.9 } : false}
            animate={{ scale: 1 }}
            transition={{ duration: 0.24, ease }}
          >
            {["top-0 left-0 border-t-2 border-l-2", "top-0 right-0 border-t-2 border-r-2", "bottom-0 left-0 border-b-2 border-l-2", "bottom-0 right-0 border-b-2 border-r-2"].map((c) => (
              <span key={c} className={cn("absolute size-6 border-white", c)} />
            ))}
          </motion.div>
        )}
      </div>
      <p role="status" aria-live="polite" className={cn("min-h-5 text-sm text-pretty", problem ? "text-danger" : "text-muted-foreground")}>
        {problem || hint || (status === "starting" ? "Starting the camera" : "")}
      </p>
      <div className="flex flex-wrap items-center gap-2">
        {problem && status !== "insecure" && status !== "none" ? (
          <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" onClick={() => void start()}>
            Try again
          </Button>
        ) : null}
        {status === "live" ? (
          <Button
            type="button"
            variant="outline"
            className="h-11 px-3 sm:h-9"
            aria-pressed={mirror}
            onClick={() => {
              remember(FLIP_KEY, mirror ? "plain" : "flip");
              setMirror(!mirror);
            }}
          >
            <FlipHorizontal2 aria-hidden strokeWidth={1.5} />
            Flip view
          </Button>
        ) : null}
        {cameras.length > 1 ? (
          <PxSelect
            value={showing || camera || cameras[0].value}
            items={cameras}
            label="Camera"
            className="h-11 min-w-44 sm:h-9"
            onChange={(id) => {
              remember(CAMERA_KEY, id);
              setCamera(id);
            }}
          />
        ) : null}
      </div>
    </div>
  );
}
