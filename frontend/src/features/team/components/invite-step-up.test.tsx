import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { StepUpProvider } from "@/features/auth/components/step-up-provider";
import { markCodeAccepted } from "@/features/auth/lib/code-clock";

import { useRenewInvite } from "../api/hooks";
import type { InviteLink } from "../api/schemas";
import { InviteLinkDialog } from "./invite-link-dialog";
import { InviteMemberDialog } from "./invite-member-dialog";

const member = { id: "m1", full_name: "Mona Lisa", email: "mona@norave.in", role: "viewer", status: "invited", two_factor: false, last_login_at: null, created_at: "2026-11-12T00:00:00Z" };
const link = { invite_url: "https://mc.test/invite/abc", expires_at: "2026-11-19T00:00:00Z" };

function json(status: number, body: unknown) {
  return Promise.resolve(new Response(JSON.stringify(body), { status }));
}
const stepUpNeeded = { error: { code: "STEP_UP_REQUIRED", message: "Confirm it is you." } };

function Harness({ inviteOpen }: { inviteOpen: boolean }) {
  const [shown, setShown] = useState<InviteLink | null>(null);
  const renew = useRenewInvite();
  return (
    <>
      <InviteMemberDialog open={inviteOpen} onOpenChange={() => undefined} actorRole="owner" onInvited={setShown} />
      <button type="button" onClick={() => renew.mutate("m1", { onSuccess: (o) => setShown({ ...o, full_name: "Mona Lisa" }) })}>
        Renew
      </button>
      <InviteLinkDialog link={shown} onClose={() => setShown(null)} />
    </>
  );
}

function setup(fetchMock: ReturnType<typeof vi.fn>, inviteOpen = true) {
  vi.stubGlobal("fetch", fetchMock);
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false } } })}>
      <StepUpProvider>
        <Harness inviteOpen={inviteOpen} />
      </StepUpProvider>
    </QueryClientProvider>,
  );
  return userEvent.setup();
}

afterEach(() => {
  vi.unstubAllGlobals();
  sessionStorage.clear();
});

describe("invite and renew ask for a fresh code", () => {
  it("keeps what was typed, retries after the code and then shows the link", async () => {
    let invites = 0;
    const fetchMock = vi.fn((url: string, init?: RequestInit) => {
      void init;
      if (url.endsWith("/v1/auth/step-up")) return json(200, { step_up_until: "2026-11-12T01:00:00Z" });
      invites++;
      return invites === 1 ? json(403, stepUpNeeded) : json(201, { member, ...link });
    });
    const user = setup(fetchMock);
    await user.type(screen.getByLabelText("Full name"), "Mona Lisa");
    await user.type(screen.getByLabelText("Email"), "mona@norave.in");
    await user.click(screen.getByRole("button", { name: "Create invite" }));

    await screen.findByText("Confirm it is you");
    await user.click(screen.getByLabelText("Authentication code, digit 1 of 6"));
    await user.keyboard("123456");

    expect(await screen.findByText("Invite link for Mona Lisa")).toBeInTheDocument();
    expect(invites).toBe(2);
    const sent = fetchMock.mock.calls.filter(([u]) => String(u).endsWith("/v1/team/invites")).map(([, init]) => JSON.parse((init as RequestInit).body as string));
    expect(sent[1]).toEqual(sent[0]);
    expect(sent[0]).toMatchObject({ full_name: "Mona Lisa", email: "mona@norave.in" });
    expect(screen.getByDisplayValue(link.invite_url)).toBeInTheDocument();
  });

  it("keeps the form filled when the code is cancelled", async () => {
    const fetchMock = vi.fn(() => json(403, stepUpNeeded));
    const user = setup(fetchMock);
    await user.type(screen.getByLabelText("Full name"), "Mona Lisa");
    await user.type(screen.getByLabelText("Email"), "mona@norave.in");
    await user.click(screen.getByRole("button", { name: "Create invite" }));
    await screen.findByText("Confirm it is you");
    const cancels = screen.getAllByRole("button", { name: "Cancel" });
    await user.click(cancels[cancels.length - 1]);
    await waitFor(() => expect(screen.queryByText("Confirm it is you")).not.toBeInTheDocument());
    expect(screen.getByLabelText("Full name")).toHaveValue("Mona Lisa");
    expect(screen.getByLabelText("Email")).toHaveValue("mona@norave.in");
  });

  it("shows the renewed link after the code", async () => {
    let renewals = 0;
    const fetchMock = vi.fn((url: string) => {
      if (url.endsWith("/v1/auth/step-up")) return json(200, { step_up_until: "2026-11-12T01:00:00Z" });
      renewals++;
      return renewals === 1 ? json(403, stepUpNeeded) : json(200, link);
    });
    const user = setup(fetchMock, false);
    await user.click(screen.getByRole("button", { name: "Renew" }));
    await screen.findByText("Confirm it is you");
    await user.click(screen.getByLabelText("Authentication code, digit 1 of 6"));
    await user.keyboard("123456");
    expect(await screen.findByText("Invite link for Mona Lisa")).toBeInTheDocument();
    expect(renewals).toBe(2);
  });

  it("tells the person to wait for the next code right after signing in", async () => {
    markCodeAccepted();
    const fetchMock = vi.fn((url: string) =>
      url.endsWith("/v1/auth/step-up") ? json(401, { error: { code: "INVALID_CODE", message: "That code is not right." } }) : json(403, stepUpNeeded),
    );
    const user = setup(fetchMock, false);
    await user.click(screen.getByRole("button", { name: "Renew" }));
    await screen.findByText("Confirm it is you");
    await user.click(screen.getByLabelText("Authentication code, digit 1 of 6"));
    await user.keyboard("123456");
    expect(await screen.findByText("Codes work once. Wait for the next code in your app.")).toBeInTheDocument();
  });
});
