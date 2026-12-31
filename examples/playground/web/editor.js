import { Highlighter } from "./highlight.js";

// Editor is a text area with highlighted text. root contains the text area and
// a pre element behind it, and scrolls both.
export class Editor {
  #ranges = [];

  constructor(root, language, onInput) {
    this.root = root;
    this.input = root.querySelector("textarea");
    this.rows = root.querySelector("pre");
    this.highlighter = new Highlighter(this.rows, language);
    this.input.addEventListener("input", () => {
      this.#update();
      this.revealCaret();
      onInput();
    });
  }

  get value() {
    return this.input.value;
  }

  set value(text) {
    this.input.value = text;
    this.input.setSelectionRange(0, 0);
    this.root.scrollTo(0, 0);
    this.#ranges = [];
    this.#update();
  }

  #update() {
    this.highlighter.update(this.value, this.#ranges);
  }

  // Marks ranges with one-based lines and columns. Columns are in UTF-16 code
  // units, like the offsets of a text area.
  mark(ranges) {
    this.#ranges = ranges;
    this.#update();
  }

  select({ start, end }) {
    const lines = this.value.split("\n");
    const offset = ({ line, column }) =>
      lines.slice(0, line - 1).reduce((sum, text) => sum + text.length + 1, 0) + column - 1;
    this.input.focus({ preventScroll: true });
    this.input.setSelectionRange(offset(start), offset(end));
    this.revealCaret();
  }

  // Scrolls to the caret after the text or the height of the editor has changed.
  // Browsers only scroll the text area, which has the size of its text.
  revealCaret() {
    if (document.activeElement !== this.input) {
      return;
    }
    const lines = this.value.slice(0, this.input.selectionEnd).split("\n");
    const row = this.rows.children[lines.length - 1];
    const caret = document.createRange();
    caret.selectNodeContents(row);
    caret.collapse(true);
    let column = lines.at(-1).length;
    const nodes = document.createTreeWalker(row, NodeFilter.SHOW_TEXT);
    while (column > 0 && nodes.nextNode()) {
      const { length } = nodes.currentNode;
      caret.setStart(nodes.currentNode, Math.min(column, length));
      caret.collapse(true);
      column -= length;
    }

    const { left, top } = this.root.getBoundingClientRect();
    const { clientWidth, clientHeight } = this.root;
    const line = row.getBoundingClientRect();
    const gutter = line.left - this.input.getBoundingClientRect().left;
    const x = caret.startOffset > 0 ? caret.getBoundingClientRect().left : line.left;
    const margin = 24;
    const distance = (from, to, min, max) => (from < min ? from - min : to > max ? to - max : 0);
    this.root.scrollBy(
      distance(x, x, left + gutter, left + clientWidth - margin),
      distance(line.top, line.bottom, top + margin, top + clientHeight - margin),
    );
  }
}
