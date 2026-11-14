"use client";

import { useCallback } from "react";

import { useSaveDraft } from "@/features/site/api/hooks";

import { toPagesBody, type PagesValues } from "../lib/pages-form";

type SaveOptions = Parameters<ReturnType<typeof useSaveDraft>["mutate"]>[1];

/**
 * Saves the whole pages document into the site draft, under the revision the person was looking at. It is the
 * site's own draft save, so the draft, history, publish and the stale revision answer all work as they do there.
 */
export function usePagesSave() {
  const { mutate, isPending } = useSaveDraft();
  const save = useCallback((values: PagesValues, revision: number | null, options?: SaveOptions) => mutate({ revision, pages: toPagesBody(values) }, options), [mutate]);
  return { save, isPending };
}
