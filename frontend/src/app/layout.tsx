import type { Metadata, Viewport } from "next";
import { Cormorant_Garamond, Gelasio, Inter } from "next/font/google";

import { InlineScript } from "@/components/shared/inline-script";
import { themeScript } from "@/lib/theme/theme";

import { Providers } from "./providers";
import "./globals.css";
import "@/styles/brand.css";

// All of Gelasio's weights and its italic, as on the store, where it can be picked for headlines.
const gelasio = Gelasio({ variable: "--font-gelasio", subsets: ["latin", "latin-ext"], weight: ["400", "500", "600", "700"], style: ["normal", "italic"], display: "swap" });
const inter = Inter({ variable: "--font-inter", subsets: ["latin", "latin-ext"], display: "swap" });
// Luxury display serif for headlines and banners (class "font-luxe" in styles/brand.css). The wordmark keeps Gelasio.
const cormorant = Cormorant_Garamond({ variable: "--font-cormorant", subsets: ["latin", "latin-ext"], weight: ["300", "400", "500"], style: ["normal", "italic"], display: "swap" });

export const metadata: Metadata = {
  title: { default: "Mission Control", template: "%s · Mission Control" },
  description: "NORAVÉ Mission Control",
  robots: { index: false, follow: false },
};

export const viewport: Viewport = {
  width: "device-width",
  initialScale: 1,
  themeColor: [
    { media: "(prefers-color-scheme: light)", color: "#ffffff" },
    { media: "(prefers-color-scheme: dark)", color: "#0a0a0a" },
  ],
};

export default function RootLayout({ children }: LayoutProps<"/">) {
  return (
    <html lang="en-IN" suppressHydrationWarning className={`${gelasio.variable} ${inter.variable} ${cormorant.variable}`}>
      <head>
        <InlineScript html={themeScript} />
      </head>
      <body className="min-h-dvh text-[0.9375rem]" suppressHydrationWarning>
        <Providers>{children}</Providers>
      </body>
    </html>
  );
}
