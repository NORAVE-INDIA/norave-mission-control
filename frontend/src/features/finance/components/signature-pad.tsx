"use client";

import { Eraser, Undo2, Upload } from "lucide-react";
import { useCallback, useEffect, useId, useRef, useState } from "react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Tabs, TabsList, TabsTab } from "@/components/ui/tabs";
import { cn } from "@/lib/utils";

type Method = "drawn" | "typed" | "uploaded";
type Point = { x: number; y: number; p: number };

/** Ink for the invoice: always black on a see-through background, whatever the screen theme. */
const INK = "black";
const PAD_W = 600;
const PAD_H = 200;

/** Draws strokes with soft curves, thicker where the pen pressed harder. */
function paint(ctx: CanvasRenderingContext2D, strokes: readonly Point[][], colour: string, scale: number) {
  ctx.save();
  ctx.scale(scale, scale);
  ctx.strokeStyle = colour;
  ctx.fillStyle = colour;
  ctx.lineCap = "round";
  ctx.lineJoin = "round";
  for (const s of strokes) {
    if (s.length === 1) {
      ctx.beginPath();
      ctx.arc(s[0].x, s[0].y, 1.4 + s[0].p * 1.6, 0, Math.PI * 2);
      ctx.fill();
      continue;
    }
    for (let i = 1; i < s.length; i++) {
      const a = s[i - 1];
      const b = s[i];
      const mid = { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 };
      ctx.lineWidth = 1.6 + ((a.p + b.p) / 2) * 2.6;
      ctx.beginPath();
      ctx.moveTo(a.x, a.y);
      ctx.quadraticCurveTo(a.x, a.y, mid.x, mid.y);
      ctx.lineTo(b.x, b.y);
      ctx.stroke();
    }
  }
  ctx.restore();
}

function toBlob(canvas: HTMLCanvasElement): Promise<Blob | null> {
  return new Promise((resolve) => canvas.toBlob((b) => resolve(b), "image/png"));
}

/** The display font the page uses, as a real family name the canvas can draw with. */
function displayFamily(el: HTMLElement): string {
  const probe = document.createElement("span");
  probe.className = "font-display";
  el.appendChild(probe);
  const family = getComputedStyle(probe).fontFamily || "serif";
  probe.remove();
  return family;
}

type Props = {
  /** The person who signs, used as the starting text for a typed signature. */
  name: string;
  busy: boolean;
  /** A see-through PNG of the signature, and how it was made. */
  onDone: (file: Blob, method: Method) => void;
  onCancel: () => void;
};

/**
 * Sign for the invoices: draw with a finger, pen or mouse, type the name in the
 * display serif, or upload a see-through PNG. The result is black ink on a
 * see-through background, trimmed by the server.
 */
