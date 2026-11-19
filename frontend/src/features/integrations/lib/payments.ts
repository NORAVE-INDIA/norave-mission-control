import { FlaskConical, IndianRupee, TestTube } from "lucide-react";

import type { ChoiceOption } from "@/components/shared/choice-toggle";

import type { Payments, PaymentsEngine } from "../api/schemas";

export type SwitchRights = { canSwitch: boolean; canLive: boolean };

export const ENGINE_LABEL: Record<PaymentsEngine, string> = {
  simulator: "Test checkout",
  razorpay_test: "Razorpay test",
  razorpay_live: "Real payments",
};

/** The three positions, each closed with its reason when it cannot be picked. */
export function engineOptions(p: Payments, rights: SwitchRights): ChoiceOption<PaymentsEngine>[] {
  const keysFor = (mode: "test" | "live") => p.key_mode === mode && p.secret_saved;
  // Someone who may not turn real payments off cannot leave that position either.
  const locked = !rights.canSwitch || (p.engine === "razorpay_live" && !rights.canLive);
  return [
    { value: "simulator", label: ENGINE_LABEL.simulator, icon: FlaskConical, description: "Our own test window. No money moves.", disabled: locked },
    { value: "razorpay_test", label: ENGINE_LABEL.razorpay_test, icon: TestTube, description: "Razorpay's window with test keys. No money moves.", disabled: locked || !keysFor("test") },
    { value: "razorpay_live", label: ENGINE_LABEL.razorpay_live, icon: IndianRupee, description: "Razorpay with live keys. Shoppers pay for real.", disabled: locked || !rights.canLive || !keysFor("live") },
  ];
}

/** Plain sentences saying why a position is closed, shown under the switch. */
export function switchNotes(p: Payments, rights: SwitchRights): string[] {
  if (!rights.canSwitch) return ["Only owners and admins switch payments."];
  if (p.engine === "razorpay_live" && !rights.canLive) return ["Real payments are on. Only the owner turns them off."];
  const notes: string[] = [];
  if (p.key_mode === "" || !p.secret_saved) notes.push("Save the Razorpay key ID and key secret above to use Razorpay.");
  else if (p.key_mode === "test") notes.push("The saved keys are test keys, so real payments need live keys first.");
  else if (p.key_mode === "live") notes.push("The saved keys are live keys, so Razorpay test needs test keys instead.");
  if (!rights.canLive) notes.push("Only the owner turns on real payments.");
  return notes;
}

/** What the store shows the shopper now. */
export function storeLine(engine: PaymentsEngine): string {
  return engine === "razorpay_live"
    ? "Shoppers pay for real. A change reaches the store within a minute."
    : "The store's checkout shows a Test payment mark, and these orders never count as money in. A change reaches the store within a minute.";
}
