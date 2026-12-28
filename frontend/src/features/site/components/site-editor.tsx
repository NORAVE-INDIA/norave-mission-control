"use client";

import { useQueryClient } from "@tanstack/react-query";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useMemo, useRef, useState } from "react";
import { BellRing, Contact, CreditCard, Gem, House, Mail, Megaphone, Menu, Palette, PanelBottom, Search, ShieldCheck, Signpost, Sparkles, Store, Type } from "lucide-react";
import Link from "next/link";

import { TitleIcon } from "@/components/shared/title-icon";
import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { useSession } from "@/features/auth/components/session-provider";
import { useUnsavedGuard } from "@/features/catalog/lib/unsaved-guard";
import { PublishDialogs } from "@/features/publish/components/publish-dialogs";
import type { Ask, PublishFacts } from "@/features/publish/lib/facts";
import type { ReadinessItem } from "@/features/publish/api/schemas";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { ApiError } from "@/lib/api/client";
import { duration, ease, easeInOut } from "@/lib/motion";

import { reloadSite, useSaveDraft } from "../api/hooks";
import type { Site } from "../api/schemas";
import { previewFonts } from "../lib/fonts";
import { previewGreys } from "../lib/greys";
import { sameBrand, toBrandBody, toBrandForm, validateBrand, type BrandErrors, type BrandValues } from "../lib/brand-form";
import { sameAnnouncement, toAnnouncementBody, toAnnouncementForm, validateAnnouncement, type AnnouncementErrors, type AnnouncementValues } from "../lib/announcement-form";
import { sameNotify, toNotifyBody, toNotifyForm, validateNotify, type NotifyValues } from "../lib/notify-form";
import { sameCheckout, toCheckoutBody, toCheckoutForm, validateCheckout, type CheckoutValues } from "../lib/checkout-form";
import { sameNotice, toNoticeBody, toNoticeForm, validateNotice, type NoticeErrors, type NoticeValues } from "../lib/notice-form";
import { mapSiteError } from "../lib/errors";
import { useEmailsSection } from "../lib/use-emails-section";
import { usePublishParam } from "../lib/use-publish-param";
import { sameFooter, toFooterBody, toFooterForm, validateFooter, type FooterErrors, type FooterValues } from "../lib/footer-form";
import { sameForm, toDraftBody, toForm, validate, type Errors, type HomeValues } from "../lib/home-form";
import { sameRedirects, toRedirectBody, toRedirectForm, validateRedirects, type RedirectErrors, type RedirectValues } from "../lib/redirect-form";
import { sameMenu, toMenuBody, toMenuForm, validateMenu, type MenuErrors, type MenuValues } from "../lib/menu-form";
import { changedParts, fieldPart, partNames, partOf, partPreviews, readinessPart, readPart, sectionHref, type SitePartId } from "../lib/site-parts";
import { AnnouncementFields } from "./announcement-fields";
import { BrandFields, ContactFields } from "./brand-fields";
import { ContactPreview } from "./contact-preview";
import { EmailFields } from "./email-fields";
import { FontFields } from "./font-fields";
import { GreyFields } from "./grey-fields";
import { FooterFields } from "./footer-fields";
import { FooterPreview } from "./footer-preview";
import { HomeFields } from "./home-fields";
import { HomePreview } from "./home-preview";
import { MenuFields } from "./menu-fields";
import { NoticeFields } from "./notice-fields";
import { NotifyFields } from "./notify-fields";
import { CheckoutFields } from "./checkout-fields";
import { PreviewButton } from "./preview-button";
import { RedirectFields } from "./redirect-fields";
import { ModeFields } from "./mode-fields";
import { AppCard, FrameCard, StoreDesignCard } from "./new-store-cards";
import { SeasonLightsCard, SeasonLookCard, SeasonWordsCard } from "./season-cards";
import { SeasonResultCard } from "./season-result-card";
import { SeoFields } from "./seo-fields";
import { SiteBar } from "./site-bar";
import { PartTrail, ReadinessList, SiteHub } from "./site-hub";
import { TopPreview } from "./top-preview";
import { WomenMenuCard, WomenSearchCard, WomensSideCard } from "./women-cards";

/** Where each readiness code is fixed. */
const CODE_FIELD: Record<string, string> = { NO_HEADLINE: "headline", NO_BODY: "body", NO_HERO: "hero", NO_EYEBROW: "eyebrow", FOOTER_LINK_MISSING: "footer", ANNOUNCEMENT_LINK_MISSING: "announcementHref", NAV_LINK_MISSING: "menu", NO_CARE_EMAIL: "contactEmail", STORE_NOT_OPEN: "modeState", REDIRECT_LINK_MISSING: "redirects", REDIRECT_HIDES_PAGE: "redirects", SEASON_LEDGE_GONE: "season.ledge", SEASON_LEDGE_PHOTO: "season.ledge", SEASON_MIDNIGHT_GONE: "season.midnight.product", SEASON_MIDNIGHT_SOLD: "season.midnight.product" };

