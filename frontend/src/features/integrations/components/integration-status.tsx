import { Check, CircleDashed, CircleUserRound, Clock, CreditCard, Mail, MapPin, Minus, Package, Plug, SearchCheck, Send, ShieldCheck, Sparkles, TriangleAlert, Truck, type LucideIcon } from "lucide-react";

import { StateMark, type Tone } from "@/components/shared/state-mark";

import type { Integration } from "../api/schemas";
import { integrationState, stateLabel, type IntegrationState } from "../lib/state";

// Connected is good, a failed test is a problem, not tested yet waits on a test, the rest are quiet (E10e).
const LOOK: Record<IntegrationState, { tone: Tone; icon: LucideIcon }> = {
  connected: { tone: "good", icon: Check },
  not_set_up: { tone: "off", icon: Minus },
  test_failed: { tone: "bad", icon: TriangleAlert },
  untested: { tone: "wait", icon: CircleDashed },
  later: { tone: "off", icon: Clock },
};

// What each service does, as its card's icon, so the cards are told apart without reading their names.
const SERVICE_ICONS: Record<string, LucideIcon> = {
  turnstile: ShieldCheck,
  google_signin: CircleUserRound,
  razorpay: CreditCard,
  shiprocket: Truck,
  resend: Send,
  gmail: Mail,
  amazon: Package,
  groq: Sparkles,
  google_places: MapPin,
  google_search: SearchCheck,
};

/** The icon for a service's card; a new one gets the plug. */
export function serviceIcon(key: string): LucideIcon {
  return SERVICE_ICONS[key] ?? Plug;
}

/** The status of an integration in words and an icon, so colour is never the only signal. */
export function IntegrationStatusBadge({ integration }: { integration: Integration }) {
  const state = integrationState(integration);
  return (
    <StateMark icon={LOOK[state].icon} tone={LOOK[state].tone}>
      {stateLabel(state, integration.available_in_step)}
    </StateMark>
  );
}
