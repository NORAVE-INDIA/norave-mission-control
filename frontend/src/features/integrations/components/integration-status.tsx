import { Check, Clock, Minus, TriangleAlert } from "lucide-react";

import { Badge } from "@/components/ui/badge";

import type { Integration } from "../api/schemas";
import { integrationState, stateLabel, type IntegrationState } from "../lib/state";

const LOOK: Record<IntegrationState, { variant: "outline" | "secondary" | "destructive" | "ghost"; icon: typeof Check }> = {
  connected: { variant: "outline", icon: Check },
  not_set_up: { variant: "secondary", icon: Minus },
  test_failed: { variant: "destructive", icon: TriangleAlert },
  untested: { variant: "secondary", icon: Minus },
  later: { variant: "ghost", icon: Clock },
};

/** The status of an integration in words and an icon, so colour is never the only signal. */
export function IntegrationStatusBadge({ integration }: { integration: Integration }) {
  const state = integrationState(integration);
  const { variant, icon: Icon } = LOOK[state];
  return (
    <Badge variant={variant} data-state={state} className={state === "later" ? "text-muted-foreground" : undefined}>
      <Icon aria-hidden strokeWidth={1.75} />
      {stateLabel(state, integration.available_in_step)}
    </Badge>
  );
}
