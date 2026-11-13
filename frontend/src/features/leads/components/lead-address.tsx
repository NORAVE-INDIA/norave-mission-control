import { cn } from "@/lib/utils";

type Props = { address: string; city: string; className?: string };

/**
 * The full shop address (shop number, street, market, area and city) as Google or the CSV gave it,
 * wrapping onto as many lines as it needs. Falls back to the city when no address was saved.
 */
export function LeadAddress({ address, city, className }: Props) {
  const text = address.trim() || city.trim();
  return <span className={cn("text-pretty [overflow-wrap:anywhere]", !text && "text-muted-foreground", className)}>{text || "No address saved"}</span>;
}
