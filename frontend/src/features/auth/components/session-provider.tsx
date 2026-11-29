"use client";

import { useQuery } from "@tanstack/react-query";
import { createContext, useContext, useEffect, useMemo } from "react";

import { Button } from "@/components/ui/button";
import { ApiError, errorMessage, redirectToLogin } from "@/lib/api/client";

import { sessionQueryFn } from "../api/hooks";
import { authKeys } from "../api/keys";
import type { Permission, SessionBody } from "../api/schemas";
import { ShellSkeleton } from "./shell-skeleton";
import { StepUpProvider } from "./step-up-provider";

type SessionValue = {
  session: SessionBody;
  can: (permission: Permission) => boolean;
};

const SessionContext = createContext<SessionValue | null>(null);

/** The signed in person, their role and what it allows. Only usable under SessionProvider. */
export function useSession(): SessionValue {
  const value = useContext(SessionContext);
  if (!value) throw new Error("useSession must be used inside SessionProvider");
  return value;
}

/**
 * Checks who is signed in before showing any page. A 401 sends the person to
 * sign in, other failures show a calm message with a retry. The session is
 * checked again when the tab comes back, so an expired session is noticed.
 */
export function SessionProvider({ children }: { children: React.ReactNode }) {
  const { data, error, isPending, refetch, isFetching } = useQuery({
    queryKey: authKeys.session(),
    queryFn: sessionQueryFn,
    staleTime: 60_000,
    refetchOnWindowFocus: true,
    retry: (count, e) => !(e instanceof ApiError && e.status === 401) && count < 1,
  });

  const signedOut = error instanceof ApiError && error.status === 401;
  useEffect(() => {
    if (signedOut) redirectToLogin();
  }, [signedOut]);

  const value = useMemo<SessionValue | null>(() => {
    if (!data) return null;
    const granted = new Set(data.permissions);
    return { session: data, can: (p) => granted.has(p) };
  }, [data]);

  if (value) {
    return (
      <SessionContext.Provider value={value}>
        <StepUpProvider>{children}</StepUpProvider>
      </SessionContext.Provider>
    );
  }
  if (isPending || signedOut) return <ShellSkeleton />;
  return (
    <div className="mx-auto flex min-h-dvh max-w-md flex-col items-center justify-center gap-4 px-4 text-center">
      <h1 className="font-display text-2xl text-foreground">We could not check your sign in.</h1>
      <p className="text-sm text-muted-foreground">{errorMessage(error)}</p>
      <Button className="h-11 px-5" disabled={isFetching} onClick={() => void refetch()}>
        {isFetching ? "Trying" : "Try again"}
      </Button>
    </div>
  );
}