/** Scrolls to and focuses the field a readiness item is fixed in, when its part is on screen; says whether it was. */
function jumpTo(item: ReadinessItem): boolean {
  // A link in a text that leads nowhere is fixed in that text: the home body ("text") or the footer note.
  const name = item.section === "women" ? (item.code === "NAV_LINK_MISSING" ? "women.nav" : "women") : CODE_FIELD[item.code] ?? (item.section === "text" ? "body" : item.section);
  const el = name === "hero" ? document.getElementById("site-hero") : document.querySelector<HTMLElement>(`[data-site-field="${name}"]`);
  el?.scrollIntoView({ behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth", block: "center" });
  el?.focus({ preventScroll: true });
  return el !== null;
}

/** Only these show before the first Save or Publish, so a half typed button is not nagged about. */
const EARLY: (keyof Errors)[] = ["eyebrow", "headline", "body", "hero"];

/** Brand messages that wait for the first Save: the person is still filling these in. */
const LATER = ["Write the question", "Write the answer", "Write the headline shoppers see", "Set the ", "Give the link its text", "Use a page on this store"];

/** The server's refusals for the footer, the announcement bar, the menu and the brand and contact details, kept by their full field names. */
function splitFieldErrors(e: unknown): { footer: FooterErrors; announcement: AnnouncementErrors; notice: NoticeErrors; menu: MenuErrors; brand: BrandErrors; redirects: RedirectErrors; emails: Record<string, string> } {
  const footer: FooterErrors = {};
  const announcement: AnnouncementErrors = {};
  const notice: NoticeErrors = {};
  const menu: MenuErrors = {};
  const redirects: RedirectErrors = {};
  const brand: BrandErrors = {};
  const emails: Record<string, string> = {};
  if (!(e instanceof ApiError) || !e.fields) return { footer, announcement, notice, menu, brand, redirects, emails };
  for (const [k, v] of Object.entries(e.fields)) {
    if (k.startsWith("footer")) footer[k] = String(v);
    else if (k.startsWith("announcement")) announcement[k] = String(v);
    else if (k.startsWith("notice") || k.startsWith("notify") || k.startsWith("checkout")) notice[k] = String(v);
    else if (k === "nav" || k.startsWith("nav.")) menu[k] = String(v);
    else if (k.startsWith("redirects")) redirects[k] = String(v);
    else if (k.startsWith("emails")) emails[k] = String(v);
    else if (k.startsWith("brand") || k.startsWith("contact") || k.startsWith("fonts") || k.startsWith("theme") || k.startsWith("seo") || k.startsWith("mode") || k.startsWith("design") || k.startsWith("frame") || k.startsWith("app") || k.startsWith("season") || k.startsWith("women")) brand[k] = String(v);
  }
  return { footer, announcement, notice, menu, brand, redirects, emails };
}

/** The form, the preview and the bar for the site's brand, announcement bar, menu, home text, footer and contact details. */
export function SiteEditor({ site }: { site: Site }) {
  const { can } = useSession();
  const qc = useQueryClient();
  const server = useMemo(() => toForm(site), [site]);
  const serverFooter = useMemo(() => toFooterForm(site), [site]);
  const serverAnn = useMemo(() => toAnnouncementForm(site), [site]);
  const serverNotice = useMemo(() => toNoticeForm(site), [site]);
  const serverNotify = useMemo(() => toNotifyForm(site), [site]);
  const serverCheckout = useMemo(() => toCheckoutForm(site), [site]);
  const serverMenu = useMemo(() => toMenuForm(site), [site]);
  const serverRedirects = useMemo(() => toRedirectForm(site), [site]);
  const serverBrand = useMemo(() => toBrandForm(site), [site]);
  const serverRevision = site.draft_revision ?? null;
  // What the form was loaded or last saved from. A reload that brings someone else's save never moves it
  // while there is typed text, so a save always names the revision the person was looking at.
  const [base, setBase] = useState({ form: server, footer: serverFooter, announcement: serverAnn, notice: serverNotice, notify: serverNotify, checkout: serverCheckout, menu: serverMenu, redirects: serverRedirects, brand: serverBrand, revision: serverRevision });
  const [values, setValues] = useState(server);
  const [footer, setFooter] = useState<FooterValues>(serverFooter);
  const [ann, setAnn] = useState<AnnouncementValues>(serverAnn);
  const [visitNote, setVisitNote] = useState<NoticeValues>(serverNotice);
  const [notifyWords, setNotifyWords] = useState<NotifyValues>(serverNotify);
  const [checkoutWords, setCheckoutWords] = useState<CheckoutValues>(serverCheckout);
  const [menu, setMenu] = useState<MenuValues>(serverMenu);
  const [redirects, setRedirects] = useState<RedirectValues>(serverRedirects);
  const [brand, setBrand] = useState<BrandValues>(serverBrand);
  const canEdit = can("content.edit");
  const router = useRouter();
  // The hub when no part is named; one part's cards otherwise. The form below stays one, so typed text survives a
  // move between parts and one Save and Publish covers them all.
  const part = readPart(useSearchParams().get("part"));
  // The search card names its pattern "template"; the server's default calls it title_template.
  const seoDefaults = site.defaults && { title: site.defaults.seo.title, template: site.defaults.seo.title_template, description: site.defaults.seo.description };
  const emails = useEmailsSection(site, canEdit);
  const dirty = canEdit && (!sameForm(values, base.form) || !sameFooter(footer, base.footer) || !sameAnnouncement(ann, base.announcement) || !sameNotice(visitNote, base.notice) || !sameNotify(notifyWords, base.notify) || !sameCheckout(checkoutWords, base.checkout) || !sameMenu(menu, base.menu) || !sameRedirects(redirects, base.redirects) || !sameBrand(brand, base.brand)) || emails.dirty;
  if (!dirty && (!sameForm(server, base.form) || !sameFooter(serverFooter, base.footer) || !sameAnnouncement(serverAnn, base.announcement) || !sameNotice(serverNotice, base.notice) || !sameNotify(serverNotify, base.notify) || !sameCheckout(serverCheckout, base.checkout) || !sameMenu(serverMenu, base.menu) || !sameRedirects(serverRedirects, base.redirects) || !sameBrand(serverBrand, base.brand) || serverRevision !== base.revision)) {
    // Syncing to a newer server copy while the form is untouched, so there is nothing of the person's to lose.
    setBase({ form: server, footer: serverFooter, announcement: serverAnn, notice: serverNotice, notify: serverNotify, checkout: serverCheckout, menu: serverMenu, redirects: serverRedirects, brand: serverBrand, revision: serverRevision });
    setValues(server);
    setFooter(serverFooter);
    setAnn(serverAnn);
    setVisitNote(serverNotice);
    setNotifyWords(serverNotify);
    setCheckoutWords(serverCheckout);
    setMenu(serverMenu);
    setRedirects(serverRedirects);
    setBrand(serverBrand);
  }

  const save = useSaveDraft();
  const guard = useUnsavedGuard(dirty, true);
  const [attempted, setAttempted] = useState(false);
  const [apiErrors, setApiErrors] = useState<Errors>({});
  const [footerApi, setFooterApi] = useState<FooterErrors>({});
  const [annApi, setAnnApi] = useState<AnnouncementErrors>({});
  const [noticeApi, setNoticeApi] = useState<NoticeErrors>({});
  const [menuApi, setMenuApi] = useState<MenuErrors>({});
  const [redirectsApi, setRedirectsApi] = useState<RedirectErrors>({});
  const [brandApi, setBrandApi] = useState<BrandErrors>({});
  const [problem, setProblem] = useState<string | null>(null);
  const [stale, setStale] = useState(false);
  const [reloading, setReloading] = useState(false);
  const [ask, setAsk] = useState<Ask | null>(null);
  const [notice, showNotice] = useTransientMessage(4000);

  const live = validate(values);
  const shown: Errors = { ...(attempted ? live : Object.fromEntries(EARLY.filter((k) => live[k]).map((k) => [k, live[k]]))), ...apiErrors };
  const liveFooter = validateFooter(footer);
  // Before the first Save only a note that is too long shows; a half typed link is not nagged about.
  const shownFooter: FooterErrors = { ...(attempted ? liveFooter : liveFooter["footer.note"] ? { "footer.note": liveFooter["footer.note"] } : {}), ...footerApi };
  const liveAnn = validateAnnouncement(ann);
  // Before the first Save only a line with a mistake in it shows; switching the bar on is not nagged about.
  const shownAnn: AnnouncementErrors = { ...(attempted ? liveAnn : ann.text.trim() && liveAnn["announcement.text"] ? { "announcement.text": liveAnn["announcement.text"] } : {}), ...annApi };
  const liveNotice = { ...validateNotice(visitNote), ...validateNotify(notifyWords), ...validateCheckout(checkoutWords) };
  const shownNotice: NoticeErrors = { ...liveNotice, ...noticeApi };
  const liveMenu = validateMenu(menu);
  const liveRedirects = validateRedirects(redirects);
  // A row being typed is not nagged about until the first Save.
  const shownRedirects: RedirectErrors = { ...(attempted ? liveRedirects : {}), ...redirectsApi };
  // Before the first Save only too many links shows; a half typed link is not nagged about.
  const shownMenu: MenuErrors = { ...(attempted ? liveMenu : liveMenu.nav ? { nav: liveMenu.nav } : {}), ...menuApi };
  const liveBrand = validateBrand(brand);
  // Before the first Save only a missing name, a line that is too long or a mistyped address shows; a half
  // written question or a season date still to be set is not nagged about.
  const shownBrand: BrandErrors = { ...(attempted ? liveBrand : Object.fromEntries(Object.entries(liveBrand).filter(([, v]) => !LATER.some((l) => v.startsWith(l))))), ...brandApi };
  const now = { form: values, footer, announcement: ann, notice: visitNote, notify: notifyWords, checkout: checkoutWords, menu, redirects, brand };
  const changed = dirty ? changedParts(now, base, emails.dirty) : new Set<SitePartId>();
  const show = (section: string) => part !== null && partOf(section) === part;
  const previews = part ? partPreviews(part) : [];
  // Where the marked fields are, so a refusal names the parts to open when the person is looking at another.
  const needsLook = (keys: string[]) => {
    const parts = new Set(keys.map(fieldPart));
    return parts.size > 0 && !(part && parts.size === 1 && parts.has(part)) ? `Some fields need a look, in ${partNames(parts)}.` : "Some fields need a look. They are marked above.";
  };

  // While something is unsaved a move between parts replaces the address, so Back still meets the leave question.
  const go = (href: string) => (dirty ? router.replace : router.push)(href, { scroll: false });
  const still = useReducedMotion();

  // An old address (/site#menu, a pin, a bookmark) opens the part that holds that card.
  useEffect(() => {
    const id = window.location.hash.slice(1);
    if (!part && partOf(id)) router.replace(sectionHref(id), { scroll: false });
  }, [part, router]);
  // A readiness item in another part opens that part, then lands on its field once it is on screen. A plain move
  // lands keyboard and screen reader users where the view changed: on the part's name, or back on the card they opened.
  const pendingJump = useRef<ReadinessItem | null>(null);
  const lastPart = useRef(part);
  useEffect(() => {
    const from = lastPart.current;
    const item = pendingJump.current;
    const id = window.location.hash.slice(1);
    const done = () => {
      pendingJump.current = null;
      lastPart.current = part;
    };
    if (!item && !(id && part) && from === part) return done();
    const find = (): boolean => {
      if (item) return jumpTo(item);
      const el = id && part ? document.getElementById(id) : document.querySelector<HTMLElement>(part ? "[data-part-title]" : `a[href="/site?part=${from}"]`);
      if (!el) return false;
      el.scrollIntoView({ block: id && part ? "start" : "nearest" });
      if (!(id && part)) el.focus({ preventScroll: true });
      return true;
    };
    // The part fades in after the one before has gone, so it appears a few frames later: wait for it, briefly.
    // Nothing is cleared until it lands, so a second run of this effect (React's strict mode) still finds the work.
    let frame = 0;
    let tries = 0;
    const land = () => {
      if (find() || ++tries >= 40) done();
      else frame = requestAnimationFrame(land);
    };
    frame = requestAnimationFrame(land);
    return () => cancelAnimationFrame(frame);
  }, [part]);
  const jump = (item: ReadinessItem) => {
    const to = readinessPart(item.section);
    if (!to) return router.push("/pages");
    if (to === part) return jumpTo(item);
    pendingJump.current = item;
    go(`/site?part=${to}`);
  };

  const change = (patch: Partial<HomeValues>) => {
    setValues((v) => ({ ...v, ...patch }));
    setApiErrors({});
    setProblem(null);
  };
  const changeFooter = (next: FooterValues) => {
    setFooter(next);
    setFooterApi({});
    setProblem(null);
  };
  const changeAnn = (next: AnnouncementValues) => {
    setAnn(next);
    setAnnApi({});
    setProblem(null);
  };
  const changeNotice = (next: NoticeValues) => {
    setVisitNote(next);
    setNoticeApi({});
    setProblem(null);
  };
  const changeNotify = (next: NotifyValues) => {
    setNotifyWords(next);
    setNoticeApi({});
    setProblem(null);
  };
  const changeCheckout = (next: CheckoutValues) => {
    setCheckoutWords(next);
    setNoticeApi({});
    setProblem(null);
  };
  const changeRedirects = (next: RedirectValues) => {
    setRedirects(next);
    setRedirectsApi({});
    setProblem(null);
  };
  const changeMenu = (next: MenuValues) => {
    setMenu(next);
    setMenuApi({});
    setProblem(null);
  };
  const changeBrand = (next: BrandValues) => {
    setBrand(next);
    setBrandApi({});
    setProblem(null);
  };
  const reset = (s: Site) => {
    setBase({ form: toForm(s), footer: toFooterForm(s), announcement: toAnnouncementForm(s), notice: toNoticeForm(s), notify: toNotifyForm(s), checkout: toCheckoutForm(s), menu: toMenuForm(s), redirects: toRedirectForm(s), brand: toBrandForm(s), revision: s.draft_revision ?? null });
    setValues(toForm(s));
    setFooter(toFooterForm(s));
    setAnn(toAnnouncementForm(s));
    setVisitNote(toNoticeForm(s));
    setNotifyWords(toNotifyForm(s));
    setCheckoutWords(toCheckoutForm(s));
    setMenu(toMenuForm(s));
    setRedirects(toRedirectForm(s));
    setBrand(toBrandForm(s));
    emails.reset(s);
  };

  /** Saves the draft. `done` hears whether it worked, for "Preview on the store" which saves first. */
  const doSave = (done?: (saved: boolean) => void) => {
    setAttempted(true);
    setProblem(null);
    emails.attempt();
    if (emails.invalid || Object.keys(live).length > 0 || Object.keys(liveFooter).length > 0 || Object.keys(liveAnn).length > 0 || Object.keys(liveNotice).length > 0 || Object.keys(liveMenu).length > 0 || Object.keys(liveRedirects).length > 0 || Object.keys(liveBrand).length > 0) {
      setProblem(needsLook([...Object.keys(live), ...Object.keys(liveFooter), ...Object.keys(liveAnn), ...Object.keys(liveNotice), ...Object.keys(liveMenu), ...Object.keys(liveRedirects), ...Object.keys(liveBrand), ...(emails.invalid ? ["emails"] : [])]));
      done?.(false);
      return;
    }
    save.mutate(
      { ...toDraftBody(values, base.revision), footer: toFooterBody(footer), announcement: toAnnouncementBody(ann), notice: toNoticeBody(visitNote), notify: toNotifyBody(notifyWords), checkout: toCheckoutBody(checkoutWords), nav: toMenuBody(menu), redirects: toRedirectBody(redirects), ...toBrandBody(brand, base.brand), ...emails.body() },
      {
        onSuccess: (s) => {
          reset(s);
          setAttempted(false);
          showNotice("Draft saved");
          done?.(true);
        },
        onError: (e) => {
          done?.(false);
          if (e instanceof ApiError && e.code === "STALE_VERSION") return setStale(true);
          const split = splitFieldErrors(e);
          const { errors, rest } = mapSiteError(e);
          const marked = Object.keys(split.footer).length + Object.keys(split.announcement).length + Object.keys(split.notice).length + Object.keys(split.menu).length + Object.keys(split.redirects).length + Object.keys(split.brand).length + Object.keys(split.emails).length + Object.keys(errors).length > 0;
          setFooterApi(split.footer);
          setAnnApi(split.announcement);
          setNoticeApi(split.notice);
          setMenuApi(split.menu);
          setRedirectsApi(split.redirects);
          setBrandApi(split.brand);
          emails.refused(split.emails);
          setApiErrors(errors);
          const refused = [...Object.keys(split.footer), ...Object.keys(split.announcement), ...Object.keys(split.notice), ...Object.keys(split.menu), ...Object.keys(split.redirects), ...Object.keys(split.brand), ...Object.keys(split.emails), ...Object.keys(errors)];
          setProblem(marked ? needsLook(refused) : (rest ?? "Some fields need a look. They are marked above."));
        },
      },
    );
  };

  const reload = async () => {
    setReloading(true);
    try {
      const fresh = await reloadSite(qc);
      reset(fresh);
      setApiErrors({});
      setFooterApi({});
      setAnnApi({});
      setMenuApi({});
      setRedirectsApi({});
      setBrandApi({});
      emails.clearErrors();
    } finally {
      setReloading(false);
      setStale(false);
    }
  };

  const hasDraft = base.revision !== null;
  const facts: PublishFacts = {
    target: { kind: "site" },
    name: "Site content",
    status: (site.published_version ?? 0) > 0 ? "active" : "draft",
    deleted: false,
    publishedVersion: site.published_version ?? 0,
    hasChanges: hasDraft,
    version: base.revision ?? 0,
    lock: { revision: base.revision ?? 0 },
    readiness: site.readiness,
    dirty,
  };
  usePublishParam(can("publish.run") && hasDraft && !dirty, () => setAsk("publish"));
  const publishReason = dirty ? "Save the draft first, then publish." : !hasDraft ? "There are no changes to publish." : null;
  const empty = !site.published_version && !hasDraft && sameForm(values, toForm({ ...site, home: {} }));

  const preview = { canEdit, dirty, hasDraft, disabled: save.isPending, ensureSaved: () => new Promise<boolean>((done) => doSave(done)), onProblem: setProblem };
  const season = { values: brand.season, errors: shownBrand, disabled: !canEdit || save.isPending, canEdit, onChange: (next: BrandValues["season"]) => changeBrand({ ...brand, season: next }) };
  const women = { values: brand.women, errors: shownBrand, disabled: !canEdit || save.isPending, canEdit, defaults: site.defaults?.women, onChange: (next: BrandValues["women"]) => changeBrand({ ...brand, women: next }) };

  return (
    <>
      <div className="mt-4 grid gap-4">
        {!canEdit ? (
          <div role="status" className="border border-border bg-surface px-4 py-3 text-sm text-foreground">
            Your role can look at the site content but not change it.
          </div>
        ) : null}
        {empty ? (
          <div role="status" className="border border-border bg-surface px-4 py-3 text-sm text-foreground">
            The store has no home text yet. Write it and publish.
          </div>
        ) : null}
        {notice ? (
          <p role="status" className="border border-border bg-surface px-4 py-3 text-sm text-foreground">
            {notice}
          </p>
        ) : null}
      </div>
      <AnimatePresence mode="wait" initial={false}>
        <motion.div
          key={part ?? "hub"}
          initial={still ? { opacity: 0 } : { opacity: 0, y: 6 }}
          animate={{ opacity: 1, y: 0, transition: { duration: duration.base, ease } }}
          exit={{ opacity: 0, transition: { duration: duration.fast, ease: easeInOut } }}
          className="mt-4 pb-6"
        >
          {part === null ? (
            <>
              <SiteHub
                values={{ home: values, brand, announcement: ann, menu, footer, redirects, emails: emails.kinds.length }}
                changed={changed}
                replace={dirty}
              />
              <ReadinessList items={site.readiness} part={null} onJump={jump} />
            </>
          ) : (
            <>
              <PartTrail part={part} replace={dirty} />
              <div className={previews.length > 0 ? "grid grid-cols-1 gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,20rem)] xl:grid-cols-[minmax(0,1fr)_minmax(0,28rem)]" : "grid max-w-3xl grid-cols-1 gap-6"}>
                <div className="order-last grid min-w-0 content-start gap-6 lg:order-none">
                  {show("mode") ? (
                    <section id="mode" aria-labelledby="mode-title" className="scroll-mt-20 border border-border bg-background">
                      <header className="border-b border-border px-4 py-3 sm:px-5">
                        <h2 id="mode-title" className="flex items-center gap-2 font-display text-lg leading-snug text-foreground"><TitleIcon icon={Store} />Store mode</h2>
                        <p className="mt-0.5 text-sm text-muted-foreground">Open for shoppers, or one page while the store is getting ready or being worked on.</p>
                      </header>
                      <div className="p-4 sm:p-5">
                        <ModeFields defaults={site.defaults?.mode} canRestore={canEdit} values={brand.mode} errors={shownBrand} disabled={!canEdit || save.isPending} onChange={(mode) => changeBrand({ ...brand, mode })} />
                      </div>
                    </section>
                  ) : null}
                  {show("design") ? <StoreDesignCard values={brand} errors={shownBrand} disabled={!canEdit || save.isPending} onChange={changeBrand} /> : null}
                  {show("brand") ? (
                    <section id="brand" aria-labelledby="brand-title" className="scroll-mt-20 border border-border bg-background">
                      <header className="border-b border-border px-4 py-3 sm:px-5">
                        <h2 id="brand-title" className="flex items-center gap-2 font-display text-lg leading-snug text-foreground"><TitleIcon icon={Gem} />Brand</h2>
                        <p className="mt-0.5 text-sm text-muted-foreground">The name in the top bar and footer of every store page, and the small line under it.</p>
                      </header>
                      <div className="p-4 sm:p-5">
                        <BrandFields defaults={site.defaults?.brand} canRestore={canEdit} values={brand} errors={shownBrand} disabled={!canEdit || save.isPending} onChange={changeBrand} />
                      </div>
                    </section>
                  ) : null}
                  {show("announcement") ? (
                    <section id="announcement" aria-labelledby="announcement-title" className="scroll-mt-20 border border-border bg-background">
                      <header className="border-b border-border px-4 py-3 sm:px-5">
                        <h2 id="announcement-title" className="flex items-center gap-2 font-display text-lg leading-snug text-foreground"><TitleIcon icon={Megaphone} />Announcement bar</h2>
                        <p className="mt-0.5 text-sm text-muted-foreground">One line above the top bar of every store page.</p>
                      </header>
                      <div className="p-4 sm:p-5">
                        <AnnouncementFields defaults={site.defaults ? { text: site.defaults.announcement } : undefined} canRestore={canEdit} values={ann} errors={shownAnn} disabled={!canEdit || save.isPending} onChange={changeAnn} />
                      </div>
                    </section>
                  ) : null}
                  {show("notice") ? (
                    <section id="notice" aria-labelledby="notice-title" className="scroll-mt-20 border border-border bg-background">
                      <header className="border-b border-border px-4 py-3 sm:px-5">
                        <h2 id="notice-title" className="flex items-center gap-2 font-display text-lg leading-snug text-foreground"><TitleIcon icon={ShieldCheck} />Visit counting notice</h2>
                        <p className="mt-0.5 text-sm text-muted-foreground">Shown to a new shopper once, asking to count their visit.</p>
                      </header>
                      <div className="p-4 sm:p-5">
                        <NoticeFields defaults={site.defaults?.notice} canRestore={canEdit} values={visitNote} errors={shownNotice} disabled={!canEdit || save.isPending} onChange={changeNotice} />
                      </div>
                    </section>
                  ) : null}
                  {show("notify") ? (
                    <section id="notify" aria-labelledby="notify-title" className="scroll-mt-20 border border-border bg-background">
                      <header className="border-b border-border px-4 py-3 sm:px-5">
                        <h2 id="notify-title" className="flex items-center gap-2 font-display text-lg leading-snug text-foreground"><TitleIcon icon={BellRing} />Notify me words</h2>
                        <p className="mt-0.5 text-sm text-muted-foreground">Shown on a product that is not open yet, where shoppers leave their details to hear when it opens.</p>
                      </header>
                      <div className="p-4 sm:p-5">
                        <NotifyFields defaults={site.defaults?.notify} canRestore={canEdit} values={notifyWords} errors={shownNotice} disabled={!canEdit || save.isPending} onChange={changeNotify} />
                      </div>
                    </section>
                  ) : null}
                  {show("checkout") ? (
                    <section id="checkout" aria-labelledby="checkout-title" className="scroll-mt-20 border border-border bg-background">
                      <header className="border-b border-border px-4 py-3 sm:px-5">
                        <h2 id="checkout-title" className="flex items-center gap-2 font-display text-lg leading-snug text-foreground"><TitleIcon icon={CreditCard} />Checkout words</h2>
                        <p className="mt-0.5 text-sm text-muted-foreground">Shown on the checkout page: the line under the title, the three short reassurances beside Pay, the line under This is a gift and the line under the order.</p>
                      </header>
                      <div className="p-4 sm:p-5">
                        <CheckoutFields defaults={site.defaults?.checkout} canRestore={canEdit} values={checkoutWords} errors={shownNotice} disabled={!canEdit || save.isPending} onChange={changeCheckout} />
                      </div>
                    </section>
                  ) : null}
                  {show("frame") ? <FrameCard defaults={site.defaults?.frame} canRestore={canEdit} values={brand} errors={shownBrand} disabled={!canEdit || save.isPending} onChange={changeBrand} /> : null}
                  {show("app") ? <AppCard defaults={site.defaults?.app} canRestore={canEdit} values={brand} errors={shownBrand} disabled={!canEdit || save.isPending} onChange={changeBrand} /> : null}
                  {show("menu") ? (
                    <section id="menu" aria-labelledby="menu-title" className="scroll-mt-20 border border-border bg-background">
                      <header className="border-b border-border px-4 py-3 sm:px-5">
                        {/* A menu link that leads nowhere jumps here: the card names the link in its message. */}
                        <h2 id="menu-title" data-site-field="menu" tabIndex={-1} className="flex items-center gap-2 font-display text-lg leading-snug text-foreground outline-none"><TitleIcon icon={Menu} />
                          Menu
                        </h2>
                        <p className="mt-0.5 text-sm text-muted-foreground">The links across the top of every store page.</p>
                      </header>
                      <div className="p-4 sm:p-5">
                        <MenuFields values={menu} errors={shownMenu} disabled={!canEdit || save.isPending} onChange={changeMenu} />
                      </div>
                    </section>
                  ) : null}
                  {show("home") ? (
                    <section id="home" aria-labelledby="home-title" className="scroll-mt-20 border border-border bg-background">
                      <header className="border-b border-border px-4 py-3 sm:px-5">
                        <h2 id="home-title" className="flex items-center gap-2 font-display text-lg leading-snug text-foreground"><TitleIcon icon={House} />Home page</h2>
                        <p className="mt-0.5 text-sm text-muted-foreground">The words and photograph at the top of the store.</p>
                      </header>
                      <div className="p-4 sm:p-5">
                        <HomeFields defaults={site.defaults?.home} canRestore={canEdit} values={values} errors={shown} disabled={!canEdit || save.isPending} onChange={change} />
                      </div>
                    </section>
                  ) : null}
                  {show("footer") ? (
                    <section id="footer" aria-labelledby="footer-title" className="scroll-mt-20 border border-border bg-background">
                      <header className="border-b border-border px-4 py-3 sm:px-5">
                        <h2 id="footer-title" className="flex items-center gap-2 font-display text-lg leading-snug text-foreground"><TitleIcon icon={PanelBottom} />Footer</h2>
                        <p className="mt-0.5 text-sm text-muted-foreground">The note, social links and links at the foot of every store page.</p>
                      </header>
                      <div className="p-4 sm:p-5">
                        <FooterFields defaults={site.defaults?.footer} canRestore={canEdit} values={footer} errors={shownFooter} disabled={!canEdit || save.isPending} onChange={changeFooter} />
                      </div>
                    </section>
                  ) : null}
                  {show("contact") ? (
                    <section id="contact" aria-labelledby="contact-title" className="scroll-mt-20 border border-border bg-background">
                      <header className="border-b border-border px-4 py-3 sm:px-5">
                        <h2 id="contact-title" className="flex items-center gap-2 font-display text-lg leading-snug text-foreground"><TitleIcon icon={Contact} />Contact</h2>
                        <p className="mt-0.5 text-sm text-muted-foreground">How shoppers reach you, shown on the store&apos;s contact page at /contact.</p>
                      </header>
                      <div className="p-4 sm:p-5">
                        <ContactFields defaults={site.defaults?.contact} canRestore={canEdit} values={brand} errors={shownBrand} disabled={!canEdit || save.isPending} onChange={changeBrand} />
                      </div>
                    </section>
                  ) : null}
                  {show("fonts") ? (
                    <section id="fonts" aria-labelledby="fonts-title" className="scroll-mt-20 border border-border bg-background">
                      <header className="border-b border-border px-4 py-3 sm:px-5">
                        <h2 id="fonts-title" className="flex items-center gap-2 font-display text-lg leading-snug text-foreground"><TitleIcon icon={Type} />Fonts</h2>
                        <p className="mt-0.5 text-sm text-muted-foreground">The heading and body fonts of every store page. The previews show your pick before you publish.</p>
                      </header>
                      <div className="p-4 sm:p-5">
                        <FontFields values={brand.fonts} errors={shownBrand} disabled={!canEdit || save.isPending} onChange={(fonts) => changeBrand({ ...brand, fonts })} />
                      </div>
                    </section>
                  ) : null}
                  {show("greys") ? (
                    <section id="greys" aria-labelledby="greys-title" className="scroll-mt-20 border border-border bg-background">
                      <header className="border-b border-border px-4 py-3 sm:px-5">
                        <h2 id="greys-title" className="flex items-center gap-2 font-display text-lg leading-snug text-foreground"><TitleIcon icon={Palette} />Greys</h2>
                        <p className="mt-0.5 text-sm text-muted-foreground">The shade of grey across the store. The previews show your pick before you publish.</p>
                      </header>
                      <div className="p-4 sm:p-5">
                        <GreyFields values={brand.theme} errors={shownBrand} disabled={!canEdit || save.isPending} onChange={(theme) => changeBrand({ ...brand, theme })} />
                      </div>
                    </section>
                  ) : null}
                  {show("women") ? <WomensSideCard {...women} pieces={site.women_pieces} preview={preview} /> : null}
                  {show("women-menu") ? <WomenMenuCard {...women} /> : null}
                  {show("women-search") ? <WomenSearchCard {...women} pattern={brand.seo.template} /> : null}
                  {show("season") ? <SeasonLookCard {...season} preview={preview} /> : null}
                  {show("season-result") ? <SeasonResultCard /> : null}
                  {show("season-words") ? <SeasonWordsCard side="words" {...season} defaults={site.defaults?.season} /> : null}
                  {show("season-words-women") ? <SeasonWordsCard side="words_women" {...season} defaults={site.defaults?.season_women} /> : null}
                  {show("season-lights") ? <SeasonLightsCard {...season} /> : null}
                  {part === "look" || part === "mode" ? (
                    <Link href="/site?part=season" replace={dirty} scroll={false} className="inline-flex min-h-11 items-center gap-2 justify-self-start text-sm text-foreground underline-offset-4 outline-none hover:underline focus-visible:underline sm:min-h-9">
                      <Sparkles aria-hidden strokeWidth={1.5} className="size-4 text-muted-foreground" />
                      The Christmas and New Year look is in Season
                    </Link>
                  ) : null}
                  {show("emails") ? (
                    <section id="emails" aria-labelledby="emails-title" className="scroll-mt-20 border border-border bg-background">
                      <header className="border-b border-border px-4 py-3 sm:px-5">
                        <h2 id="emails-title" className="flex items-center gap-2 font-display text-lg leading-snug text-foreground"><TitleIcon icon={Mail} />Emails</h2>
                        <p className="mt-0.5 text-sm text-muted-foreground">The words of the emails customers get from NORAVÉ.</p>
                      </header>
                      <div className="p-4 sm:p-5">
                        <EmailFields kinds={emails.kinds} values={emails.values} errors={emails.errors} disabled={!canEdit || save.isPending} onChange={emails.change} />
                      </div>
                    </section>
                  ) : null}
                  {show("redirects") ? (
                    <section id="redirects" aria-labelledby="redirects-title" className="scroll-mt-20 border border-border bg-background">
                      <header className="border-b border-border px-4 py-3 sm:px-5">
                        <h2 id="redirects-title" data-site-field="redirects" tabIndex={-1} className="flex items-center gap-2 font-display text-lg leading-snug text-foreground outline-none"><TitleIcon icon={Signpost} />
                          Redirects
                        </h2>
                        <p className="mt-0.5 text-sm text-muted-foreground">Old store addresses and where they now lead, for shoppers and search engines.</p>
                      </header>
                      <div className="p-4 sm:p-5">
                        <RedirectFields values={redirects} errors={shownRedirects} disabled={!canEdit || save.isPending} onChange={changeRedirects} />
                      </div>
                    </section>
                  ) : null}
                  {show("seo") ? (
                    <section id="seo" aria-labelledby="seo-title" className="scroll-mt-20 border border-border bg-background">
                      <header className="border-b border-border px-4 py-3 sm:px-5">
                        <h2 id="seo-title" className="flex items-center gap-2 font-display text-lg leading-snug text-foreground"><TitleIcon icon={Search} />Search results</h2>
                        <p className="mt-0.5 text-sm text-muted-foreground">How the store shows in search engines and when a link is shared.</p>
                      </header>
                      <div className="p-4 sm:p-5">
                        <SeoFields defaults={seoDefaults} canRestore={canEdit} values={brand.seo} errors={shownBrand} disabled={!canEdit || save.isPending} onChange={(seo) => changeBrand({ ...brand, seo })} />
                      </div>
                    </section>
                  ) : null}
                  <ReadinessList items={site.readiness} part={part} onJump={jump} />
                </div>
                {previews.length > 0 ? (
                  <>
                    {/* The picked greys inside the previews only, built from the fixed list. */}
                    {previewGreys(brand.theme.greys, "[data-site-previews]") ? <style>{previewGreys(brand.theme.greys, "[data-site-previews]")}</style> : null}
                    <div data-testid="site-previews" data-site-previews="" style={previewFonts(brand.fonts)} className="order-first grid gap-4 font-sans lg:sticky lg:top-20 lg:order-none lg:max-h-[calc(100dvh-7rem)] lg:self-start lg:overflow-y-auto">
                      {previews.includes("top") ? <TopPreview announcement={ann} menu={menu} brand={brand} /> : null}
                      {previews.includes("home") ? <HomePreview values={values} /> : null}
                      {previews.includes("footer") ? <FooterPreview values={footer} brandName={brand.name} /> : null}
                      {previews.includes("contact") ? <ContactPreview values={brand} /> : null}
                    </div>
                  </>
                ) : null}
              </div>
            </>
          )}
        </motion.div>
      </AnimatePresence>
      <SiteBar
        dirty={dirty}
        saving={save.isPending}
        hasDraft={hasDraft}
        canEdit={canEdit}
        canPublish={can("publish.run")}
        problem={problem}
        publishReason={publishReason}
        previewSlot={<PreviewButton {...preview} />}
        onSave={() => doSave()}
        onDiscard={() => (dirty ? (setValues(base.form), setFooter(base.footer), setAnn(base.announcement), setVisitNote(base.notice), setNotifyWords(base.notify), setCheckoutWords(base.checkout), setMenu(base.menu), setRedirects(base.redirects), setBrand(base.brand), setApiErrors({}), setFooterApi({}), setAnnApi({}), setNoticeApi({}), setMenuApi({}), setRedirectsApi({}), setBrandApi({}), emails.discard(), setAttempted(false), setProblem(null)) : setAsk("discard"))}
        onPublish={() => setAsk("publish")}
        onHistory={() => setAsk("history")}
      />
      <PublishDialogs
        facts={facts}
        ask={ask}
        onClose={() => setAsk(null)}
        onJump={jump}
        onDone={showNotice}
        onRestored={() => showNotice("Restored into a draft. Review it, then publish.")}
        onStale={() => setStale(true)}
      />
      <ConfirmDialog open={stale} onOpenChange={(o) => !o && !reloading && setStale(false)} title="Someone else changed the site content" description="Reload to see their changes. That replaces what you typed. Choose Cancel to keep your text on the page so you can copy it first." confirmLabel="Reload" pendingLabel="Reloading" pending={reloading} onConfirm={() => void reload()} />
      <ConfirmDialog open={guard.leaving !== null} onOpenChange={(o) => !o && guard.stay()} title="Leave without saving?" description="You have changes that are not saved. If you leave now they are lost." confirmLabel="Leave" onConfirm={guard.leave} destructive />
    </>
  );
}
