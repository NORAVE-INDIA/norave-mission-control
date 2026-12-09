"use client";

import { AudioLines, Mic, Square } from "lucide-react";
import { motion, useReducedMotion } from "motion/react";
import { useEffect, useRef, useState } from "react";

import { Button } from "@/components/ui/button";
import { errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { useTranscribe } from "../api/speech";

/** A recording stops on its own after a minute, so it stays within what the server takes. */
const MOST_MS = 60_000;

type Props = {
  /** The words heard, to add to the box. */
  onText: (text: string) => void;
  /** What went wrong, in plain words; "" when it is fine again. */
  onProblem: (problem: string) => void;
  disabled?: boolean;
  className?: string;
};

/** The kind of recording this browser makes, or "" when it cannot record. */
function recordingKind(): string {
  if (typeof MediaRecorder === "undefined" || !navigator.mediaDevices?.getUserMedia) return "";
  return ["audio/webm;codecs=opus", "audio/webm", "audio/mp4", "audio/ogg"].find((k) => MediaRecorder.isTypeSupported(k)) ?? "";
}

/**
 * Speak instead of typing (owner, 9 Dec 2026, as in Velocity): tap to record, tap again to stop, and the words are
 * added to the box. Hidden where the browser cannot record.
 */
export function VoiceButton({ onText, onProblem, disabled = false, className }: Props) {
  const [kind] = useState(recordingKind);
  const [recording, setRecording] = useState(false);
  const recorder = useRef<MediaRecorder | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const transcribe = useTranscribe();
  const still = useReducedMotion();

  // Leaving the screen mid recording stops the microphone and throws the recording away.
  useEffect(
    () => () => {
      clearTimeout(timer.current);
      const r = recorder.current;
      if (r && r.state !== "inactive") {
        r.ondataavailable = null;
        r.onstop = null;
        r.stop();
        r.stream.getTracks().forEach((t) => t.stop());
      }
    },
    [],
  );

  if (!kind) return null;

  const stop = () => {
    clearTimeout(timer.current);
    if (recorder.current?.state === "recording") recorder.current.stop();
  };

  const start = async () => {
    onProblem("");
    let stream: MediaStream;
    try {
      stream = await navigator.mediaDevices.getUserMedia({ audio: true });
    } catch {
      onProblem("The microphone is off for Mission Control. Allow it in the browser, then try again.");
      return;
    }
    const r = new MediaRecorder(stream, { mimeType: kind });
    const parts: Blob[] = [];
    const began = Date.now();
    r.ondataavailable = (e) => {
      if (e.data.size > 0) parts.push(e.data);
    };
    r.onstop = () => {
      stream.getTracks().forEach((t) => t.stop());
      recorder.current = null;
      setRecording(false);
      if (Date.now() - began < 600) {
        onProblem("That was too short. Hold on a moment longer as you speak.");
        return;
      }
      transcribe.mutate(new Blob(parts, { type: r.mimeType || kind }), {
        onSuccess: (out) => onText(out.text),
        onError: (e) => onProblem(errorMessage(e)),
      });
    };
    recorder.current = r;
    r.start();
    setRecording(true);
    timer.current = setTimeout(stop, MOST_MS);
  };

  const busy = transcribe.isPending;
  const label = recording ? "Stop and add the words" : busy ? "Writing down what you said" : "Speak instead of typing";
  return (
    <Button
      type="button"
      variant={recording ? "default" : "outline"}
      className={cn("h-11 gap-2 px-3 sm:h-9", className)}
      aria-label={label}
      aria-pressed={recording}
      disabled={disabled || busy}
      onClick={() => (recording ? stop() : void start())}
    >
      {recording ? (
        <motion.span aria-hidden className="grid place-items-center" animate={still ? undefined : { opacity: [1, 0.35, 1] }} transition={{ duration: 1.2, repeat: Infinity, ease: "easeInOut" }}>
          <Square strokeWidth={1.75} className="size-3.5 fill-current" />
        </motion.span>
      ) : busy ? (
        <motion.span aria-hidden className="grid place-items-center" animate={still ? undefined : { opacity: [1, 0.4, 1] }} transition={{ duration: 0.9, repeat: Infinity, ease: "easeInOut" }}>
          <AudioLines strokeWidth={1.5} />
        </motion.span>
      ) : (
        <Mic aria-hidden strokeWidth={1.5} />
      )}
      <span>{recording ? "Stop" : busy ? "Writing" : "Speak"}</span>
    </Button>
  );
}
