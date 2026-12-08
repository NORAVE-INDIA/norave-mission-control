"use client";

import { useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { DownloadMenu } from "@/components/shared/download-menu";
import { FormField } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { PxSelect } from "@/components/shared/px-select";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api/client";
import { formatDay } from "@/lib/format";

import { useDownloadPeople } from "../api/emails";
import { NO_MANAGE, addedText, type PeopleGroup, peopleText, useAddList, useAudience, usePeopleSources, useRemoveGroup } from "../api/people";
import { PeopleFileDialog } from "./people-file-dialog";
import { PeopleListDialog } from "./people-list-dialog";

type Open = null | "lists" | "file" | "who";

function groupName(g: Pick<PeopleGroup, "source" | "label">): string {
  return g.source === "file" ? `File: ${g.label}` : g.label;
}

/** The counts of a group or the whole campaign, in words. */
function countsText(total: number, withEmail: number, phoneOnly: number): string {
  const parts = [`${withEmail.toLocaleString("en-IN")} with an email`];
  if (phoneOnly) parts.push(`${phoneOnly.toLocaleString("en-IN")} with a number only`);
  return `${peopleText(total)}: ${parts.join(", ")}`;
}

export function CampaignPeopleSkeleton() {
  return (
    <div aria-hidden className="flex flex-col gap-3">
      {[0, 1, 2].map((i) => (
        <Skeleton key={i} className={`h-4 ${skeletonWidth(i)}`} />
      ))}
      <Skeleton className="h-11 w-44 sm:h-9" />
    </div>
  );
}

/**
 * Who a saved campaign is for (15c): the counts by group for everyone who sees campaigns; owners and admins add people
 * from our lists or a file, take a group off and see who is on it.
 */
export function CampaignPeople({ campaignId }: { campaignId: string }) {
  const audience = useAudience(campaignId);
  const remove = useRemoveGroup(campaignId);
  const download = useDownloadPeople(campaignId);
  const [open, setOpen] = useState<Open>(null);
  const [removing, setRemoving] = useState<PeopleGroup | null>(null);
  const [done, setDone] = useState("");

  if (audience.isPending) return <CampaignPeopleSkeleton />;
  if (audience.isError) {
    return (
      <div className="flex flex-wrap items-center gap-2">
        <p role="alert" className="text-sm text-danger">
          {errorMessage(audience.error)}
        </p>
        <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={() => void audience.refetch()}>
          Try again
        </Button>
      </div>
    );
  }
  const a = audience.data;
  const show = (o: Open) => {
    setDone("");
    setOpen(o);
  };

  return (
    <div className="flex flex-col gap-3">
      <p className="text-sm">
        {a.total === 0 ? "Nobody yet." : `${countsText(a.total, a.with_email, a.phone_only)}.`}
        {a.norave_people ? ` ${a.norave_people.toLocaleString("en-IN")} shop with NORAVÉ.` : ""}
      </p>
      {a.groups.length ? (
        <ul className="divide-y divide-border border border-border">
          {a.groups.map((g) => (
            <li key={`${g.source}:${g.ref}`} className="flex items-center justify-between gap-3 px-3 py-2">
              <div className="min-w-0">
                <p className="truncate text-sm font-medium">{groupName(g)}</p>
                <p className="text-xs text-muted-foreground">
                  {countsText(g.people, g.with_email, g.phone_only)}. Added {formatDay(g.last_added_at)}.
                </p>
              </div>
              {a.can_manage ? (
                <Button type="button" variant="ghost" className="h-11 shrink-0 px-3 sm:h-9" aria-label={`Remove ${groupName(g)}`} onClick={() => setRemoving(g)}>
                  Remove
                </Button>
              ) : null}
            </li>
          ))}
        </ul>
      ) : null}
      {a.can_manage ? (
        <div className="flex flex-wrap gap-2">
          <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={() => show("lists")}>
            Add from our lists
          </Button>
          <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={() => show("file")}>
            Add from a file
          </Button>
          {a.total ? (
            <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={() => show("who")}>
              See who is on it
            </Button>
          ) : null}
          {a.total ? <DownloadMenu label="Download" pending={download.isPending} onPick={(format) => download.mutate(format)} /> : null}
        </div>
      ) : (
        <p className="text-xs text-muted-foreground">{NO_MANAGE}</p>
      )}
      {download.error ? (
        <p role="alert" className="text-sm text-danger">
          {errorMessage(download.error)}
        </p>
      ) : null}
      {done ? (
        <p role="status" className="text-sm">
          {done}
        </p>
      ) : null}
      <p className="text-xs text-muted-foreground">Emails go only to people who said yes to them. Numbers are for WhatsApp, sent by hand: Download gives the list, after your code.</p>

      {a.can_manage ? (
        <>
          <AddListDialog campaignId={campaignId} open={open === "lists"} onOpenChange={(o) => setOpen(o ? "lists" : null)} onDone={setDone} />
          <PeopleFileDialog campaignId={campaignId} open={open === "file"} onOpenChange={(o) => setOpen(o ? "file" : null)} onDone={setDone} />
          <PeopleListDialog campaignId={campaignId} open={open === "who"} onOpenChange={(o) => setOpen(o ? "who" : null)} />
          <ConfirmDialog
            open={removing !== null}
            onOpenChange={(o) => {
              if (o || remove.isPending) return;
              remove.reset();
              setRemoving(null);
            }}
            title={removing ? `Take ${groupName(removing)} off this campaign?` : ""}
            description={removing ? `${peopleText(removing.people)} leave this campaign. Nobody is removed from our lists or from People.` : ""}
            confirmLabel="Remove"
            pendingLabel="Removing"
            pending={remove.isPending}
            destructive
            error={remove.error ? errorMessage(remove.error) : null}
            onConfirm={() =>
              removing &&
              remove.mutate(
                { source: removing.source, ref: removing.ref },
                {
                  onSuccess: () => {
                    setDone(`Took ${groupName(removing)} off.`);
                    setRemoving(null);
                  },
                },
              )
            }
          />
        </>
      ) : null}
    </div>
  );
}

/** Add the people of one of our lists: only those who said yes to it are on each list. */
function AddListDialog({ campaignId, open, onOpenChange, onDone }: { campaignId: string; open: boolean; onOpenChange: (o: boolean) => void; onDone: (text: string) => void }) {
  const sources = usePeopleSources(campaignId, open);
  const add = useAddList(campaignId);
  const [choice, setChoice] = useState("");
  const items = (sources.data?.items ?? []).map((s) => ({ value: `${s.kind}:${s.ref}`, label: s.label, description: peopleText(s.people) }));
  const chosen = sources.data?.items.find((s) => `${s.kind}:${s.ref}` === choice);

  const close = (o: boolean) => {
    if (add.isPending) return;
    if (!o) {
      setChoice("");
      add.reset();
    }
    onOpenChange(o);
  };

  return (
    <FormModal
      open={open}
      onOpenChange={close}
      title="Add from our lists"
      description="Only people who said yes to a list are on it. Anyone already on this campaign stays on it once."
      submitLabel="Add people"
      savingLabel="Adding"
      pending={add.isPending}
      submitDisabled={!chosen || chosen.people === 0}
      error={add.error ? errorMessage(add.error) : sources.error ? errorMessage(sources.error) : null}
      onSubmit={() =>
        chosen &&
        add.mutate(
          { kind: chosen.kind, ref: chosen.ref },
          {
            onSuccess: (r) => {
              onDone(addedText(r));
              close(false);
            },
          },
        )
      }
    >
      <FormField id="campaign-people-list" label="List" hint={chosen && chosen.people === 0 ? "Nobody is on this list yet." : undefined}>
        {sources.isPending ? (
          <Skeleton className="h-11 w-full sm:h-9" />
        ) : (
          <PxSelect id="campaign-people-list" value={choice} items={items} placeholder="Choose a list" onChange={setChoice} disabled={add.isPending} />
        )}
      </FormField>
    </FormModal>
  );
}
