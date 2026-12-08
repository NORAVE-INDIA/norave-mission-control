export const authKeys = {
  all: ["auth"] as const,
  session: () => [...authKeys.all, "session"] as const,
  invites: () => [...authKeys.all, "invite"] as const,
  invite: (token: string) => [...authKeys.invites(), token] as const,
  reset: (token: string) => [...authKeys.all, "reset", token] as const,
  config: () => [...authKeys.all, "config"] as const,
  devices: () => [...authKeys.all, "sessions"] as const,
  passkeys: () => [...authKeys.all, "passkeys"] as const,
};
