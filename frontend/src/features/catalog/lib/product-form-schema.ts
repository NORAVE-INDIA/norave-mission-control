import { z } from "zod";

import { parseRupees } from "@/lib/money";
import { SEO_DESCRIPTION_MAX, SEO_TITLE_MAX } from "@/lib/seo";

import { ASIN_HELP, parseAsin } from "./asin";
import type { ProductFormValues } from "./product-form";

export const GST_RATES = [0, 3, 5, 12, 18, 28] as const;
export const DESCRIPTION_MAX = 5000;

const SLUG = /^[a-z0-9]+(-[a-z0-9]+)*$/;
const PREFIX = /^[A-Z0-9][A-Z0-9-]{1,19}$/;
const HSN = /^\d{4}(\d{2}(\d{2})?)?$/;
const PHONE = /^\+?[0-9 ]{8,20}$/;
const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const MONTH = /^(\d{4})-(\d{2})$/;

const rate = (v: string) => v === "" || (GST_RATES as readonly number[]).includes(Number(v));

/** The first month a pack may be dated and the last one: next month. */
function monthOk(v: string, now: Date): boolean {
  const m = MONTH.exec(v);
  if (!m) return false;
  const n = Number(m[1]) * 12 + Number(m[2]) - 1;
  return n >= 2000 * 12 && n <= now.getFullYear() * 12 + now.getMonth() + 1;
}

const pairs: Record<string, string> = { importer: "import", manufacturer: "manufacture", packer: "manufacture" };

/** The same limits the server holds, so most mistakes show before saving. The server still decides. */
export function productFormSchema(now: Date = new Date()) {
  return z
    .object({
      name: z.string().trim().min(1, "Give the product a name.").max(200, "Keep the name to 200 characters."),
      slug: z.string().trim().min(1, "A web address is needed.").max(120, "Keep it to 120 characters.").regex(SLUG, "Use lower case letters, numbers and single hyphens."),
      description: z.string().max(DESCRIPTION_MAX, `Keep the description to ${DESCRIPTION_MAX} characters.`),
      sku_prefix: z.string().trim().refine((v) => v === "" || PREFIX.test(v), "Use capital letters, numbers and hyphens, 2 to 20 characters, like NRV-HAT."),
      sub_brand_id: z.string(),
      seo_title: z.string().max(SEO_TITLE_MAX, `Keep the title to ${SEO_TITLE_MAX} characters.`),
      seo_description: z.string().max(SEO_DESCRIPTION_MAX, `Keep the description to ${SEO_DESCRIPTION_MAX} characters.`),
      hsn_code: z.string().trim().refine((v) => v === "" || HSN.test(v), "The HSN code is 4, 6 or 8 digits."),
      gst_rate_percent: z.string().refine(rate, "Pick one of 0, 3, 5, 12, 18 or 28 percent."),
      gst_over_rate_percent: z.string().refine(rate, "Pick one of 0, 3, 5, 12, 18 or 28 percent."),
      gst_band_limit: z.string().trim().refine((v) => v === "" || (parseRupees(v) ?? 0) > 0, "Enter the limit in rupees, like 2500."),
      amazon_asin: z.string().trim().refine((v) => v === "" || parseAsin(v) !== null, ASIN_HELP),
      country_of_origin: z.string().trim().min(2, "Say where it is made.").max(60, "Keep it to 60 characters."),
      sell_state: z.string(),
      maker_kind: z.string(),
      maker_name: z.string().max(150, "Keep the name to 150 characters."),
      maker_address: z.string().max(400, "Keep the address to 400 characters."),
      net_quantity_count: z.string().trim().refine((v) => v === "" || (/^\d+$/.test(v) && Number(v) >= 1 && Number(v) <= 1000), "Enter a whole number from 1 to 1000."),
      net_quantity_unit: z.string(),
      made_month: z.string().refine((v) => v === "" || monthOk(v, now), "Pick a month from January 2000 to next month."),
      made_kind: z.string(),
      care_name: z.string().max(100, "Keep the name to 100 characters."),
      care_phone: z.string().trim().refine((v) => v === "" || (PHONE.test(v) && v.replace(/\D/g, "").length >= 8 && v.replace(/\D/g, "").length <= 15), "Use digits and spaces, with an optional + at the start, 8 to 15 digits."),
      care_email: z.string().trim().max(254, "Keep the address to 254 characters.").refine((v) => v === "" || EMAIL.test(v), "Enter a valid email address."),
      size_chart_id: z.string(),
      fit_note: z.string().max(200, "Keep the fit note to 200 characters."),
      made_for: z.string(),
      pairs: z.string(),
    })
    .superRefine((v, ctx) => {
      const over = v.gst_over_rate_percent !== "";
      const limit = v.gst_band_limit.trim() !== "";
      if (over && !limit) ctx.addIssue({ code: "custom", path: ["gst_band_limit"], message: "Enter the limit, or clear the other rate." });
      if (limit && !over) ctx.addIssue({ code: "custom", path: ["gst_over_rate_percent"], message: "Pick the rate above the limit, or clear the limit." });
      if (over && v.gst_rate_percent === "") ctx.addIssue({ code: "custom", path: ["gst_rate_percent"], message: "Pick the rate up to the limit first." });
      const want = pairs[v.maker_kind];
      if (want && v.made_kind && want !== v.made_kind) ctx.addIssue({ code: "custom", path: ["made_kind"], message: "An importer pairs with import, a manufacturer or packer with manufacture." });
    }) satisfies z.ZodType<ProductFormValues, ProductFormValues>;
}
