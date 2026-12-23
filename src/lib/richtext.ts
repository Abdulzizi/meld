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
  const raw = (body ?? "").replaceAll("\u0000", "");
  const effective = hasReply ? stripReplyFallback(raw) : raw;
  const tokens: string[] = [];
  const stash = (html: string): string => {
    const id = tokens.length;
    tokens.push(html);
    return `\u0000${id}\u0000`;
  };

  let text = effective.replace(/```(?:[^\n`]*\n)?([\s\S]*?)```/g, (_, code: string) =>
    stash(`<pre><code>${escapeHtml(code.replace(/\n$/, ""))}</code></pre>`),
  );

  text = text.replace(/`([^`\n]+)`/g, (_, code: string) =>
    stash(`<code>${escapeHtml(code)}</code>`),
  );

  URL_PATTERN.lastIndex = 0;
  let linkified = "";
  let cursor = 0;
  let match = URL_PATTERN.exec(text);
  while (match !== null) {
    const start = match.index;
    const matched = match[0];
    if (start > cursor) {
      linkified += escapeHtml(text.slice(cursor, start));
    }
    const { url, trailing } = splitUrlTrailing(matched);
    if (isSafeHref(url)) {
      const escapedUrl = escapeHtml(url);
      linkified += stash(
        `<a href="${escapedUrl}" target="_blank" rel="noopener noreferrer">${escapedUrl}</a>`,
      );
    } else {
      linkified += escapeHtml(url);
    }
    if (trailing) {
      linkified += escapeHtml(trailing);
    }
    cursor = start + matched.length;
    match = URL_PATTERN.exec(text);
  }
  if (cursor < text.length) {
    linkified += escapeHtml(text.slice(cursor));
  }

  let formatted = linkified;
  formatted = formatted.replace(
    /\*\*([^\n*][\s\S]*?[^\n*]|[^\n*])\*\*/g,
    "<strong>$1</strong>",
  );
  formatted = formatted.replace(
    /(?<![\p{L}\p{N}*])\*([^\s*](?:[^*\n]*[^\s*])?)\*(?![\p{L}\p{N}*])/gu,
    "<strong>$1</strong>",
  );
  formatted = formatted.replace(
    /(?<![\p{L}\p{N}_])_([^\s_](?:[^_\n]*[^\s_])?)_(?![\p{L}\p{N}_])/gu,
    "<em>$1</em>",
  );
  formatted = formatted.replace(
    /~~([^\n~][\s\S]*?[^\n~]|[^\n~])~~/g,
    "<del>$1</del>",
  );
  formatted = formatted.replace(
    /(?<![\p{L}\p{N}~])~([^\s~](?:[^~\n]*[^\s~])?)~(?![\p{L}\p{N}~])/gu,
    "<del>$1</del>",
  );

  for (let i = tokens.length - 1; i >= 0; i -= 1) {
    formatted = formatted.replaceAll(`\u0000${i}\u0000`, tokens[i] ?? "");
  }
  return formatted;
}

export function highlightRichHtml(html: string, query: string): string {
  const terms = query
    .trim()
    .split(/\s+/)
    .filter((t) => t.length > 0);
  if (terms.length === 0 || !html) {
    return html;
  }
  const escaped = terms.map((t) => t.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"));
  const re = new RegExp(`(${escaped.join("|")})`, "gi");
  return html
    .split(/(<[^>]+>)/g)
    .map((chunk) => {
      if (!chunk || chunk.startsWith("<")) {
        return chunk;
      }
      return chunk
        .split(/(&[a-zA-Z0-9#]+;)/g)
        .map((part) => {
          if (!part || (part.startsWith("&") && part.endsWith(";"))) {
            return part;
          }
          return part.replace(re, "<mark>$1</mark>");
        })
        .join("");
    })
    .join("");
}
