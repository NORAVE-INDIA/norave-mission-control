import type { App } from "../api/schemas";

/**
 * The Home Screen app card's words (HOME-SCREEN-APP-PLAN.md): the small card on the store that offers to add it to a
 * phone's Home Screen or a computer, its steps, and the footer link. The same keys and limits as the server (backend
 * internal/site/app.go), so mistakes show while typing. Errors are keyed by the server's field names.
 */
type AppWord = { key: string; max: number; label: string; hint: string; ai?: boolean };

/** Every word, in the groups the card shows them in. Only the selling lines have the AI menu: the steps name the phone's own buttons. */
export const APP_GROUPS: { id: "card" | "iphone" | "others" | "inside"; title: string; words: readonly AppWord[] }[] = [
  {
    id: "card",
    title: "The card and the footer link",
    words: [
      { key: "title", max: 40, label: "Title", hint: "The first words on the card.", ai: true },
      { key: "line_phone", max: 120, label: "Line on a phone", hint: "Under the title.", ai: true },
      { key: "line_computer", max: 120, label: "Line on a computer", hint: "Under the title.", ai: true },
      { key: "show", max: 24, label: "Button that opens the steps", hint: "On an iPhone, an iPad and a Mac." },
      { key: "add", max: 24, label: "Button that adds at once", hint: "On Android and computers, where the browser asks itself." },
      { key: "later", max: 24, label: "Button to leave it", hint: "The card then rests for 30 days." },
      { key: "added", max: 30, label: "Button once it is added", hint: "The card then stays away for a year." },
      { key: "close", max: 24, label: "Close", hint: "Read aloud for the cross." },
      { key: "link_phone", max: 40, label: "Footer link on a phone", hint: "Opens the steps at any time." },
      { key: "link_computer", max: 40, label: "Footer link on a computer", hint: "Opens the steps at any time." },
    ],
  },
  {
    id: "iphone",
    title: "Steps on an iPhone or iPad",
    words: [
      { key: "steps_phone", max: 50, label: "Title of the steps", hint: "On every phone and tablet." },
      { key: "recall_menu", max: 60, label: "All the steps in one line, from the menu", hint: "iOS 26 and 27. Shoppers remember this once the steps are covered." },
      { key: "recall_share", max: 60, label: "All the steps in one line, from Share", hint: "Older iPhones, iPads and other browsers." },
      { key: "menu_27", max: 120, label: "Menu, iOS 27", hint: "The first step." },
      { key: "menu_26", max: 120, label: "Menu, iOS 26", hint: "The first step." },
      { key: "menu_tip", max: 120, label: "Tip under the menu step", hint: "For a phone set to show Share in the bar." },
      { key: "share", max: 120, label: "Share", hint: "Keep the button's own name." },
      { key: "more", max: 120, label: "More", hint: "Keep the button's own name." },
      { key: "add_row", max: 120, label: "Add to Home Screen", hint: "Keep the button's own name." },
      { key: "web_app", max: 120, label: "Open as Web App", hint: "Keep the switch's own name." },
      { key: "confirm", max: 120, label: "Last step", hint: "Keep the button's own name." },
      { key: "help_missing", max: 120, label: "Help, not in the list", hint: "Under the steps." },
      { key: "help_safari", max: 120, label: "Help, cannot find it", hint: "Under the steps in another browser." },
    ],
  },
  {
    id: "others",
    title: "Steps everywhere else",
    words: [
      { key: "steps_computer", max: 50, label: "Title of the steps on a computer", hint: "On a Mac or a Windows computer." },
      { key: "other_browser", max: 120, label: "Another browser on an iPhone", hint: "The first step in Chrome, Edge or Firefox." },
      { key: "in_app", max: 120, label: "Inside another app", hint: "Instagram, WhatsApp and others, which cannot add it." },
      { key: "open_safari", max: 120, label: "A browser that cannot add it", hint: "On an iPhone or iPad." },
      { key: "android", max: 120, label: "Android", hint: "When the browser does not offer it itself." },
      { key: "samsung", max: 120, label: "Samsung's browser", hint: "When it does not offer it itself." },
      { key: "mac", max: 120, label: "Safari on a Mac", hint: "Keep the menu's own names." },
      { key: "computer", max: 120, label: "Chrome or Edge on a computer", hint: "When it does not offer it itself." },
      { key: "trademark", max: 120, label: "Trademark line", hint: "Small, under the steps on Apple devices." },
    ],
  },
  {
    id: "inside",
    title: "Inside the app, signed out",
    words: [
      { key: "signin_line", max: 120, label: "Line", hint: "Shown once when the icon opens the store and nobody is signed in.", ai: true },
      { key: "signin_button", max: 24, label: "Button", hint: "Leads to sign in." },
    ],
  },
];

export const APP_WORDS = APP_GROUPS.flatMap((g) => g.words);

/** The card as typed, with every word trimmed, as the server stores it. */
export function trimApp(a: App): App {
  return { on: a.on, words: Object.fromEntries(APP_WORDS.map(({ key }) => [key, (a.words[key] ?? "").trim()])) };
}

const CONTROL = /[\u0000-\u001f\u007f]/;

export function validateApp(a: App): Record<string, string> {
  const e: Record<string, string> = {};
  for (const { key, max } of APP_WORDS) {
    const v = (a.words[key] ?? "").trim();
    if (CONTROL.test(v)) e[`app.${key}`] = "Remove the special characters.";
    else if ([...v].length > max) e[`app.${key}`] = `Keep this to ${max} characters or fewer.`;
  }
  return e;
}
