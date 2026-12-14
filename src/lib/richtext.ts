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

export function renderRichMessage(body?: string, hasReply = false): string {
  const raw = body ?? "";
  const effective = hasReply ? stripReplyFallback(raw) : raw;
  return linkifyEscapedText(effective);
}
