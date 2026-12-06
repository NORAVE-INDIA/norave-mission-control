"use client";

import { FileCode2, ImageDown, QrCode } from "lucide-react";
import { useEffect, useId, useRef, useState } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { Panel } from "@/components/shared/panel";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiError, apiDownload, errorMessage, saveDownload } from "@/lib/api/client";
import { env } from "@/lib/env";

const qrPath = (address: string, format: "svg" | "png") => `/v1/tools/qr?address=${encodeURIComponent(address)}&format=${format}`;

/**
 * The QR code maker (Phase 17d1): any address on the store as a black on white code, previewed, then saved as a PNG
 * (for a phone, a chat or a print shop) or an SVG (sharp at any size). The server refuses addresses off the store.
 */
export function QrMaker() {
  const storeHost = new URL(env.NEXT_PUBLIC_STORE_URL).host;
  const [address, setAddress] = useState("");
  const [made, setMade] = useState<{ address: string; shown: string; url: string } | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState<"make" | "png" | "svg" | null>(null);
  const previewId = useId();
  // The preview's address in memory, let go when a new code replaces it or the page closes.
  const shown = useRef<string | null>(null);
  useEffect(() => () => void (shown.current && URL.revokeObjectURL(shown.current)), []);

  const fieldError = error instanceof ApiError ? error.fields?.address : undefined;

  const make = async () => {
    if (busy) return;
    setBusy("make");
    setError(null);
    try {
      const file = await apiDownload(qrPath(address, "svg"));
      const url = URL.createObjectURL(file.blob);
      if (shown.current) URL.revokeObjectURL(shown.current);
      shown.current = url;
      const typed = address.trim();
      // Shown as the place the code opens, so a lone "/" reads as the store's home.
      setMade({ address: typed, shown: typed.startsWith("/") ? storeHost + typed : typed.replace(/^https?:\/\//, ""), url });
    } catch (e) {
      setError(e);
    } finally {
      setBusy(null);
    }
  };

  const save = async (format: "png" | "svg") => {
    if (!made || busy) return;
    setBusy(format);
    setError(null);
    try {
      saveDownload(await apiDownload(qrPath(made.address, format)));
    } catch (e) {
      setError(e);
    } finally {
      setBusy(null);
    }
  };

  return (
    <Panel title="QR code" icon={QrCode} description="A code that opens a page on the store, for a tag, a box insert or a print.">
      <div className="grid gap-5 sm:grid-cols-[1fr_auto] sm:items-start">
        <form
          noValidate
          onSubmit={(e) => {
            e.preventDefault();
            void make();
          }}
          className="grid min-w-0 gap-3"
        >
          <FormField id="qr-address" label="Store address" error={fieldError} hint={`A page on the store, like /collections/hats, or its whole address on ${storeHost}.`}>
            <Input
              {...fieldProps("qr-address", fieldError, true)}
              value={address}
              maxLength={500}
              inputMode="url"
              autoCapitalize="none"
              spellCheck={false}
              placeholder="/collections/hats"
              disabled={busy === "make"}
              onChange={(e) => {
                setAddress(e.target.value);
                if (error) setError(null);
              }}
              className="h-11 sm:h-9"
            />
          </FormField>
          <div>
            <Button type="submit" className="h-11 gap-2 px-4 sm:h-9" disabled={busy !== null}>
              <QrCode aria-hidden strokeWidth={1.5} />
              {busy === "make" ? "Making" : "Make code"}
            </Button>
          </div>
          {error && !fieldError ? (
            <p role="alert" className="text-sm text-danger">
              {errorMessage(error)}
            </p>
          ) : null}
        </form>

        <figure className="grid justify-items-center gap-3" aria-labelledby={made ? previewId : undefined}>
          {busy === "make" ? (
            <Skeleton aria-label="Making the code" className="size-44 rounded-none" />
          ) : made ? (
            // A made file in memory, shown as it will print: next/image has nothing to resize here.
            // eslint-disable-next-line @next/next/no-img-element
            <img src={made.url} alt={`QR code for ${made.shown}`} width={176} height={176} className="size-44 border border-border bg-white" />
          ) : (
            <div className="grid size-44 place-items-center border border-dashed border-border text-center text-xs text-muted-foreground">
              <span className="px-4">The code shows here</span>
            </div>
          )}
          {made ? (
            <>
              <figcaption id={previewId} className="max-w-44 truncate text-xs text-muted-foreground" title={made.shown}>
                {made.shown}
              </figcaption>
              <div className="flex gap-2">
                <Button type="button" variant="outline" className="h-11 gap-2 px-3 sm:h-9" disabled={busy !== null} onClick={() => void save("png")}>
                  <ImageDown aria-hidden strokeWidth={1.5} />
                  {busy === "png" ? "Saving" : "PNG"}
                </Button>
                <Button type="button" variant="outline" className="h-11 gap-2 px-3 sm:h-9" disabled={busy !== null} onClick={() => void save("svg")}>
                  <FileCode2 aria-hidden strokeWidth={1.5} />
                  {busy === "svg" ? "Saving" : "SVG"}
                </Button>
              </div>
            </>
          ) : null}
        </figure>
      </div>
    </Panel>
  );
}
