"use client";

import { motion, useReducedMotion } from "motion/react";
import { useState } from "react";
import {
  Archive, ArchiveRestore, ArrowLeft, ArrowLeftRight, ArrowRight, ArrowUpRight, Ban, Barcode, BellRing, CalendarClock, Camera, CalendarDays, CalendarPlus, Check, CircleCheck,
  ChevronDown, ChevronsLeft, CircleMinus, CircleStop, CircleX, Copy, DoorClosed, DoorOpen, Download, Eye, EyeOff, Factory, FileCheck, FileSearch, FileUp, FileX,
  FilterX, Globe, History, Image, ImageOff, Images, Import, IndianRupee, KeyRound, LayoutList, Link, ListChecks, ListPlus, LogIn, LogOut, MailPlus, PackageCheck, Pencil,
  PlugZap, Plus, Power, PowerOff, Printer, RefreshCw, Replace, Reply, RotateCcw, Save, Search, SearchX, Send, SkipForward, SlidersHorizontal,
  Smartphone, StarOff, Tag, Trash2, Truck, Undo2, Upload, UserCheck, UserCog, UserMinus, UserPlus, Users, UserX, WandSparkles, X,
  type LucideIcon,
} from "lucide-react";

/** Words a button starts with, and the icon they get. The longest phrase wins, so "cancel and refund" beats "cancel".
 * Add a line here when a new button says something not listed; the same action keeps the same icon everywhere. */
const ICONS: Record<string, LucideIcon> = {
  // Save, confirm and finish
  save: Save, saving: Save, done: Check, confirm: Check, "go ahead": Check, "keep current": Check, use: Check, set: Check,
  continue: ArrowRight, "go to mission control": ArrowRight, "go to the first page": ChevronsLeft, skip: SkipForward,
  // Cancel, close and take away
  cancel: X, cancelling: X, close: X, "close reservations": DoorClosed, closing: DoorClosed, leave: LogOut,
  delete: Trash2, deleting: Trash2, remove: CircleMinus, removing: CircleMinus, "remove this person": UserMinus, "take off": CircleMinus,
  discard: Undo2, discarding: Undo2, reset: RotateCcw, "start again": RotateCcw, clear: X, "clear filters": FilterX,
  "clear search": SearchX, "clear the search": SearchX,
  // Money back
  "cancel and refund": RotateCcw, "send the refund again": RotateCcw, "call off and refund": RotateCcw, refunding: RotateCcw,
  "call off": Ban, "calling off": Ban, "end sale": CircleStop, "cancel invoice": FileX, "mark as cancelled": CircleX,
  // Add, make and change
  add: Plus, adding: Plus, create: Plus, creating: Plus, "create invite": UserPlus, "plan a batch": CalendarPlus, "plan batch": CalendarPlus,
  edit: Pencil, change: Pencil, changing: Pencil, "change role": UserCog, "change password": KeyRound, "change the key": KeyRound,
  replace: Replace, "make from name": WandSparkles, "make link": Link, "make my calendar link": CalendarPlus, "make a new link": RefreshCw, making: Link, "make new codes": KeyRound, "make copy": Copy, "make in-house": Barcode, "give in-house": Barcode, giving: Barcode,
  copying: Copy, "set price": IndianRupee, "start sale": Tag, "set password": KeyRound, "save new password": KeyRound, adjust: SlidersHorizontal,
  tag: Tag, tagging: Tag, choose: Images, "use as cover": Image, "use the home text as sections": LayoutList,
  "use a recovery code instead": KeyRound, "use my authenticator app instead": Smartphone, "continue with my password": KeyRound,
  // Publish and archive
  publish: Globe, unpublish: EyeOff, unpublishing: EyeOff, archive: Archive, archiving: Archive, unarchive: ArchiveRestore,
  restore: ArchiveRestore, restoring: ArchiveRestore,
  // Files and sending
  upload: Upload, uploading: Upload, "upload report": Upload, "upload and compare": Upload, comparing: Upload, import: Import,
  importing: Import, download: Download, send: Send, sending: Send, "issue invoice": FileCheck, issuing: FileCheck,
  // Again and check
  retry: RefreshCw, retrying: RefreshCw, try: RefreshCw, trying: RefreshCw, reload: RefreshCw, reloading: RefreshCw,
  "test connection": PlugZap, testing: PlugZap, checking: Check, "reveal again": Eye, "view changes": Eye,
  "show more": ChevronDown, loading: ChevronDown, "search google maps": Search, "find places": Search,
  // Signing in and people
  "sign in": LogIn, "signing in": LogIn, "sign out": LogOut, "signing out": LogOut, "block sign in": UserX, blocking: UserX,
  unblock: UserCheck, unblocking: UserCheck, "turn on": Power, "turning on": Power, "turn off": PowerOff, "turning off": PowerOff,
  enable: Power, disable: PowerOff,
  // Batches and stock
  "open reservations": DoorOpen, opening: DoorOpen, "new dispatch date": CalendarClock, "batch arrived": PackageCheck,
  "pack the chosen": PackageCheck, "choose all on this page": ListChecks, print: Printer, "labels on": Tag, "choose shiprocket's file": Upload,
  "tracking numbers from shiprocket": Import, match: ListChecks, dispatch: Truck, refund: RotateCcw, "lost by the courier, refund": RotateCcw, "mark dispatched": Truck, "mark as told": BellRing, marking: Check, unstar: StarOff, movements: ArrowLeftRight, history: History,
  pictures: Images, "amazon sku": Barcode, today: CalendarDays,
  // Money, vendors and going elsewhere (Phases 9 to 11)
  "record this payment": IndianRupee, "record a payment": IndianRupee, "mark reviewed": Check, "check now": RefreshCw,
  "more details": SlidersHorizontal, "make a vendor": Factory, "making the vendor": Factory,
  "scan a bill": Camera, "reading the bill": Camera, "save it again": Save,
  // Defaults (Phase D)
  "use the default": RotateCcw, "restore default": RotateCcw, "put the default back": RotateCcw,
  "open that": ArrowUpRight, "open the one saved": ArrowUpRight, "back to the": ArrowLeft,
  // Recurring costs (11c) and input credit (11d)
  "end it": CircleStop, "mark seen": CircleCheck, "it is right": CircleCheck, "block it": Ban, "yes, cancel it": Ban, "save and order": Send, "close it short": CircleStop, "bring into stock": PackageCheck, "take them in anyway": PackageCheck,
  // A campaign's people (15c)
  "add from our lists": ListPlus, "add from a file": FileUp, "read the file": FileSearch, reading: FileSearch, "see who is on it": Users,
  // A campaign's emails (15d)
  "new email": MailPlus, preview: Eye, "send later": CalendarClock, "call back": Undo2, "calling back": Undo2,
  "stop sending": CircleStop, stopping: CircleStop, "see who got it": ListChecks,
  // Book with Shiprocket (5a2)
  "book with": Truck, book: Truck, booking: Truck, "ask for the pickup again": CalendarClock, asking: CalendarClock,
  // Reviews (8b)
  approve: CircleCheck, approving: CircleCheck, "approve without photos": ImageOff, hide: EyeOff, hiding: EyeOff, "show again": Eye,
  showing: Eye, "show the photos too": Images, "show words only": ImageOff, reply: Reply, "save reply": Reply,
};

