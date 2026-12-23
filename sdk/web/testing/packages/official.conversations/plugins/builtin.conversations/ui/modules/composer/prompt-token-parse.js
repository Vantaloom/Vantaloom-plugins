const HEAD_COMMAND_REGEX = /^\/(?!(?:model|skill|command|canvas)(?:[:\s]|$))([A-Za-z][\w:.-]*)(?=\s|$)/;
const MODEL_COMMAND_REGEX = /^\/model:(?:"([^"]+)"|([^\s"]+))/;
const SKILL_COMMAND_REGEX = /(^|\s)\/skill:([a-zA-Z0-9_-]+)/;
const CANVAS_COMMAND_REGEX = /(^|\s)\/canvas:(?:"([^"]+)"|([^\s"，。！？；：、,;]+))/;
const COMMAND_TOKEN_REGEX = /(^|\s)\/command:([A-Za-z][A-Za-z0-9_-]*)/;
const QUOTED_FILE_REGEX = /(^|\s)@"([^"]+)"/;
const BARE_AT_REGEX = /(^|\s)@([^\s]+)/;
const ANCHORED_SKILL_REGEX = /^\/skill:([a-zA-Z0-9_-]+)/;
const ANCHORED_COMMAND_REGEX = /^\/command:([A-Za-z][A-Za-z0-9_-]*)/;
const ANCHORED_CANVAS_REGEX = /^\/canvas:(?:"([^"]+)"|([^\s"，。！？；：、,;]+))/;
const ANCHORED_QUOTED_FILE_REGEX = /^@"([^"]+)"/;
const ANCHORED_GIT_REGEX = /^@git:"([^"]+)"/;
function gitTokenRaw(repo, what) {
  const clean = (text) => text.replace(/"/g, "”");
  return `@git:"${clean(repo)}${what ? ` · ${clean(what)}` : ""}"`;
}
const ANCHORED_QUOTED_CHAT_REGEX = /^@chat:"([^"]+)"/;
function chatTokenRaw(conversationId, title) {
  const clean = (text) => text.replace(/[\r\n]+/g, " ").replace(/"/g, "”").trim();
  const cleanId = clean(conversationId);
  const cleanTitle = title ? clean(title) : "";
  if (!cleanTitle) return `@chat:${cleanId}`;
  return `@chat:"${cleanTitle} · ${cleanId}"`;
}
function fileTokenRaw(path, isFolder = false) {
  const clean = path.replace(/[\r\n]+/g, " ").replace(/"/g, "”").trim();
  if (!clean) return "";
  const sep = clean.includes("\\") ? "\\" : "/";
  const normalized = isFolder && !/[\\/]$/.test(clean) ? `${clean}${sep}` : clean;
  return `@"${normalized}"`;
}
const ANCHORED_BARE_AT_REGEX = /^@([^\s]+)/;
const ANCHORED_ATTACH_REGEX = /^\[((?:pic|file)_\d{1,3})\]/;
const ANCHORED_QUOTE_TOKEN_REGEX = /^\[(quote_\d{1,3})\]/;
const CHAT_REF_PREFIX = "chat:";
function isBareAtChipBody(body) {
  return body.startsWith(CHAT_REF_PREFIX) || body.includes("/") || body.includes("\\");
}
function pathDisplayName(path) {
  const trimmed = path.replace(/[\\/]+$/, "");
  const cut = Math.max(trimmed.lastIndexOf("/"), trimmed.lastIndexOf("\\"));
  const base = cut >= 0 ? trimmed.slice(cut + 1) : trimmed;
  return base || path;
}
function isFolderPath(path) {
  return /[\\/]$/.test(path);
}
function chatIdTail(id) {
  if (!id) return "会话";
  const parts = id.split("-").filter(Boolean);
  const tail = parts.length > 1 ? parts[parts.length - 1] ?? id : id;
  return tail.length > 12 ? tail.slice(-8) : tail;
}
function isWhitespaceChar(ch) {
  return /\s/.test(ch);
}
function parsePromptSegments(text) {
  const segments = [];
  let buffer = "";
  const flush = () => {
    if (buffer) {
      segments.push({ type: "text", text: buffer });
      buffer = "";
    }
  };
  let i = 0;
  const model = MODEL_COMMAND_REGEX.exec(text);
  const head = model ? null : HEAD_COMMAND_REGEX.exec(text);
  if (model) {
    segments.push({
      type: "token",
      kind: "model",
      raw: model[0],
      // 引号形态取组 1、裸形态取组 2——两者互斥。
      name: model[1] ?? model[2] ?? ""
    });
    i = model[0].length;
  }
  if (head) {
    segments.push({
      type: "token",
      kind: "slash-head",
      raw: head[0],
      name: head[1] ?? ""
    });
    i = head[0].length;
  }
  while (i < text.length) {
    const ch = text[i] ?? "";
    const prev = i === 0 ? "" : text[i - 1] ?? "";
    const boundary = i === 0 || isWhitespaceChar(prev);
    if (ch === "[") {
      const rest = text.slice(i);
      const attach = ANCHORED_ATTACH_REGEX.exec(rest);
      if (attach) {
        flush();
        segments.push({
          type: "token",
          kind: "attach",
          raw: attach[0],
          name: attach[1] ?? ""
        });
        i += attach[0].length;
        continue;
      }
      const quote = ANCHORED_QUOTE_TOKEN_REGEX.exec(rest);
      if (quote) {
        flush();
        segments.push({
          type: "token",
          kind: "quote",
          raw: quote[0],
          name: quote[1] ?? ""
        });
        i += quote[0].length;
        continue;
      }
    }
    if (boundary && ch === "/") {
      const canvas = ANCHORED_CANVAS_REGEX.exec(text.slice(i));
      if (canvas) {
        flush();
        segments.push({
          type: "token",
          kind: "canvas",
          raw: canvas[0],
          // 引号形态取组 1、裸形态取组 2——两者互斥，不会同时命中。
          name: canvas[1] ?? canvas[2] ?? ""
        });
        i += canvas[0].length;
        continue;
      }
      const m = ANCHORED_SKILL_REGEX.exec(text.slice(i));
      if (m) {
        flush();
        segments.push({
          type: "token",
          kind: "skill",
          raw: m[0],
          name: m[1] ?? ""
        });
        i += m[0].length;
        continue;
      }
      const command = ANCHORED_COMMAND_REGEX.exec(text.slice(i));
      if (command) {
        flush();
        segments.push({
          type: "token",
          kind: "command",
          raw: command[0],
          name: command[1] ?? ""
        });
        i += command[0].length;
        continue;
      }
    }
    if (boundary && ch === "@") {
      const rest = text.slice(i);
      const git = ANCHORED_GIT_REGEX.exec(rest);
      if (git) {
        const body = git[1] ?? "";
        const dot = body.indexOf(" · ");
        flush();
        segments.push({
          type: "token",
          kind: "git",
          raw: git[0],
          // chip 上只放「东西」；只有仓库名时就是仓库名。
          name: dot >= 0 ? body.slice(dot + 3) : body
        });
        i += git[0].length;
        continue;
      }
      const quotedChat = ANCHORED_QUOTED_CHAT_REGEX.exec(rest);
      if (quotedChat) {
        const body = quotedChat[1] ?? "";
        const dot = body.lastIndexOf(" · ");
        flush();
        segments.push({
          type: "token",
          kind: "chat",
          raw: quotedChat[0],
          name: dot > 0 ? body.slice(0, dot) : body
        });
        i += quotedChat[0].length;
        continue;
      }
      const quoted = ANCHORED_QUOTED_FILE_REGEX.exec(rest);
      if (quoted) {
        const path = quoted[1] ?? "";
        flush();
        segments.push({
          type: "token",
          kind: "file",
          raw: quoted[0],
          name: pathDisplayName(path)
        });
        i += quoted[0].length;
        continue;
      }
      const bare = ANCHORED_BARE_AT_REGEX.exec(rest);
      if (bare) {
        const body = bare[1] ?? "";
        if (body.startsWith(CHAT_REF_PREFIX)) {
          flush();
          segments.push({
            type: "token",
            kind: "chat",
            raw: bare[0],
            name: body.slice(CHAT_REF_PREFIX.length)
          });
          i += bare[0].length;
          continue;
        }
        if (isBareAtChipBody(body)) {
          flush();
          segments.push({
            type: "token",
            kind: "file",
            raw: bare[0],
            name: pathDisplayName(body)
          });
          i += bare[0].length;
          continue;
        }
      }
    }
    buffer += ch;
    i += 1;
  }
  flush();
  return segments;
}
function tokenNeedsTrailingDelimiter(segment) {
  const raw = segment.raw.trim();
  switch (segment.kind) {
    case "attach":
    case "quote":
    case "git":
      return false;
    case "file":
      return !raw.startsWith('@"');
    case "chat":
      return !raw.startsWith('@chat:"');
    case "canvas":
      return !raw.startsWith('/canvas:"');
    case "model":
      return !raw.startsWith('/model:"');
    default:
      return true;
  }
}
function tokenNeedsLeadingBoundary(segment) {
  return segment.kind === "skill" || segment.kind === "command" || segment.kind === "canvas" || segment.kind === "file" || segment.kind === "chat" || segment.kind === "git";
}
function insertNeedsTrailingDelimiter(insert) {
  const segments = parsePromptSegments(insert);
  const only = segments.length === 1 ? segments[0] : void 0;
  if (!only || only.type !== "token") return true;
  return tokenNeedsTrailingDelimiter(only);
}
function absorbTokenDelimiters(segments) {
  const out = segments.map((segment) => ({ ...segment }));
  for (let index = 0; index < out.length; index += 1) {
    const segment = out[index];
    if (!segment || segment.type !== "token") continue;
    const next = out[index + 1];
    if (tokenNeedsTrailingDelimiter(segment) && !segment.raw.endsWith(" ") && next?.type === "text" && next.text.startsWith(" ")) {
      segment.raw += " ";
      next.text = next.text.slice(1);
    }
    const prev = out[index - 1];
    if (tokenNeedsLeadingBoundary(segment) && !segment.raw.startsWith(" ") && prev?.type === "text" && prev.text.endsWith(" ")) {
      segment.raw = ` ${segment.raw}`;
      prev.text = prev.text.slice(0, -1);
    }
  }
  return out.filter((segment) => segment.type !== "text" || segment.text !== "");
}
function tokenSegmentMark(segment) {
  switch (segment.kind) {
    case "slash-head":
      return "/";
    case "model":
    case "skill":
    case "command":
    case "attach":
    case "quote":
      return "#";
    default:
      return "@";
  }
}
function tokenSegmentNamespaceLabel(kind) {
  switch (kind) {
    case "canvas":
      return "画布:";
    case "skill":
      return "技能:";
    case "command":
      return "命令:";
    case "model":
      return "模型:";
    case "git":
      return "Git:";
    default:
      return "";
  }
}
function tokenSegmentTone(segment) {
  return segment.kind === "slash-head" || segment.kind === "model" || segment.kind === "skill" || segment.kind === "command" ? "command" : "reference";
}
export {
  BARE_AT_REGEX,
  CANVAS_COMMAND_REGEX,
  CHAT_REF_PREFIX,
  COMMAND_TOKEN_REGEX,
  HEAD_COMMAND_REGEX,
  MODEL_COMMAND_REGEX,
  QUOTED_FILE_REGEX,
  SKILL_COMMAND_REGEX,
  absorbTokenDelimiters,
  chatIdTail,
  chatTokenRaw,
  fileTokenRaw,
  gitTokenRaw,
  insertNeedsTrailingDelimiter,
  isBareAtChipBody,
  isFolderPath,
  parsePromptSegments,
  pathDisplayName,
  tokenNeedsLeadingBoundary,
  tokenNeedsTrailingDelimiter,
  tokenSegmentMark,
  tokenSegmentNamespaceLabel,
  tokenSegmentTone
};