export function SignaturePad({ name, busy, onDone, onCancel }: Props) {
  const id = useId();
  const [method, setMethod] = useState<Method>("drawn");
  const canvas = useRef<HTMLCanvasElement>(null);
  const strokes = useRef<Point[][]>([]);
  const drawing = useRef(false);
  const [count, setCount] = useState(0);
  const [typed, setTyped] = useState(name);
  const [file, setFile] = useState<File | null>(null);
  const [problem, setProblem] = useState<string | null>(null);

  const redraw = useCallback(() => {
    const c = canvas.current;
    const ctx = c?.getContext("2d");
    if (!c || !ctx) return;
    ctx.clearRect(0, 0, c.width, c.height);
    // On screen the ink follows the theme so it can be seen; the saved picture is always black.
    paint(ctx, strokes.current, getComputedStyle(c).color, c.width / PAD_W);
  }, []);

  useEffect(() => {
    const c = canvas.current;
    if (!c || method !== "drawn") return;
    const dpr = Math.min(window.devicePixelRatio || 1, 3);
    c.width = PAD_W * dpr;
    c.height = PAD_H * dpr;
    redraw();
  }, [method, redraw]);

  const at = (e: React.PointerEvent<HTMLCanvasElement>): Point => {
    const box = e.currentTarget.getBoundingClientRect();
    const pressure = e.pointerType === "mouse" ? 0.5 : e.pressure || 0.5;
    return { x: ((e.clientX - box.left) / box.width) * PAD_W, y: ((e.clientY - box.top) / box.height) * PAD_H, p: pressure };
  };

  const down = (e: React.PointerEvent<HTMLCanvasElement>) => {
    e.currentTarget.setPointerCapture(e.pointerId);
    drawing.current = true;
    strokes.current.push([at(e)]);
    setCount(strokes.current.length);
    redraw();
  };
  const move = (e: React.PointerEvent<HTMLCanvasElement>) => {
    if (!drawing.current) return;
    strokes.current[strokes.current.length - 1]?.push(at(e));
    redraw();
  };
  const up = () => {
    drawing.current = false;
  };
  const undo = () => {
    strokes.current.pop();
    setCount(strokes.current.length);
    redraw();
  };
  const clear = () => {
    strokes.current = [];
    setCount(0);
    redraw();
  };

  const save = async () => {
    setProblem(null);
    if (method === "uploaded") {
      if (!file) return setProblem("Choose a see-through PNG of the signature.");
      if (file.type !== "image/png") return setProblem("The signature must be a PNG with a see-through background.");
      return onDone(file, "uploaded");
    }
    const out = document.createElement("canvas");
    out.width = PAD_W * 2;
    out.height = PAD_H * 2;
    const ctx = out.getContext("2d");
    if (!ctx) return setProblem("This browser cannot draw the signature. Upload a PNG instead.");
    if (method === "drawn") {
      if (strokes.current.length === 0) return setProblem("Sign in the box first.");
      paint(ctx, strokes.current, INK, 2);
    } else {
      const text = typed.trim();
      if (!text) return setProblem("Type the name to sign with.");
      ctx.fillStyle = INK;
      ctx.textBaseline = "middle";
      ctx.textAlign = "center";
      let size = 150;
      const family = displayFamily(out.ownerDocument.body);
      do {
        ctx.font = `italic 400 ${size}px ${family}`;
        size -= 6;
      } while (ctx.measureText(text).width > out.width - 60 && size > 40);
      ctx.fillText(text, out.width / 2, out.height / 2);
    }
    const blob = await toBlob(out);
    if (!blob) return setProblem("This browser cannot save the signature. Upload a PNG instead.");
    onDone(blob, method);
  };

  return (
    <div className="flex flex-col gap-4">
      <Tabs value={method} onValueChange={(v) => { setMethod(v as Method); setProblem(null); }}>
        <TabsList aria-label="How to sign">
          <TabsTab value="drawn">Draw</TabsTab>
          <TabsTab value="typed">Type</TabsTab>
          <TabsTab value="uploaded">Upload</TabsTab>
        </TabsList>
      </Tabs>

      {method === "drawn" ? (
        <div className="flex flex-col gap-2">
          <canvas
            ref={canvas}
            aria-label="Signature box. Sign with a finger, pen or mouse."
            role="img"
            onPointerDown={down}
            onPointerMove={move}
            onPointerUp={up}
            onPointerCancel={up}
            className="aspect-[3/1] w-full cursor-crosshair touch-none border border-dashed border-border bg-surface text-foreground"
          />
          <div className="flex items-center justify-between gap-2">
            <p className="text-xs text-muted-foreground">Sign inside the box, the empty space is trimmed.</p>
            <div className="flex gap-2">
              <Button type="button" variant="outline" className="h-11 gap-1.5 px-3 sm:h-9" disabled={count === 0 || busy} onClick={undo}>
                <Undo2 aria-hidden strokeWidth={1.5} className="size-4" />
                Undo
              </Button>
              <Button type="button" variant="outline" className="h-11 gap-1.5 px-3 sm:h-9" disabled={count === 0 || busy} onClick={clear}>
                <Eraser aria-hidden strokeWidth={1.5} className="size-4" />
                Clear
              </Button>
            </div>
          </div>
        </div>
      ) : method === "typed" ? (
        <div className="flex flex-col gap-2">
          <Label htmlFor={`${id}-typed`}>Name to sign with</Label>
          <Input id={`${id}-typed`} value={typed} maxLength={60} onChange={(e) => setTyped(e.target.value)} className="h-11 sm:h-9" />
          <p aria-hidden className="flex min-h-24 items-center justify-center border border-dashed border-border bg-surface px-4 font-display text-4xl text-foreground italic">
            {typed.trim() || "Your name"}
          </p>
        </div>
      ) : (
        <div className="flex flex-col gap-2">
          <Label htmlFor={`${id}-file`}>Signature picture</Label>
          <label htmlFor={`${id}-file`} className={cn("flex min-h-24 cursor-pointer flex-col items-center justify-center gap-2 border border-dashed border-border bg-surface px-4 text-sm text-muted-foreground", file && "text-foreground")}>
            <Upload aria-hidden strokeWidth={1.5} className="size-5" />
            {file ? file.name : "Choose a see-through PNG"}
          </label>
          <input id={`${id}-file`} type="file" accept="image/png" className="sr-only" onChange={(e) => setFile(e.target.files?.[0] ?? null)} />
        </div>
      )}

      {problem ? (
        <p role="alert" className="text-sm text-danger">
          {problem}
        </p>
      ) : null}
      <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
        <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" disabled={busy} onClick={onCancel}>
          Cancel
        </Button>
        <Button type="button" className="h-11 px-4 sm:h-9" disabled={busy} onClick={() => void save()}>
          {busy ? "Saving" : "Use this signature"}
        </Button>
      </div>
    </div>
  );
}
