import { Canvas } from "./canvas.js";
import { Editor } from "./editor.js";
import { Highlighter, css as cssLanguage, mermaid, svg as svgLanguage } from "./highlight.js";
import { setupSplit } from "./split.js";

// A diagram that takes longer than this is stopped, in milliseconds.
const timeLimit = 10_000;

const element = (id) => document.getElementById(id);
const preview = element("preview");
const markup = element("markup");
const examples = element("examples");
const menu = element("menu");
const status = element("status");

const source = new Editor(element("source"), mermaid, sourceChanged);
const css = new Editor(element("css"), cssLanguage, cssChanged);

setupSplit(document.querySelector("main"), element("divider"));

let current = null; // the last result, if it contains a diagram without problems

// Renderer
//
// The worker renders one diagram at a time. Text that is entered in the meantime
// replaces the waiting text, so results arrive in order and the last one is
// always for the current text. The worker is replaced if it fails or takes too
// long.

let compiled;
let worker = null;
let ready = false;
let busy = false;
let waiting = null;
let timer = 0;

function startWorker() {
  ready = busy = false;
  const own = (worker = new Worker("worker.js"));
  own.onmessage = ({ data }) => {
    if (own !== worker) {
      return;
    }
    if (data === "ready") {
      ready = true;
    } else {
      clearTimeout(timer);
      busy = false;
      if (data.fatal) {
        restartWorker("The renderer failed and was restarted.", data.fatal);
      } else {
        show(data);
      }
    }
    renderNext();
  };
  own.onerror = (event) => {
    if (own === worker) {
      own.terminate();
      ready = false;
      showFailure("The renderer could not be started.", event.message);
    }
  };
  own.postMessage(compiled);
}

function restartWorker(message, detail) {
  worker.terminate();
  startWorker();
  showFailure(message, detail);
}

function render(text) {
  waiting = text;
  renderNext();
}

function renderNext() {
  if (!ready || busy || waiting === null) {
    return;
  }
  busy = true;
  timer = setTimeout(() => {
    restartWorker(`Rendering was stopped after ${timeLimit / 1000} seconds.`);
  }, timeLimit);
  worker.postMessage(waiting);
  waiting = null;
}

// Results
//
// The diagram is in a shadow tree, so that its CSS does not affect the page.

const stage = element("diagram");
const diagram = stage.attachShadow({ mode: "open" });
const layoutSheet = new CSSStyleSheet();
layoutSheet.replaceSync(
  "svg { display: block; max-width: none !important; width: var(--canvas-width) !important; height: var(--canvas-height) !important; } a { cursor: pointer; }",
);
const diagramSheet = new CSSStyleSheet();
diagram.adoptedStyleSheets = [layoutSheet, diagramSheet];

const canvas = new Canvas(preview, stage, ({ scale, minScale, maxScale, empty }) => {
  element("zoom").textContent = empty ? "" : `${Math.round(scale * 100)}%`;
  element("zoom-out").disabled = empty || scale <= minScale + 1e-6;
  element("zoom-in").disabled = empty || scale >= maxScale - 1e-6;
  element("actual").disabled = empty;
  element("fit").disabled = empty;
});

const markupRows = new Highlighter(markup.querySelector("pre"), svgLanguage);
let displayed = ""; // the SVG of the preview
let lastType = null;
let fitNext = true;

function show(result) {
  if (!source.value.trim()) {
    clear();
    return;
  }
  if (result.panic !== undefined) {
    showFailure("The renderer failed on this diagram.", result.panic);
    return;
  }
  const count = result.diagnostics.length;
  const problems = count === 1 ? "1 problem" : `${count} problems`;
  current = count === 0 ? result : null;
  showDiagnostics(result.diagnostics);
  if (result.svg === undefined) {
    showOutdated();
    setStatus("invalid", problems);
  } else {
    showSVG(result.svg, result.width, result.height, result.type);
    element("size").textContent = `${result.width} × ${result.height}`;
    if (count === 0) {
      setStatus("valid", `Valid ${result.type}`);
    } else {
      setStatus("invalid", `${problems}, partial preview`);
    }
  }
  const time = document.createElement("strong");
  time.textContent = `${result.time.toFixed(1)} ms`;
  element("time").replaceChildren("Rendered in ", time);
}

function showSVG(svg, width = 0, height = 0, type = null) {
  displayed = svg;
  // pele-go escapes the text of the diagram and filters links and styles.
  diagram.innerHTML = svg;
  for (const link of diagram.querySelectorAll("a")) {
    link.setAttribute("target", "_blank");
  }
  if (svg) {
    const shouldFit = fitNext || type !== lastType;
    fitNext = false;
    lastType = type;
    canvas.setSize(width, height, { fit: shouldFit });
  } else {
    fitNext = true;
    lastType = null;
    canvas.clear();
  }
  preview.classList.remove("outdated");
  markup.classList.remove("outdated");
  updateMarkup();
  updateButtons();
}

