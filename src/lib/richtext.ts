const DROPPED_TAGS = new Set([
  "mx-reply",
  "script",
  "style",
  "iframe",
  "object",
  "embed",
  "svg",
  "math",
  "form",
  "input",
  "button",
  "textarea",
  "select",
  "link",
  "meta",
  "noscript",
]);

const ALLOWED_TAGS = new Set([
  "strong",
  "b",
  "em",
  "i",
  "del",
  "s",
  "u",
  "code",
  "pre",
  "blockquote",
  "br",
  "p",
  "ul",
  "ol",
  "li",
  "a",
  "span",
  "sup",
  "sub",
]);

const HEADING_TAGS = new Set(["h1", "h2", "h3", "h4", "h5", "h6"]);
const NO_LINKIFY_TAGS = new Set(["a", "code", "pre"]);
const URL_PATTERN = /https?:\/\/[^\s<]+/gi;
const TRAILING_PUNCT = /[.,;:!?'")\]}]/;

function escapeHtml(text: string): string {
  return text
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
}

function isSafeHref(raw: string | null): boolean {
  if (!raw) {
    return false;
  }
  const normalized = raw.replace(/[\u0000-\u0020]+/g, "").toLowerCase();
  return (
    normalized.startsWith("https://") ||
    normalized.startsWith("http://") ||
    normalized.startsWith("mailto:")
  );
}

function countChar(input: string, target: string): number {
  let count = 0;
  for (let i = 0; i < input.length; i += 1) {
    if (input[i] === target) {
      count += 1;
    }
  }
  return count;
}

function splitUrlTrailing(rawUrl: string): { url: string; trailing: string } {
  let url = rawUrl;
  let trailing = "";

  while (url.length > 0) {
    const last = url[url.length - 1];
    if (!last || !TRAILING_PUNCT.test(last)) {
      break;
    }
    if (last === ")" && countChar(url, "(") >= countChar(url, ")")) {
      break;
    }
    if (last === "]" && countChar(url, "[") >= countChar(url, "]")) {
      break;
    }
    if (last === "}" && countChar(url, "{") >= countChar(url, "}")) {
      break;
    }
    trailing = `${last}${trailing}`;
    url = url.slice(0, -1);
  }

  return { url, trailing };
}

function linkifyEscapedText(raw: string): string {
  URL_PATTERN.lastIndex = 0;
  let output = "";
  let cursor = 0;
  let match = URL_PATTERN.exec(raw);

  while (match !== null) {
    const start = match.index;
    const matched = match[0];
    if (start > cursor) {
      output += escapeHtml(raw.slice(cursor, start));
    }
    const { url, trailing } = splitUrlTrailing(matched);
    if (isSafeHref(url)) {
      const escapedUrl = escapeHtml(url);
      output += `<a href="${escapedUrl}" target="_blank" rel="noopener noreferrer">${escapedUrl}</a>`;
    } else {
      output += escapeHtml(url);
    }
    if (trailing) {
      output += escapeHtml(trailing);
    }
    cursor = start + matched.length;
    match = URL_PATTERN.exec(raw);
  }

  if (cursor < raw.length) {
    output += escapeHtml(raw.slice(cursor));
  }
  return output;
}

function serializeNode(node: Node, skipLinkify: boolean): string {
  if (node.nodeType === 3) {
    const text = node.nodeValue ?? "";
    return skipLinkify ? escapeHtml(text) : linkifyEscapedText(text);
  }
  if (node.nodeType !== 1) {
    return "";
  }

  const el = node as Element;
  const tag = el.tagName.toLowerCase();
  if (DROPPED_TAGS.has(tag)) {
    return "";
  }
  if (tag === "br") {
    return "<br>";
  }

  const nextSkip = skipLinkify || NO_LINKIFY_TAGS.has(tag);
  let children = "";
  for (const child of Array.from(el.childNodes)) {
    children += serializeNode(child, nextSkip);
  }

  if (HEADING_TAGS.has(tag)) {
    return children.trim().length > 0 ? `<p><strong>${children}</strong></p>` : "";
  }
  if (tag === "div") {
    return children.trim().length > 0 ? `<p>${children}</p>` : "";
  }
  if (tag === "a") {
    const href = el.getAttribute("href");
    if (isSafeHref(href) && href) {
      const safe = escapeHtml(href.trim());
      return `<a href="${safe}" target="_blank" rel="noopener noreferrer">${children}</a>`;
    }
    return children;
  }
  if (ALLOWED_TAGS.has(tag)) {
    return `<${tag}>${children}</${tag}>`;
  }
  return children;
}

export function stripReplyFallback(body: string): string {
  const normalized = body.replaceAll("\r\n", "\n");
  if (!normalized.startsWith(">")) {
    return body;
  }
  const lines = normalized.split("\n");
  let index = 0;
  while (index < lines.length) {
    const line = lines[index];
    if (line === undefined || !line.startsWith(">")) {
      break;
    }
    index += 1;
  }
  if (index === 0) {
    return body;
  }
  if (lines[index] === "") {
    index += 1;
  }
  const rest = lines.slice(index).join("\n");
  return rest.trim().length > 0 ? rest : body;
}

export function renderRichMessage(
  body?: string,
  formattedBody?: string,
  hasReply = false,
): string {
  if (
    formattedBody &&
    formattedBody.trim().length > 0 &&
    typeof DOMParser !== "undefined"
  ) {
    const doc = new DOMParser().parseFromString(formattedBody, "text/html");
    let html = "";
    for (const child of Array.from(doc.body.childNodes)) {
      html += serializeNode(child, false);
    }
    const cleaned = html
      .replace(/^(?:\s|<br>)+/i, "")
      .replace(/(?:\s|<br>)+$/i, "");
    if (cleaned.length > 0) {
      return cleaned;
    }
  }

  const raw = body ?? "";
  const effective = hasReply ? stripReplyFallback(raw) : raw;
  return linkifyEscapedText(effective);
}

function formatInlineMarkdown(
  segment: string,
  onChanged: () => void,
): string {
  const placeholders: string[] = [];
  const stash = (html: string): string => {
    const token = `\u0000MD${placeholders.length}\u0000`;
    placeholders.push(html);
    onChanged();
    return token;
  };

  let text = segment.replace(/`([^`\n]+)`/g, (_m, code: string) =>
    stash(`<code>${escapeHtml(code)}</code>`),
  );

  text = text.replace(
    /\[([^\]\n]+)\]\(([^)\s]+)\)/g,
    (full, label: string, href: string) => {
      if (!isSafeHref(href)) {
        return full;
      }
      return stash(
        `<a href="${escapeHtml(href.trim())}">${escapeHtml(label)}</a>`,
      );
    },
  );

  text = escapeHtml(text);

  text = text.replace(/\*\*(\S(?:.*?\S)?)\*\*/g, (_m, inner: string) => {
    onChanged();
    return `<strong>${inner}</strong>`;
  });

  text = text.replace(/~~(\S(?:.*?\S)?)~~/g, (_m, inner: string) => {
    onChanged();
    return `<del>${inner}</del>`;
  });

  text = text.replace(
    /(^|[^\w*])\*(\S(?:[^*\n]*?\S)?)\*(?=[^\w*]|$)/g,
    (_m, lead: string, inner: string) => {
      onChanged();
      return `${lead}<em>${inner}</em>`;
    },
  );

  for (let i = 0; i < placeholders.length; i += 1) {
    const value = placeholders[i] ?? "";
    text = text.replaceAll(`\u0000MD${i}\u0000`, value);
  }

  return text;
}

function formatTextBlock(block: string, onChanged: () => void): string {
  const lines = block.split("\n");
  const parts: string[] = [];
  let i = 0;

  while (i < lines.length) {
    const line = lines[i] ?? "";
    if (line.startsWith("> ")) {
      const quoted: string[] = [];
      while (i < lines.length) {
        const candidate = lines[i] ?? "";
        if (!candidate.startsWith("> ")) {
          break;
        }
        quoted.push(formatInlineMarkdown(candidate.slice(2), onChanged));
        i += 1;
      }
      onChanged();
      parts.push(`<blockquote>${quoted.join("<br>")}</blockquote>`);
      continue;
    }

    const plain: string[] = [];
    while (i < lines.length) {
      const candidate = lines[i] ?? "";
      if (candidate.startsWith("> ")) {
        break;
      }
      plain.push(formatInlineMarkdown(candidate, onChanged));
      i += 1;
    }
    parts.push(plain.join("<br>"));
  }

  return parts.join("");
}

export function markdownToMatrixHtml(raw: string): string | undefined {
  const normalized = raw.replaceAll("\r\n", "\n");
  let changed = false;
  const markChanged = (): void => {
    changed = true;
  };

  const fencePattern = /```[a-zA-Z0-9_-]*\n([\s\S]*?)```/g;
  const chunks: string[] = [];
  let cursor = 0;
  let match = fencePattern.exec(normalized);

  while (match !== null) {
    const start = match.index;
    const code = match[1] ?? "";
    if (start > cursor) {
      chunks.push(formatTextBlock(normalized.slice(cursor, start), markChanged));
    }
    markChanged();
    const trimmedCode = code.endsWith("\n") ? code.slice(0, -1) : code;
    chunks.push(`<pre><code>${escapeHtml(trimmedCode)}</code></pre>`);
    cursor = start + match[0].length;
    match = fencePattern.exec(normalized);
  }

  if (cursor < normalized.length) {
    chunks.push(formatTextBlock(normalized.slice(cursor), markChanged));
  }

  if (!changed) {
    return undefined;
  }
  return chunks.join("");
}