const KEYS = Object.keys(ICONS).sort((a, b) => b.length - a.length);

/** The listed phrase a button's words start with, the longest one, or "". */
function phraseOf(label: string): string {
  const words = label.trim().toLowerCase();
  return KEYS.find((k) => words === k || words.startsWith(`${k} `)) ?? "";
}

/** The icon for a button's words, or none. */
export function iconFor(label: string): LucideIcon | undefined {
  return ICONS[phraseOf(label)];
}

/** "Saving", "Signing in": the words a button says while it works. */
export function isWorking(label: string): boolean {
  return /^\s*[a-z]+ing\b/i.test(label);
}

/** The icon before a text button's words. While the button works ("Save" turns "Saving") it keeps the icon it had and
 * the icon breathes, so there is a sign of progress without a spinner. */
export function ButtonIcon({ label }: { label: string }) {
  const working = isWorking(label);
  const phrase = phraseOf(label);
  const [kept, setKept] = useState(phrase);
  if (!working && phrase !== kept) setKept(phrase);
  const reduce = useReducedMotion();
  const Icon = ICONS[working ? kept || phrase : phrase];
  if (!Icon) return null;
  if (!working) return <Icon data-icon="inline-start" aria-hidden strokeWidth={1.5} />;
  return (
    <motion.span
      data-icon="inline-start"
      className="inline-flex"
      animate={reduce ? undefined : { opacity: [1, 0.35, 1] }}
      transition={{ duration: 1.2, repeat: Infinity, ease: "easeInOut" }}
    >
      <Icon aria-hidden strokeWidth={1.5} />
    </motion.span>
  );
}