// Keeps the last diagram visible while the text cannot be rendered.
function showOutdated() {
  preview.classList.add("outdated");
  markup.classList.add("outdated");
  element("size").textContent = element("time").textContent = "";
  updateButtons();
}

function showFailure(message, detail) {
  current = null;
  showDiagnostics(detail ? [{ message: detail }] : []);
  showOutdated();
  setStatus("invalid", message);
}

function clear() {
  current = null;
  showDiagnostics([]);
  showSVG("");
  element("size").textContent = element("time").textContent = "";
  setStatus("empty", "Enter a diagram. Its type is detected from the text.");
}

function setStatus(state, text) {
  status.dataset.state = state;
  status.textContent = text;
}

function updateButtons() {
  element("copy").disabled = element("download").disabled = !current;
}

// Messages can contain text from the diagram and are never parsed as HTML.
function showDiagnostics(list) {
  element("diagnostics").replaceChildren(
    ...list.map(({ message, suggestion, start, end }) => {
      const item = document.createElement("li");
      const button = document.createElement("button");
      button.type = "button";
      const add = (name, text) => {
        const span = document.createElement("span");
        span.className = name;
        span.textContent = text;
        button.append(span);
      };
      if (start) {
        add("position", `${start.line}:${start.column}`);
        button.addEventListener("click", () => {
          selectView(element("input"), "mermaid");
          source.select({ start, end });
        });
      } else {
        button.disabled = true;
      }
      add("message", message);
      if (suggestion) {
        add("suggestion", suggestion);
      }
      item.append(button);
      return item;
    }),
  );
  source.mark(list.filter(({ start }) => start));
  source.revealCaret();
}

// Shows the SVG with a line for each element. Text elements are kept on one
// line, because white space in them is significant.
function updateMarkup() {
  if (element("output").dataset.view === "svg") {
    markupRows.update(indent(displayed));
  }
}

function indent(svg) {
  const lines = [];
  let depth = 0;
  for (const [part] of svg.matchAll(/<text\b.*?<\/text>|<(?:"[^"]*"|[^">])*>|[^<]+/gs)) {
    const isClosing = part.startsWith("</");
    if (isClosing) {
      depth--;
    }
    lines.push("  ".repeat(depth) + part);
    if (!isClosing && /^<(?!text\b)/.test(part) && !part.endsWith("/>")) {
      depth++;
    }
  }
  return lines.join("\n");
}

// Text
//
// The text is kept in the session storage, so that it is not lost when the page
// is reloaded.

let defaultCSS = "";
let changes = 0;

function store(name, value) {
  try {
    if (value === null) {
      sessionStorage.removeItem(name);
    } else {
      sessionStorage.setItem(name, value);
    }
  } catch {
    // Storage is blocked.
  }
}

function stored(name) {
  try {
    return sessionStorage.getItem(name);
  } catch {
    return null;
  }
}

function updateSource() {
  changes++;
  store("source", source.value);
  if (source.value.trim()) {
    render(source.value);
  } else {
    waiting = null;
    clear();
  }
}

function updateCSS() {
  const isDefault = css.value === defaultCSS;
  store("css", isDefault ? null : css.value);
  diagramSheet.replaceSync(css.value);
  element("reset").disabled = isDefault;
}

function setSource(text) {
  source.value = text;
  updateSource();
}

function setCSS(text) {
  css.value = text;
  updateCSS();
}

// Removes the text of a link from the address when it no longer matches.
function clearAddress() {
  if (location.hash) {
    history.replaceState(null, "", location.pathname + location.search);
  }
}

function sourceChanged() {
  clearAddress();
  updateSource();
}

function cssChanged() {
  clearAddress();
  updateCSS();
}

element("reset").addEventListener("click", () => {
  clearAddress();
  setCSS(defaultCSS);
});

// Examples

async function fetchText(path) {
  const response = await fetch(path);
  if (!response.ok) {
    throw new Error(`${path}: ${response.status} ${response.statusText}`);
  }
  return response.text();
}

async function loadExample(name) {
  const change = ++changes;
  try {
    const text = await fetchText(`examples/${name}.mmd`);
    // Another example was selected, or text was entered.
    if (change === changes) {
      fitNext = true;
      setSource(text);
    }
  } catch (error) {
    showFailure("The example could not be loaded.", String(error));
  }
}

