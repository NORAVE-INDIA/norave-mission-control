"use client";

import { Download, FileSpreadsheet, FileText, FileType } from "lucide-react";

import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";

/** The three ways every download comes (owner, 6 Dec 2026): never a spreadsheet alone. */
export type DownloadFormat = "pdf" | "csv" | "md";

export const DOWNLOAD_FORMATS: { value: DownloadFormat; label: string; hint: string; icon: typeof FileText }[] = [
  { value: "pdf", label: "PDF", hint: "To read, print or send", icon: FileText },
  { value: "csv", label: "Spreadsheet", hint: "For the accountant", icon: FileSpreadsheet },
  { value: "md", label: "Markdown", hint: "Plain text with tables", icon: FileType },
];

type Props = {
  /** The button's words, for example "Download the month". */
  label: string;
  pending: boolean;
  disabled?: boolean;
  onPick: (format: DownloadFormat) => void;
  className?: string;
};

/** One Download button that opens the PDF, spreadsheet and Markdown choices (Expenses, Profit and loss). */
export function DownloadMenu({ label, pending, disabled, onPick, className }: Props) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button type="button" variant="outline" className={className ?? "h-11 gap-2 sm:h-9"} disabled={pending || disabled} />}>
        <Download aria-hidden strokeWidth={1.5} />
        {pending ? "Preparing" : label}
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-64">
        {DOWNLOAD_FORMATS.map((f) => (
          <DropdownMenuItem key={f.value} className="min-h-11 gap-3 px-2 md:min-h-9" onClick={() => onPick(f.value)}>
            <f.icon aria-hidden strokeWidth={1.5} />
            <span className="grid">
              <span>{f.label}</span>
              <span className="text-xs text-muted-foreground">{f.hint}</span>
            </span>
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
