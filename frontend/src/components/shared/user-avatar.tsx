"use client";

import { useState } from "react";

import { cn } from "@/lib/utils";

/** "Simran Dhindsa" gives "SD", "Akash" gives "A". */
export function initials(fullName: string): string {
  const parts = fullName.trim().split(/\s+/).filter(Boolean);
  const letters = parts.length > 1 ? [parts[0], parts[parts.length - 1]] : parts.slice(0, 1);
  return letters.map((p) => p[0]?.toUpperCase() ?? "").join("");
}

type UserAvatarProps = {
  name: string;
  /** The profile picture. Null, or a picture that fails to load, shows the initials. */
  src: string | null | undefined;
  /** Size and text size, for example "size-8 text-[0.7rem]". */
  className?: string;
};

function AvatarImage({ src, onFail }: { src: string; onFail: () => void }) {
  return (
    // Already a small square WebP from the media bucket, no resizing needed.
    // eslint-disable-next-line @next/next/no-img-element
    <img src={src} alt="" width={512} height={512} decoding="async" draggable={false} onError={onFail} className="size-full object-cover" />
  );
}

/** A person's profile picture, or their initials when they have none. Decorative: the name is always written nearby. */
export function UserAvatar({ name, src, className }: UserAvatarProps) {
  const [failed, setFailed] = useState<string | null>(null);
  const show = src && failed !== src ? src : null;
  return (
    <span
      aria-hidden
      className={cn(
        "inline-flex size-8 shrink-0 items-center justify-center overflow-hidden border border-border-strong text-[0.7rem] font-medium tracking-wide text-foreground select-none",
        className,
      )}
    >
      {show ? <AvatarImage key={show} src={show} onFail={() => setFailed(show)} /> : initials(name)}
    </span>
  );
}
