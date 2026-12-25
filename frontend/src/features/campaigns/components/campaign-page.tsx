"use client";

import { Camera, Flag, Link2, Mail, PenLine, Trash2, Users, type LucideIcon } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { EmptyState } from "@/components/shared/empty-state";
import { PageHeader } from "@/components/shared/page-header";
import { TitleIcon } from "@/components/shared/title-icon";
import { Button, buttonVariants } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { SaveBar } from "@/features/catalog/components/save-bar";
import { useUnsavedGuard } from "@/features/catalog/lib/unsaved-guard";
import { ApiError, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { type Campaign, STATE_LABEL, datesText, useCampaign, useDeleteCampaign } from "../api/campaigns";
import { CampaignEmails } from "./campaign-emails";
import { CampaignFields, NO_EDIT, useCampaignDraft } from "./campaign-form";
import { CampaignLinks } from "./campaign-links";
import { CampaignPeople } from "./campaign-people";
import { CampaignPrompt } from "./campaign-prompt";

const BUTTON = "h-11 px-4 sm:h-9";
const COLUMNS = "grid gap-10 xl:grid-cols-2 xl:items-start";
const STALE = "Someone changed this campaign since it opened. Reload the page to see theirs.";

/** "From 8 Dec 2026" reads "from 8 Dec 2026" after a comma; month names keep their capital. */
function lowerFirst(s: string): string {
  return s.charAt(0).toLowerCase() + s.slice(1);
}

function BackLink() {
  return (
    <Link href="/campaigns" className="mb-3 inline-flex min-h-11 items-center text-xs text-muted-foreground underline-offset-4 hover:underline sm:min-h-0">
      Back to the campaigns
    </Link>
  );
}

/** A part of the page with its heading and a line on what it is for. */
function Part({ id, icon, title, hint, children }: { id: string; icon: LucideIcon; title: string; hint: string; children: React.ReactNode }) {
  return (
    <section aria-labelledby={id} className="flex flex-col gap-4">
      <div className="flex flex-col gap-1 border-b border-border pb-2">
        <h2 id={id} className="flex items-center gap-2 font-display text-lg text-foreground">
          <TitleIcon icon={icon} />
          {title}
        </h2>
        <p className="text-xs text-muted-foreground">{hint}</p>
      </div>
      {children}
    </section>
  );
}

/** Loading look of the page: the heading, then the details beside the people and emails. */
export function CampaignPageSkeleton() {
  return (
    <div aria-busy aria-label="Loading the campaign">
      <Skeleton className="mb-3 h-3 w-32" />
      <div className="mb-8 grid gap-2">
        <Skeleton className="h-9 w-64 max-w-full" />
        <Skeleton className="h-4 w-48" />
      </div>
      <div className={COLUMNS}>
        {[0, 1].map((col) => (
          <div key={col} className="grid gap-5">
            {Array.from({ length: 4 }, (_, i) => (
              <div key={i} className="grid gap-2">
                <Skeleton className="h-3 w-24" />
                <Skeleton className={cn("h-9", skeletonWidth(i + col * 2))} />
              </div>
            ))}
          </div>
        ))}
      </div>
    </div>
  );
}

/** One campaign on its own page: its details and photo prompt beside its people and emails. */
export function CampaignEditor({ campaign }: { campaign: Campaign }) {
  const router = useRouter();
  const { can } = useSession();
  const editable = can("campaigns.edit") && campaign.can_edit;
  const form = useCampaignDraft(campaign);
  const { save, fields, stale, dirty } = form;
  const remove = useDeleteCampaign();
  const [deleting, setDeleting] = useState(false);
  const guard = useUnsavedGuard(editable && dirty);
  const locked = !editable || save.isPending || remove.isPending;
  const problem = !save.error ? null : stale ? STALE : Object.keys(fields).length > 0 ? "Some fields need a look. They are marked above." : errorMessage(save.error);
  const deleteStale = remove.error instanceof ApiError && remove.error.code === "STALE_VERSION";

  return (
    <>
      <BackLink />
      <PageHeader
        title={campaign.title}
        description={`${STATE_LABEL[campaign.state]}, ${lowerFirst(datesText(campaign))}`}
        action={
          editable ? (
            <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
              {/* Leaving with unsaved changes steps back through the guard's history entry, so a delete waits for them. */}
              {dirty ? <span id="campaign-delete-note" className="text-xs text-muted-foreground">Save or discard your changes to delete it.</span> : null}
              <Button type="button" variant="outline" className={cn(BUTTON, "gap-2")} disabled={locked || dirty} aria-describedby={dirty ? "campaign-delete-note" : undefined} onClick={() => setDeleting(true)}>
                <Trash2 aria-hidden strokeWidth={1.5} />
                Delete
              </Button>
            </span>
          ) : null
        }
      />
      {!editable ? <p className="mb-6 text-sm text-muted-foreground">{NO_EDIT}</p> : null}
      <div className={COLUMNS}>
        <div className="flex flex-col gap-10">
          <Part id="campaign-details" icon={PenLine} title="Details" hint="Its thumbnail, words, days and pieces, ready for emails and posts.">
            <CampaignFields form={form} savedThumbUrl={campaign.thumb_url ?? null} savedDiscount={campaign.discount} locked={locked} editable={editable} />
          </Part>
          <Part id="campaign-photo" icon={Camera} title="Photo prompt" hint="A prompt for an image tool, written from this campaign.">
            <CampaignPrompt campaign={campaign} version={form.version} editable={editable} dirty={dirty} onSaved={(c) => form.moveVersion(c.version)} />
          </Part>
        </div>
        <div className="flex flex-col gap-10">
          <Part id="campaign-people" icon={Users} title="People" hint="Who this campaign is for.">
            <CampaignPeople campaignId={campaign.id} />
          </Part>
          <Part id="campaign-emails" icon={Mail} title="Emails" hint="Sent by the store to people who said yes to offers.">
            <CampaignEmails campaignId={campaign.id} />
          </Part>
          <Part id="campaign-links" icon={Link2} title="Links" hint="A store link to share, so its visits and orders count on this campaign.">
            <CampaignLinks campaign={campaign} />
          </Part>
        </div>
      </div>
      {editable ? (
        <SaveBar dirty={dirty} saving={save.isPending} problem={problem} onSave={() => form.submit()} onDiscard={form.discard} leaving={guard.leaving} onStay={guard.stay} onLeave={guard.leave} />
      ) : null}
      <ConfirmDialog
        open={deleting}
        onOpenChange={(o) => {
          if (remove.isPending) return;
          if (!o) remove.reset();
          setDeleting(o);
        }}
        title={`Delete ${campaign.title}?`}
        description="It leaves the campaigns and its code is free again. Its picture and pieces stay in the media library and catalog."
        confirmLabel="Delete campaign"
        pendingLabel="Deleting"
        pending={remove.isPending}
        destructive
        error={remove.error ? (deleteStale ? "Someone changed this campaign since it opened. Reload the page first." : errorMessage(remove.error)) : null}
        onConfirm={() => remove.mutate({ id: campaign.id, version: form.version }, { onSuccess: () => { setDeleting(false); router.replace("/campaigns"); } })}
      />
    </>
  );
}

/** Loads one campaign and shows its page, or a calm message when it is gone or did not load. */
export function CampaignPage({ id }: { id: string }) {
  const one = useCampaign(id);
  if (one.isPending) return <CampaignPageSkeleton />;
  if (one.isError) {
    const missing = one.error instanceof ApiError && one.error.status === 404;
    return (
      <>
        {missing ? null : <BackLink />}
        <div className="border border-border">
          <EmptyState
            icon={Flag}
            title={missing ? "That campaign was not found" : "The campaign did not load"}
            text={missing ? "It may have been deleted, or the link is wrong." : errorMessage(one.error)}
            action={
              missing ? (
                <Link href="/campaigns" className={cn(buttonVariants({ variant: "outline" }), BUTTON)}>
                  Back to the campaigns
                </Link>
              ) : (
                <Button type="button" variant="outline" className={BUTTON} onClick={() => void one.refetch()}>
                  Try again
                </Button>
              )
            }
          />
        </div>
      </>
    );
  }
  return <CampaignEditor key={one.data.id} campaign={one.data} />;
}
