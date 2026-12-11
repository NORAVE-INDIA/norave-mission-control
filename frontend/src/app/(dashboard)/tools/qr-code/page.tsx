import type { Metadata } from "next";

import { QrMaker } from "@/features/tools/components/qr-maker";
import { ToolPage } from "@/features/tools/components/tool-page";

export const metadata: Metadata = { title: "QR code" };

export default function QrCodePage() {
  return <ToolPage title="QR code"><QrMaker /></ToolPage>;
}
