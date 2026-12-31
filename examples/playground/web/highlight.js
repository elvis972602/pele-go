// Highlights text line by line. The tokens are approximate.
//
// A language has two functions. states returns a value for each line that
// depends on the lines before it, and tokenize returns the tokens of a line as
// [start, end, class].

function matcher(...parts) {
  const pattern = new RegExp(parts.map((part) => part.source).join("|"), "gu");
  return (line, start = 0) => {
    const tokens = [];
    pattern.lastIndex = start;
    for (let match; (match = pattern.exec(line)); ) {
      const kind = Object.keys(match.groups).find((name) => match.groups[name] !== undefined);
      tokens.push([match.index, pattern.lastIndex, kind]);
    }
    return tokens;
  };
}

const matchMermaid = matcher(
  /(?<comment>%%.*)/,
  /(?<string>"[^"]*"?)/,
  /(?<text>(?<=[[({|])[^[\](){}|"]+(?=[\])}|])|(?<=(?<!:):)[^:"]+$)/,
  /(?<constant>\b(?:TB|TD|BT|RL|LR)\b)/,
  /(?<number>\b\d[\d.]*\b)/,
  /(?<name>[\p{L}_][\p{L}\p{M}\p{N}_]*)/,
  /(?<punctuation>[^\s\p{L}\p{N}"]+?(?=[\s\p{L}\p{N}"[({|:]|%%|$))/,
);

const mermaidHeader = /^\s*[A-Za-z][\w-]*/;
const mermaidKeyword = new RegExp(
  "^\\s*(?:" +
    [
      "accDescr|accTitle|activate|actor|alt|and|autonumber|axis|axisFormat|bar|block|boundary|box|branch",
      "checkout|cherry-pick|class|classDef|click|columns|commit|component|container|critical|curve|dateFormat",
      "deactivate|direction|else|end|excludes|group|includes|junction|line|link|linkStyle|loop|merge",
      "namespace|note|Note|opt|option|par|participant|quadrant-[1-4]|rect|section|service|set|space|state",
      "style|subgraph|tickInterval|title|todayMarker|union|weekday|x-axis|y-axis",
    ].join("|") +
    ")(?![\\w-])",
);

export const mermaid = {
  // The state is true for the line that contains the diagram type.
  states(lines) {
    let found = false;
    let frontMatter = false;
    return lines.map((line) => {
      const content = line.trim();
      if (found || content === "" || content.startsWith("%%")) {
        return false;
      }
      if (content === "---") {
        frontMatter = !frontMatter;
        return false;
      }
      found = !frontMatter;
      return found;
    });
  },
  tokenize(line, isHeader) {
    const start = (isHeader ? mermaidHeader : mermaidKeyword).exec(line)?.[0] ?? "";
    const tokens = matchMermaid(line, start.length);
    if (start) {
      tokens.unshift([start.length - start.trimStart().length, start.length, "keyword"]);
    }
    return tokens;
  },
};

const matchCSS = matcher(
  /(?<comment>\/\*.*?(?:\*\/|$))/,
  /(?<string>"[^"]*"?|'[^']*'?)/,
  /(?<constant>#[\da-fA-F]{3,8}\b)/,
  /(?<name>[\w-]+(?=\s*:\s))/,
  /(?<keyword>[.#:@]+[\w-]+)/,
  /(?<number>(?<![\w-])-?[\d.]+(?:[a-z]+\b|%)?)/,
  /(?<plain>[\w-]+)/,
  /(?<punctuation>[{}();:,])/,
);

export const css = {
  // The state is true for lines that start in a comment.
  states(lines) {
    let comment = false;
    return lines.map((line) => {
      const state = comment;
      const open = line.lastIndexOf("/*");
      const close = line.lastIndexOf("*/");
      if (open >= 0 || close >= 0) {
        comment = open > close;
      }
      return state;
    });
  },
  tokenize(line, inComment) {
    if (!inComment) {
      return matchCSS(line);
    }
    const close = line.indexOf("*/");
    const end = close < 0 ? line.length : close + 2;
    return [[0, end, "comment"], ...matchCSS(line, end)];
  },
};

const matchSVG = matcher(
  /(?<name><\/?[\w:-]+|\/?>)/,
  /(?<punctuation>[\w:-]+=(?="))/,
  /(?<text>"[^"]*")/,
);

export const svg = {
  states: (lines) => lines.map(() => false),
  tokenize: (line) => matchSVG(line),
};

// Returns the part of a line that is in one of the ranges, or null. An empty
// range marks the character before it.
function markedPart(length, number, ranges) {
  for (const { start, end } of ranges) {
    if (number < start.line || number > end.line) {
      continue;
    }
    let from = number === start.line ? start.column - 1 : 0;
    const to = number === end.line ? end.column - 1 : length;
    if (from >= to) {
      from = to - 1;
    }
    return [Math.max(0, from), Math.max(0, Math.min(to, length))];
  }
  return null;
}

function append(parent, text, kind, marked) {
  if (!text) {
    return;
  }
  const span = document.createElement("span");
  span.className = marked ? `${kind} marked` : kind;
  span.textContent = text;
  parent.append(span);
}

function createRow({ line, state, mark }, language) {
  const row = document.createElement("div");
  row.className = mark ? "line invalid" : "line";
  const [from, to] = mark ?? [0, 0];
  const add = (a, b, kind) => {
    append(row, line.slice(a, Math.min(b, from)), kind, false);
    append(row, line.slice(Math.max(a, from), Math.min(b, to)), kind, true);
    append(row, line.slice(Math.max(a, to), b), kind, false);
  };
  let at = 0;
  for (const [a, b, kind] of language.tokenize(line, state)) {
    add(at, a, "plain");
    add(a, b, kind);
    at = b;
  }
  add(at, line.length, "plain");
  return row;
}

const isSame = (a, b) =>
  a.line === b.line && a.state === b.state && String(a.mark) === String(b.mark);

// Displays highlighted text in an element, with one child for each line.
export class Highlighter {
  #displayed = [];

  constructor(element, language) {
    this.element = element;
    this.language = language;
  }

  // Displays text and marks ranges, which have one-based lines and columns. Only
  // the rows between the first and the last changed line are replaced.
  update(text, ranges = []) {
    const { element, language } = this;
    const old = this.#displayed;
    const texts = text.split("\n");
    const states = language.states(texts);
    const lines = texts.map((line, index) => ({
      line,
      state: states[index],
      mark: markedPart(line.length, index + 1, ranges),
    }));

    const shorter = Math.min(lines.length, old.length);
    let start = 0;
    while (start < shorter && isSame(lines[start], old[start])) {
      start++;
    }
    let end = 0;
    while (end < shorter - start && isSame(lines.at(-1 - end), old.at(-1 - end))) {
      end++;
    }
    const range = document.createRange();
    range.setStart(element, start);
    range.setEnd(element, old.length - end);
    range.deleteContents();
    const rows = document.createDocumentFragment();
    rows.append(...lines.slice(start, lines.length - end).map((line) => createRow(line, language)));
    element.insertBefore(rows, element.children[start] ?? null);
    this.#displayed = lines;
  }
}
