import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { apiGet, apiSend } from "@/lib/api/client";

import { campaignKeys } from "./campaigns";

/**
 * Who a campaign is for (15c): people from our lists (kept as a link to the shopper) and from a file. Everyone who sees
 * campaigns sees the counts; owners and admins add people and see who they are, with the email and number partly hidden.
 */
export const NO_MANAGE = "Only owners and admins add people and see who they are.";

/** The largest file the server reads, inside the 1 MB request limit (MaxFileBytes in the campaigns package). */
export const MAX_FILE_BYTES = 1024 * 1024 - 64 * 1024;

const groupSchema = z.object({
  source: z.string(),
  ref: z.string(),
  label: z.string(),
  people: z.number(),
  with_email: z.number(),
  phone_only: z.number(),
  norave_people: z.number(),
  last_added_at: z.string(),
});
export type PeopleGroup = z.infer<typeof groupSchema>;

export const audienceSchema = z.object({
  total: z.number(),
  with_email: z.number(),
  phone_only: z.number(),
  norave_people: z.number(),
  groups: z.array(groupSchema),
  can_manage: z.boolean(),
});
export type Audience = z.infer<typeof audienceSchema>;

const personSchema = z.object({
  id: z.string(),
  name: z.string(),
  email: z.string(),
  phone: z.string(),
  norave_person: z.boolean(),
  customer_id: z.string(),
  source: z.string(),
  source_label: z.string(),
  added_at: z.string(),
});
export type CampaignPerson = z.infer<typeof personSchema>;

const pageSchema = z.object({ items: z.array(personSchema), total: z.number(), page: z.number(), page_size: z.number() });

const sourceSchema = z.object({ kind: z.string(), ref: z.string(), label: z.string(), people: z.number() });
export type PeopleSource = z.infer<typeof sourceSchema>;
const sourcesSchema = z.object({ items: z.array(sourceSchema) });

export const previewSchema = z.object({
  file_name: z.string(),
  rows: z.number(),
  found: z.number(),
  with_email: z.number(),
  phone_only: z.number(),
  joined: z.number(),
  norave_people: z.number(),
  already: z.number(),
  new: z.number(),
  unread_total: z.number(),
  unread: z.array(z.object({ line: z.number(), text: z.string() })),
});
export type FilePreview = z.infer<typeof previewSchema>;

const addedSchema = z.object({ added: z.number(), already: z.number(), audience: audienceSchema });
export type Added = z.infer<typeof addedSchema>;

/** Under the campaign's own key, so deleting the campaign drops them too. */
export const peopleKeys = {
  all: (id: string) => [...campaignKeys.detail(id), "people"] as const,
  summary: (id: string) => [...peopleKeys.all(id), "summary"] as const,
  lists: (id: string) => [...peopleKeys.all(id), "list"] as const,
  list: (id: string, q: string, page: number) => [...peopleKeys.lists(id), q, page] as const,
  sources: (id: string) => [...peopleKeys.all(id), "sources"] as const,
};

const enc = encodeURIComponent;
const base = (id: string) => `/v1/campaigns/${enc(id)}/people`;

export function useAudience(id: string) {
  return useQuery({ queryKey: peopleKeys.summary(id), queryFn: ({ signal }) => apiGet(`${base(id)}/summary`, audienceSchema, signal) });
}

export function useCampaignPeople(id: string, q: string, page: number, enabled: boolean) {
  return useQuery({
    queryKey: peopleKeys.list(id, q, page),
    queryFn: ({ signal }) => apiGet(`${base(id)}?page=${page}${q ? `&q=${enc(q)}` : ""}`, pageSchema, signal),
    placeholderData: (previous) => previous,
    enabled,
  });
}

export function usePeopleSources(id: string, enabled: boolean) {
  return useQuery({ queryKey: peopleKeys.sources(id), queryFn: ({ signal }) => apiGet(`${base(id)}/sources`, sourcesSchema, signal), enabled });
}

/** After any change: the new counts come back with it; this list and every campaign's list of sources are read again. */
function useChanged(id: string) {
  const qc = useQueryClient();
  return (audience: Audience) => {
    qc.setQueryData(peopleKeys.summary(id), audience);
    void qc.invalidateQueries({ queryKey: peopleKeys.lists(id) });
    void qc.invalidateQueries({ queryKey: campaignKeys.details(), predicate: (q) => q.queryKey.at(-1) === "sources" });
  };
}

export function useAddList(id: string) {
  const changed = useChanged(id);
  return useMutation({
    mutationFn: (body: { kind: string; ref: string }) => apiSend("POST", `${base(id)}/lists`, body, addedSchema, { timeoutMs: 35_000 }),
    onSuccess: (r) => changed(r.audience),
  });
}

function fileForm(file: File) {
  const form = new FormData();
  form.append("file", file, file.name);
  return form;
}

/** Reads the file and says what it would add; nothing is saved. */
export function usePreviewFile(id: string) {
  return useMutation({ mutationFn: (file: File) => apiSend("POST", `${base(id)}/file/preview`, fileForm(file), previewSchema, { timeoutMs: 35_000 }) });
}

export function useImportFile(id: string) {
  const changed = useChanged(id);
  return useMutation({
    mutationFn: (file: File) => apiSend("POST", `${base(id)}/file`, fileForm(file), addedSchema, { timeoutMs: 35_000 }),
    onSuccess: (r) => changed(r.audience),
  });
}

export function useRemoveGroup(id: string) {
  const changed = useChanged(id);
  return useMutation({
    mutationFn: (g: { source: string; ref: string }) => apiSend("DELETE", `${base(id)}?source=${enc(g.source)}&ref=${enc(g.ref)}`, undefined, audienceSchema),
    onSuccess: changed,
  });
}

export function useRemovePerson(id: string) {
  const changed = useChanged(id);
  return useMutation({
    mutationFn: (personId: string) => apiSend("DELETE", `${base(id)}/${enc(personId)}`, undefined, audienceSchema),
    onSuccess: changed,
  });
}

/** "1 person", "1,200 people". */
export function peopleText(n: number): string {
  return n === 1 ? "1 person" : `${n.toLocaleString("en-IN")} people`;
}

/** What an addition did, in a line: "Added 12 people. 3 were on it already." */
export function addedText(r: Pick<Added, "added" | "already">): string {
  if (r.added === 0) return r.already ? "Everyone there is on this campaign already." : "Nobody new to add.";
  return `Added ${peopleText(r.added)}.${r.already ? ` ${r.already.toLocaleString("en-IN")} ${r.already === 1 ? "was" : "were"} on it already.` : ""}`;
}
