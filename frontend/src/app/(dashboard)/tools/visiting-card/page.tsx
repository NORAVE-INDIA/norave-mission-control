import type { Metadata } from "next";

import { CardMaker } from "@/features/tools/components/card-maker";
import { ToolPage } from "@/features/tools/components/tool-page";

export const metadata: Metadata = { title: "Visiting card" };

export default function VisitingCardPage() {
  return <ToolPage title="Visiting card" description="The team's card defaults, with your name. Make it yours, preview and download."><CardMaker /></ToolPage>;
}
