import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { EventScan } from "./scan/EventScan";
import { ReceiptEditor } from "./editor/ReceiptEditor";
import { reviewTotals } from "./model/receiptReview";
import type { EventData, Draft } from "@/shared/api/contracts";

const event: EventData = {
  id: "evt", title: "Dinner", currency: "RUB", scale: 2, total: 0, balance: 0,
  people: 1, owner: true, me: 1, days: 7, token: "fixture", members: [],
  expenses: [], transfers: [],
};
const draft: Draft = {
  token: "fixture", number: 0, version: 0, id: "draft", comment: "", seats: [1],
  lines: [{ name: "Tea", amount: 12345, quantity: 3, kept: 2, targets: [] }],
};
const languages = ["ru", "en"] as const;
const noop = () => undefined;

type ElementSpan = {
  name: string;
  attrs: Map<string, string>;
  parent: ElementSpan | undefined;
  start: number;
  contentStart: number;
  end: number;
};

const voidTags = new Set("area base br col embed hr img input link meta param source track wbr".split(" "));
const tags = /<!--[\s\S]*?-->|<(\/?)([a-z][\w:-]*)\b((?:[^>"']|"[^"]*"|'[^']*')*)>/gi;

// Track tag boundaries and parents without requiring a DOM environment.
function scanElements(html: string): ElementSpan[] {
  const elements: ElementSpan[] = [];
  const stack: ElementSpan[] = [];
  for (const match of html.matchAll(tags)) {
    const [tag, slash, rawName, rawAttrs = ""] = match;
    if (!rawName) continue;
    const name = rawName.toLowerCase();
    const start = match.index ?? 0;
    const parent = stack[stack.length - 1];
    if (slash) {
      if (parent?.name === name) {
        parent.end = start;
        stack.pop();
      }
      continue;
    }
    const attrs = new Map<string, string>();
    for (const [, key, doubleQuoted, singleQuoted, unquoted] of rawAttrs.matchAll(
      /([^\s"'<>/=]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>`]+)))?/g,
    )) {
      if (key) attrs.set(key.toLowerCase(), doubleQuoted ?? singleQuoted ?? unquoted ?? "");
    }
    const contentStart = start + tag.length;
    const element = { name, attrs, parent, start, contentStart, end: contentStart };
    elements.push(element);
    if (!voidTags.has(name) && !tag.endsWith("/>")) stack.push(element);
  }
  return elements;
}

function requireElement(elements: ElementSpan[], predicate: (element: ElementSpan) => boolean, label: string) {
  const element = elements.find(predicate);
  if (!element) throw new Error(`Missing ${label} in server markup`);
  return element;
}

function text(html: string): string {
  return html.replace(tags, " ").replace(/&(?:nbsp|#160|#xa0);/gi, " ").replace(/\s+/g, " ").trim();
}

function content(html: string, element: ElementSpan): string {
  return text(html.slice(element.contentStart, element.end));
}

function inside(element: ElementSpan, container: ElementSpan): boolean {
  for (let parent = element.parent; parent; parent = parent.parent) {
    if (parent === container) return true;
  }
  return false;
}

function byClass(name: string) {
  return (element: ElementSpan) => element.attrs.get("class")?.split(/\s+/).includes(name) === true;
}

describe("receipt scan SSR", () => {
  it.each(languages)("puts the photo upload first and keeps QR paste collapsed (%s)", (lang) => {
    const html = renderToStaticMarkup(createElement(EventScan, {
      event, lang, onBack: noop, onManual: noop, onEdit: noop, onUpdate: noop,
    }));
    const elements = scanElements(html);
    const photo = requireElement(elements,
      (el) => el.name === "input" && el.attrs.get("type") === "file", "file input");
    const details = requireElement(elements,
      (el) => el.name === "details" && elements.some((child) => child.name === "textarea" && inside(child, el)),
      "details containing QR paste");
    const qr = requireElement(elements, (el) => el.name === "textarea" && inside(el, details), "QR textarea");

    expect(photo.start).toBeLessThan(qr.start);
    expect(details.attrs.has("open")).toBe(false);

    const visibleCopy = text(`${html.slice(0, details.start)} ${html.slice(details.end)}`);
    expect(visibleCopy).toMatch(/\bJPE?G\b/i);
    expect(visibleCopy).toMatch(/\bPNG\b/i);
    expect(visibleCopy).toMatch(/\b20\s*(?:Mi?B|Ми?Б)(?![\p{L}\p{N}])/iu);
    expect(visibleCopy).toMatch(/\bOpenAI\b/i);

    const manual = lang === "ru" ? /вручную|ручн/iu : /\bmanual(?:ly)?\b|\bby hand\b/i;
    expect(elements.some((el) =>
      (el.name === "button" || el.name === "a" || el.attrs.get("role") === "button") &&
      !inside(el, details) && manual.test(`${content(html, el)} ${el.attrs.get("aria-label") ?? ""}`),
    )).toBe(true);
  });
});

describe("receipt editor SSR", () => {
  it.each(languages)("keeps items and comment in the scroll region, before the sibling dock (%s)", (lang) => {
    const comment = "Fixture comment for containment";
    const html = renderToStaticMarkup(createElement(ReceiptEditor, {
      event, lang, draft: { ...draft, comment }, onBack: noop, onSaved: noop,
    }));
    const elements = scanElements(html);
    const scroll = requireElement(elements, byClass("receipt-scroll"), ".receipt-scroll");
    const dock = requireElement(elements, byClass("receipt-dock"), ".receipt-dock");

    expect(dock.parent === scroll.parent).toBe(true);
    expect(dock.start).toBeGreaterThan(scroll.end);
    expect(/\bTea\b/.test(content(html, scroll)) || elements.some((el) =>
      inside(el, scroll) && el.attrs.get("value") === "Tea",
    )).toBe(true);
    const commentControl = requireElement(elements, (el) =>
      (el.name === "textarea" && content(html, el) === comment) ||
      (el.name === "input" && el.attrs.get("value") === comment), "comment control");
    expect(inside(commentControl, scroll)).toBe(true);
  });
});

describe("reviewTotals", () => {
  it("compares a new receipt's full total to the shared total", () => {
    expect(reviewTotals(12345n, 8230n)).toStrictEqual({ from: 12345n, to: 8230n });
  });

  it("compares an existing receipt's saved total rather than its full total", () => {
    expect(reviewTotals(12345n, 8230n, 7000n)).toStrictEqual({ from: 7000n, to: 8230n });
  });

  it("omits from when a new receipt's full and shared totals are equal", () => {
    expect(reviewTotals(8230n, 8230n)).toStrictEqual({ to: 8230n });
  });

  it("omits from when the saved and shared totals agree even if the full total differs", () => {
    expect(reviewTotals(12345n, 8230n, 8230n)).toStrictEqual({ to: 8230n });
  });

  it("preserves a saved total of zero rather than falling back to full", () => {
    expect(reviewTotals(12345n, 8230n, 0n)).toStrictEqual({ from: 0n, to: 8230n });
  });

  it("preserves a shared total of zero", () => {
    expect(reviewTotals(12345n, 0n)).toStrictEqual({ from: 12345n, to: 0n });
  });
});
