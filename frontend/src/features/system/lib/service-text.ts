// Words for the Services card on System (Phase 13a2). No React.

import { formatStamp } from "@/lib/format";

import type { ServiceRow } from "../api/services";

export const STATE_WORDS: Record<ServiceRow["state"], string> = {
  ok: "Working",
  problem: "Needs a look",
  not_set_up: "Not set up",
  unknown: "Not known yet",
};

/** The fact behind a service's state, in one plain sentence. */
export function serviceText(s: ServiceRow): string {
  const when = formatStamp(s.at);
  switch (s.what) {
    case "sent":
      return `The last change reached the store ${when}.`;
    case "retrying":
      return `The store did not answer, so ${s.count === 1 ? "1 change is" : `${s.count} changes are`} tried again every 30 minutes.`;
    case "none_sent":
      return "No change has been sent yet.";
    case "uploaded":
      return `The last upload finished ${when}.`;
    case "no_uploads":
      return "Set up. Nothing uploaded yet.";
    case "read":
      return `Payouts were last read ${when}.`;
    case "not_answering":
      return `Razorpay did not answer when last tried, ${when}.`;
    case "not_read":
      return "Keys saved. Payouts not read yet.";
    case "job_failed":
      return `Reading payouts did not finish, ${when}. See Jobs below.`;
    case "tested_ok":
      return `The last test passed, ${when}.`;
    case "tested_long_ago":
      return `The last test passed ${when}. Test it again to be sure it still works.`;
    case "tested_failed":
      return `The last test failed, ${when}.`;
    case "untested":
      return "Saved, not tested yet.";
    case "not_set_up":
      return "Its keys are not saved yet.";
    default:
      return "No details yet.";
  }
}
