import { describe, expect, it } from "vitest";

import { checkMarkdown, lineWords, markdownError, plainLine, safeHref } from "./markdown";

// The same table as the server's TestCheckMarkdown (backend internal/site/markdown_test.go), so both count
// and refuse alike.
describe("checkMarkdown", () => {
  it.each([
    ["plain text counts every letter", "Made with care.", "text", 15],
    ["marks do not count", "Made with **care**, worn *daily*.", "text", 27],
    ["a line may be bold and italic", "The House of *Western* Couture", "line", 28],
    ["lists and paragraphs", "Our pieces:\n\n- Cowboy hats\n- Leather belts", "text", 35],
    ["links count their words only", "See [the belt](/products/classic-leather-belt) and [us](https://www.instagram.com/norave.india)", "text", 19],
    ["an email address may be linked", "Write to <norave.india@gmail.com> or [us](mailto:norave.india@gmail.com)", "text", 37],
    ["pasted HTML counts as the words it shows", "Hi <b>there</b>", "text", 15],
    ["a line break is not a letter", "Made with\ncare", "text", 13],
  ] as const)("%s", (_, src, kind, visible) => {
    expect(checkMarkdown(src, kind)).toEqual({ visible, problem: null });
  });

  it.each([
    ["a link that runs code", "[x](javascript:alert(1))", "text", "goes somewhere the store cannot link to"],
    ["a plain http link", "[x](http://example.com)", "text", "goes somewhere the store cannot link to"],
    ["a link to another host by //", "[x](//evil.test)", "text", "goes somewhere the store cannot link to"],
    ["an http autolink", "<http://example.com>", "text", "goes somewhere the store cannot link to"],
    ["a heading in a text", "# Big\n\nWords", "text", "Take out the heading"],
    ["a picture", "![hat](https://x.test/h.png)", "text", "Take out the picture"],
    ["code by backticks", "Use `this`", "text", "Take out the code"],
    ["code by indent", "Words\n\n    indented", "text", "Take out the code"],
    ["a quote", "> quoted", "text", "Take out the quote"],
    ["a divider", "Up\n\n***\n\nDown", "text", "Take out the divider"],
    ["a link in a line", "New [season](/)", "line", "bold and italic only. Take out the link"],
    ["a list in a line", "1. First", "line", "bold and italic only. Take out the list"],
  ] as const)("refuses %s", (_, src, kind, says) => {
    expect(checkMarkdown(src, kind).problem).toContain(says);
  });
});

describe("markdownError", () => {
  it("counts the letters a shopper reads against the limit", () => {
    expect(markdownError(`**${"a".repeat(40)}**`, "line", "eyebrow", 40)).toBeNull();
    expect(markdownError("a".repeat(41), "line", "eyebrow", 40)).toBe("Keep the eyebrow to 40 characters or fewer. This is 41.");
  });
});

describe("a line and links", () => {
  it("keeps bold and italic words, even part of a word", () => {
    const words = lineWords("The House of *Western* **Cou**ture");
    expect(plainLine(words)).toBe("The House of Western Couture");
    expect(words[4]).toEqual([
      { text: "Cou", strong: true, em: false },
      { text: "ture", strong: false, em: false },
    ]);
  });

  it.each([
    ["/products/belt", "/products/belt"],
    ["mailto:norave.india@gmail.com", "mailto:norave.india@gmail.com"],
    ["//evil.test", ""],
    ["javascript:alert(1)", ""],
  ])("safeHref %s", (url, want) => expect(safeHref(url)).toBe(want));
});