menu.addEventListener("click", ({ target }) => {
  const { example } = target.dataset;
  if (example) {
    menu.hidePopover();
    clearAddress();
    loadExample(example);
  }
});

menu.addEventListener("toggle", ({ newState }) => {
  const isOpen = newState === "open";
  examples.setAttribute("aria-expanded", isOpen);
  if (isOpen) {
    const { left, bottom } = examples.getBoundingClientRect();
    const end = document.documentElement.clientWidth - menu.offsetWidth - 8;
    menu.style.left = `${Math.min(left, end) + scrollX}px`;
    menu.style.top = `${bottom + scrollY}px`;
    menu.firstElementChild.focus();
  }
});

menu.addEventListener("keydown", (event) => {
  const items = [...menu.children];
  const at = items.indexOf(document.activeElement);
  const next = {
    ArrowDown: (at + 1) % items.length,
    ArrowUp: (at - 1 + items.length) % items.length,
    Home: 0,
    End: items.length - 1,
  }[event.key];
  if (next !== undefined) {
    event.preventDefault();
    items[next].focus();
  }
});

// Links
//
// The text is in the fragment, which browsers do not send to the server. The
// source parameter is the same as in the playground of Pele.

function readAddress() {
  const parameters = new URLSearchParams(location.hash.slice(1));
  return { source: parameters.get("source"), css: parameters.get("css") };
}

async function copy(button, text, failure) {
  const label = button.querySelector("span");
  const original = (label.dataset.text ??= label.textContent);
  try {
    await navigator.clipboard.writeText(text);
    label.textContent = "Copied";
  } catch {
    label.textContent = failure;
  }
  button.classList.add("done");
  setTimeout(() => {
    label.textContent = original;
    button.classList.remove("done");
  }, 2000);
}

element("share").addEventListener("click", ({ currentTarget }) => {
  const parameters = new URLSearchParams({ source: source.value });
  if (css.value !== defaultCSS) {
    parameters.set("css", css.value);
  }
  history.replaceState(null, "", `#${parameters}`);
  copy(currentTarget, location.href, "Link is in the address bar");
});

element("copy").addEventListener("click", ({ currentTarget }) => {
  copy(currentTarget, current.svg, "Not allowed");
});

addEventListener("hashchange", () => {
  const link = readAddress();
  if (link.source !== null) {
    fitNext = true;
    setCSS(link.css ?? defaultCSS);
    setSource(link.source);
  }
});

// Download
//
// A file does not inherit the CSS of the page, so it is added to the SVG.

const escapes = { "&": "&amp;", "<": "&lt;", ">": "&gt;" };

element("download").addEventListener("click", () => {
  const { svg, type } = current;
  const { theme } = document.documentElement.dataset;
  const sheet = `.pele{color-scheme:${theme};background:var(--pele-bg)}\n${css.value}`;
  const style = `<style>${sheet.replace(/[&<>]/g, (character) => escapes[character])}</style>`;
  const root = svg.indexOf(">") + 1;
  const file = new Blob([svg.slice(0, root), style, svg.slice(root)], { type: "image/svg+xml" });
  const link = document.createElement("a");
  link.href = URL.createObjectURL(file);
  link.download = `${type}.svg`;
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 10_000);
});

// Views

function selectView(panel, view) {
  panel.dataset.view = view;
  for (const button of panel.querySelectorAll(".tabs button")) {
    button.setAttribute("aria-pressed", button.dataset.view === view);
  }
  if (panel.id === "output" && view === "diagram") {
    canvas.refresh();
  }
}

for (const button of document.querySelectorAll(".tabs button")) {
  button.addEventListener("click", () => {
    selectView(button.closest(".panel"), button.dataset.view);
    updateMarkup();
  });
}

element("zoom-out").addEventListener("click", () => canvas.zoomOut());
element("zoom-in").addEventListener("click", () => canvas.zoomIn());
element("actual").addEventListener("click", () => canvas.actualSize());
element("fit").addEventListener("click", () => canvas.fit());

element("theme").addEventListener("click", () => toggleTheme());

// Start

async function loadRenderer() {
  compiled = await WebAssembly.compileStreaming(fetch("pele.wasm"));
  startWorker();
}

async function loadText() {
  defaultCSS = await fetchText("diagram.css");
  const link = readAddress();
  setCSS((link.source === null ? stored("css") : link.css) ?? defaultCSS);
  const text = link.source ?? stored("source");
  if (text === null) {
    await loadExample("overview");
  } else {
    setSource(text);
  }
}

try {
  await Promise.all([loadText(), loadRenderer()]);
} catch (error) {
  showFailure("The playground could not be loaded.", String(error));
}
