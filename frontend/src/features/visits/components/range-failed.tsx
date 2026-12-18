"use client";

import { CalendarX, type LucideIcon } from "lucide-react";

import { EmptyState, LoadFailed } from "@/components/shared/empty-state";
import { Button } from "@/components/ui/button";
import { ApiError } from "@/lib/api/client";

import { rangeError } from "../lib/visits";

type Props = {
  icon: LucideIcon;
  /** What did not load, like "The visits did not load". */
  title: string;
  error: unknown;
  onRetry: () => void;
  /** Back to the usual days, for days the server will not show (more than 6 months, or a day ahead). */
  onReset: () => void;
};

/** A visits screen that could not show its days: the server's reason with a way back, or Try again (E8d). */
export function RangeFailed({ icon, title, error, onRetry, onReset }: Props) {
  const days = error instanceof ApiError && Boolean(error.fields?.to ?? error.fields?.from ?? error.fields?.by);
  if (!days) return <LoadFailed icon={icon} title={title} error={error} onRetry={onRetry} />;
  return (
    <div role="alert">
      <EmptyState
        icon={CalendarX}
        title="These days cannot be shown"
        text={rangeError(error)}
        action={
          <Button variant="outline" className="h-11 px-4 sm:h-9" onClick={onReset}>
            Show the last 7 days
          </Button>
        }
      />
    </div>
  );
}
