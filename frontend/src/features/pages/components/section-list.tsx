"use client";

import { SortableList } from "@/components/shared/sortable-list";

import { byIds, storyReelIds, type PageErrors, type SectionValue } from "../lib/pages-form";
import { sectionLabel } from "../lib/sections";
import { SectionCard } from "./section-card";

type Props = {
  sections: readonly SectionValue[];
  errors: PageErrors;
  disabled: boolean;
  pending: boolean;
  /** The id of the section just added, which opens at once. */
  justAdded: string | null;
  /** The home page: its top sections may play as the new store's story reel, and say so. */
  home?: boolean;
  onChange: (sections: SectionValue[]) => void;
};

/** The sections of a page in order, with Move up and Move down on each (the focus stays on the button pressed), and a drag handle while there are fewer than 10. */
export function SectionList({ sections, errors, disabled, pending, justAdded, home = false, onChange }: Props) {
  const reel = home ? storyReelIds(sections) : null;
  const edit = (id: string, patch: Partial<SectionValue>) => onChange(sections.map((s) => (s.id === id ? { ...s, ...patch } : s)));
  const remove = (id: string) => onChange(sections.filter((s) => s.id !== id));
  return (
    <SortableList
      items={sections}
      getId={(s) => s.id}
      getLabel={(s) => `${sectionLabel(s.type)} section ${sections.indexOf(s) + 1}`}
      onReorder={(ids) => onChange(byIds(sections, ids))}
      label="Sections of the page"
      layout="stacked"
      readOnly={disabled}
      draggable
      pending={pending}
      className="border-0"
      renderItem={(s, i) => <SectionCard section={s} index={i} errors={errors} disabled={disabled} pending={pending} startOpen={s.id === justAdded} inReel={reel?.has(s.id) ?? false} onChange={edit} onRemove={remove} />}
    />
  );
}
