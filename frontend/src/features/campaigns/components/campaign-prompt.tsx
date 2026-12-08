"use client";

import { Save, Sparkles } from "lucide-react";
import { useRef, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { CopyButton } from "@/components/shared/copy-button";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { ApiError, errorMessage } from "@/lib/api/client";

import { type Campaign, useSavePrompt, useWritePrompt } from "../api/campaigns";

const MAX_PROMPT = 4000;
const MAX_IDEA = 300;

type Props = {
  campaign: Campaign;
  /** The version the sheet last read or saved; a prompt saved over another version is refused. */
  version: number;
  editable: boolean;
  /** The sheet has changes not saved yet: the bot reads the saved campaign, so it waits. */
  dirty: boolean;
  onSaved: (saved: Campaign) => void;
};

/**
 * The photo prompt of a saved campaign (15b): the Campaign image bot writes a detailed, ultra realistic prompt with no
 * words in the picture, from the person's own idea when they type one, otherwise a new close shot of the pieces or a
 * face each time. A person may change it before copying it into an image tool.
 */
export function CampaignPrompt({ campaign, version, editable, dirty, onSaved }: Props) {
  const write = useWritePrompt();
  const save = useSavePrompt();
  const [idea, setIdea] = useState("");
  const [text, setText] = useState(campaign.image_prompt);
  const [saved, setSaved] = useState(campaign.image_prompt);
  const [asking, setAsking] = useState(false);
  const [problems, setProblems] = useState<string[]>([]);
  const busy = useRef(false);
  const pending = write.isPending || save.isPending;
  const failed = write.error ?? save.error;
  const stale = failed instanceof ApiError && failed.code === "STALE_VERSION";
  const fieldError = save.error instanceof ApiError ? save.error.fields?.image_prompt : undefined;
  const ideaError = write.error instanceof ApiError ? write.error.fields?.idea : undefined;

  const run = () => {
    if (busy.current) return;
    busy.current = true;
    setAsking(false);
    save.reset();
    write.mutate(
      { id: campaign.id, version, idea: idea.trim() },
      {
        onSuccess: (r) => {
          setText(r.campaign.image_prompt);
          setSaved(r.campaign.image_prompt);
          setProblems(r.problems);
          onSaved(r.campaign);
        },
        onSettled: () => {
          busy.current = false;
        },
      },
    );
  };
  const keep = () => {
    if (busy.current) return;
    busy.current = true;
    write.reset();
    save.mutate(
      { id: campaign.id, version, prompt: text },
      {
        onSuccess: (c) => {
          setText(c.image_prompt);
          setSaved(c.image_prompt);
          setProblems([]);
          onSaved(c);
        },
        onSettled: () => {
          busy.current = false;
        },
      },
    );
  };

  return (
    <div className="grid gap-2">
      {editable ? (
        <FormField id="campaign-idea" label="Your own idea" error={ideaError} hint="Leave it empty for a new close shot of the pieces or a face each time.">
          <Input
            {...fieldProps("campaign-idea", ideaError, true)}
            value={idea}
            maxLength={MAX_IDEA}
            disabled={pending}
            placeholder="For example: a girl blowing out the candles on a cake, close up"
            onChange={(e) => setIdea(e.target.value)}
            className="h-11 sm:h-9"
          />
        </FormField>
      ) : null}
      <label htmlFor="campaign-prompt" className={editable ? "mt-3 text-sm leading-none font-medium" : "text-sm leading-none font-medium"}>
        Prompt
      </label>
      <Textarea
        {...fieldProps("campaign-prompt", fieldError, true)}
        value={text}
        maxLength={MAX_PROMPT}
        rows={7}
        readOnly={!editable}
        disabled={pending}
        placeholder={editable ? "Write the image prompt, or type your own." : "No prompt yet."}
        onChange={(e) => setText(e.target.value)}
        className="min-h-40 text-sm"
      />
      <p id="campaign-prompt-hint" className="text-xs text-muted-foreground">
        {write.isPending
          ? "Writing the prompt. This can take up to a minute."
          : dirty && editable
            ? "Save the campaign first, so the prompt reads its newest words and pieces."
            : "Paste it into an image tool. It asks for a photo with no words in it, so the title and offer go on top later."}
      </p>
      {fieldError ? (
        <p id="campaign-prompt-error" role="alert" className="text-xs text-danger">
          {fieldError}
        </p>
      ) : null}
      <div className="flex flex-wrap items-center gap-2">
        {editable ? (
          <>
            <Button type="button" variant="outline" className="h-11 gap-2 px-3 sm:h-9" disabled={pending || dirty} onClick={() => (saved.trim() ? setAsking(true) : run())}>
              <Sparkles aria-hidden strokeWidth={1.5} />
              {write.isPending ? "Writing" : saved.trim() ? "Write it again" : "Write the image prompt"}
            </Button>
            <Button type="button" variant="outline" className="h-11 gap-2 px-3 sm:h-9" disabled={pending || text.trim() === saved.trim()} onClick={keep}>
              <Save aria-hidden strokeWidth={1.5} />
              {save.isPending ? "Saving" : "Save prompt"}
            </Button>
          </>
        ) : null}
        {text.trim() ? <CopyButton value={text.trim()} label="Copy prompt" /> : null}
      </div>
      {problems.length ? (
        <div role="status" className="grid gap-1 border border-border p-3 text-xs text-muted-foreground">
          <p className="text-foreground">Read it once before using it:</p>
          <ul className="list-disc pl-4">
            {problems.map((p) => (
              <li key={p}>{p}</li>
            ))}
          </ul>
        </div>
      ) : null}
      {failed && !fieldError && !ideaError ? (
        <p role="alert" className="text-sm text-danger">
          {stale ? "Someone changed this campaign since it opened. Reload the page to see theirs." : errorMessage(failed)}
        </p>
      ) : null}
      <ConfirmDialog
        open={asking}
        onOpenChange={setAsking}
        title="Write the prompt again?"
        description="The prompt there now is replaced with a new one. Copy it first if you want to keep it."
        confirmLabel="Write again"
        pendingLabel="Writing"
        pending={write.isPending}
        onConfirm={run}
      />
    </div>
  );
}
