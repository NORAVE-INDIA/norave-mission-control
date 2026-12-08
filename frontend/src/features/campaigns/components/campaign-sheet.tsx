"use client";

import { DetailSheet } from "@/components/shared/detail-sheet";
import { Button } from "@/components/ui/button";
import { errorMessage } from "@/lib/api/client";

import { CampaignFields, useCampaignDraft } from "./campaign-form";

/**
 * A new campaign (15b): its title, what it offers, a code for its links, its days, a 16:9 picture and its pieces.
 * Once made it opens on its own page, where its people, emails and photo prompt are added.
 */
export function CampaignSheet({ onOpenChange, onMade }: { onOpenChange: (open: boolean) => void; onMade: (id: string) => void }) {
  const form = useCampaignDraft(null);
  const { save, fields } = form;

  return (
    <DetailSheet
      open
      onOpenChange={(o) => !save.isPending && onOpenChange(o)}
      title="New campaign"
      description="A title, what it offers, its days and the pieces it is about."
      footer={
        <Button type="button" className="h-11 px-4 sm:h-9" disabled={save.isPending} onClick={() => form.submit((c) => onMade(c.id))}>
          {save.isPending ? "Saving" : "Make campaign"}
        </Button>
      }
    >
      <div className="grid gap-5 p-4 sm:p-5">
        <CampaignFields form={form} savedThumbUrl={null} locked={save.isPending} editable />
        {save.error && Object.keys(fields).length === 0 ? (
          <p role="alert" className="text-sm text-danger">
            {errorMessage(save.error)}
          </p>
        ) : null}
      </div>
    </DetailSheet>
  );
}
