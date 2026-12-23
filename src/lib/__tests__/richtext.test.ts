import { describe, expect, it } from "vitest";
import {
  highlightRichHtml,
  renderRichMessage,
  stripReplyFallback,
} from "../richtext";

describe("richtext", () => {
  it("formats bold, italic, strikethrough, inline code, and code blocks", () => {
    expect(renderRichMessage("**bold** *also* _italic_ ~~gone~~ ~old~")).toBe(
      "<strong>bold</strong> <strong>also</strong> <em>italic</em> <del>gone</del> <del>old</del>",
    );
    expect(renderRichMessage("run `npm test` now")).toBe(
      "run <code>npm test</code> now",
    );
    expect(renderRichMessage("```ts\nconst x = 1;\n```")).toBe(
      "<pre><code>const x = 1;</code></pre>",
    );
  });

  it("escapes HTML to prevent XSS", () => {
    const out = renderRichMessage('<script>alert("x")</script> & \'q\'');
    expect(out).not.toContain("<script>");
    expect(out).toBe(
      "&lt;script&gt;alert(&quot;x&quot;)&lt;/script&gt; &amp; &#39;q&#39;",
    );
  });

  it("linkifies safe http/https URLs and keeps trailing punctuation outside", () => {
    expect(renderRichMessage("See https://example.com/a(b).")).toBe(
      'See <a href="https://example.com/a(b)" target="_blank" rel="noopener noreferrer">https://example.com/a(b)</a>.',
    );
    expect(renderRichMessage("http://example.com")).toContain(
      'href="http://example.com"',
    );
  });

  it("does not linkify unsafe URL schemes", () => {
    const out = renderRichMessage("javascript:alert(1) data:text/html,<svg>");
    expect(out).not.toContain("<a ");
    expect(out).not.toContain("<svg>");
  });

  it("strips reply fallback lines only when remaining text is non-empty", () => {
    expect(stripReplyFallback("> quote line\n> second\n\nactual reply")).toBe(
      "actual reply",
    );
    expect(stripReplyFallback("> only quote")).toBe("> only quote");
    expect(stripReplyFallback("no quote")).toBe("no quote");
    expect(renderRichMessage("> quoted\n\n*hi*", true)).toBe(
      "<strong>hi</strong>",
    );
  });

  it("strips null bytes before tokenizing", () => {
    const out = renderRichMessage("a\u0000`code`\u0000b");
    expect(out).not.toContain("\u0000");
    expect(out).toBe("a<code>code</code>b");
  });

  it("highlights matches in rich HTML without corrupting tags or entities", () => {
    const html =
      '<a href="https://example.com/amp">amp &amp; test</a> <strong>Test</strong>';
    const highlighted = highlightRichHtml(html, "amp test");
    expect(highlighted).toContain('href="https://example.com/amp"');
    expect(highlighted).toContain("&amp;");
    expect(highlighted).toContain("<mark>amp</mark> &amp; <mark>test</mark>");
    expect(highlighted).toContain("<strong><mark>Test</mark></strong>");
  });

  it("returns original html when query is empty", () => {
    const html = "<strong>hello</strong>";
    expect(highlightRichHtml(html, "   ")).toBe(html);
  });
});
