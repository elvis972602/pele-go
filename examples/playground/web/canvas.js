// Canvas displays a diagram that can be moved and zoomed. The SVG is sized to
// its scaled dimensions so vector shapes stay sharp at any zoom level, and the
// dot grid moves with the center of the diagram.

const minScale = 0.1;
const maxScale = 8;
const margin = 32;
const zoomStep = 1.25;
const dotStep = 24;
const dragThreshold = 3;
const wheelGestureGap = 150;

function isLink(event) {
  return event.composedPath().some((node) => node instanceof Element && node.localName === "a");
}

function isMouseWheel(event) {
  if (event.deltaMode !== 0) {
    return true;
  }
  if (event.deltaX !== 0) {
    return false;
  }
  const dy = Math.abs(event.deltaY);
  if (dy >= 50 && (dy % 100 === 0 || dy % 120 === 0)) {
    return true;
  }
  return (
    typeof event.wheelDeltaY === "number" &&
    event.wheelDeltaY !== 0 &&
    Math.abs(event.wheelDeltaY) % 120 === 0
  );
}

export class Canvas {
  #scale = 1;
  #x = 0;
  #y = 0;
  #width = 0;
  #height = 0;
  #empty = true;
  #fitted = true;
  #fitPending = false;

  #pointers = new Map();
  #drag = null;
  #pinch = null;
  #suppressClick = false;
  #wheelMode = null;
  #lastWheel = 0;

  constructor(viewport, stage, onChange) {
    this.viewport = viewport;
    this.stage = stage;
    this.onChange = onChange;

    this.#bindPointer();
    this.#bindWheel();
    this.#bindKeyboard();

    new ResizeObserver(() => this.refresh()).observe(viewport);
    this.#apply();
  }

  get scale() {
    return this.#scale;
  }

  // Updates the natural size of the diagram. When fit is true, or the diagram
  // was already fitted, it is fitted to the viewport; otherwise the current
  // zoom and position are preserved while editing.
  setSize(width, height, { fit = false } = {}) {
    if (!(width > 0 && height > 0)) {
      this.clear();
      return;
    }
    this.#width = width;
    this.#height = height;
    this.#empty = false;
    if (fit || this.#fitted) {
      this.fit();
    } else {
      this.#apply();
    }
  }

  clear() {
    this.#width = 0;
    this.#height = 0;
    this.#empty = true;
    this.#fitted = true;
    this.#fitPending = false;
    this.#scale = 1;
    this.#x = 0;
    this.#y = 0;
    this.#apply();
  }

  // Fits the whole diagram in the middle of the canvas without enlarging small
  // diagrams past their natural size.
  fit() {
    if (this.#empty) {
      return;
    }
    const roomW = this.viewport.clientWidth;
    const roomH = this.viewport.clientHeight;
    if (roomW <= 0 || roomH <= 0) {
      this.#fitted = true;
      this.#fitPending = true;
      this.#apply();
      return;
    }
    this.#fitted = true;
    this.#fitPending = false;
    const scale = Math.max(
      Math.min((roomW - 2 * margin) / this.#width, (roomH - 2 * margin) / this.#height, 1),
      minScale,
    );
    this.#scale = scale;
    this.#x = (roomW - this.#width * scale) / 2;
    this.#y = (roomH - this.#height * scale) / 2;
    this.#apply();
  }

  // Shows the diagram at 100%, keeping the center of the viewport fixed. If it
  // is already at 100%, centers the diagram in the viewport.
  actualSize() {
    if (this.#empty) {
      return;
    }
    const roomW = this.viewport.clientWidth;
    const roomH = this.viewport.clientHeight;
    if (Math.abs(this.#scale - 1) < 1e-6) {
      this.#x = (roomW - this.#width) / 2;
      this.#y = (roomH - this.#height) / 2;
      this.#fitted = false;
      this.#fitPending = false;
      this.#apply();
      return;
    }
    this.zoom(1 / this.#scale, roomW / 2, roomH / 2);
  }

  // Scales by factor while keeping the point (cx, cy) in the viewport fixed.
  zoom(factor, cx, cy) {
    if (this.#empty || !Number.isFinite(factor) || factor <= 0) {
      return;
    }
    const next = Math.min(Math.max(this.#scale * factor, minScale), maxScale);
    const ratio = next / this.#scale;
    if (ratio === 1) {
      return;
    }
    this.#scale = next;
    this.#x = cx - (cx - this.#x) * ratio;
    this.#y = cy - (cy - this.#y) * ratio;
    this.#fitted = false;
    this.#fitPending = false;
    this.#apply();
  }

  zoomIn() {
    this.zoom(zoomStep, this.viewport.clientWidth / 2, this.viewport.clientHeight / 2);
  }

  zoomOut() {
    this.zoom(1 / zoomStep, this.viewport.clientWidth / 2, this.viewport.clientHeight / 2);
  }

  pan(dx, dy) {
    if (this.#empty) {
      return;
    }
    this.#x += dx;
    this.#y += dy;
    this.#fitted = false;
    this.#fitPending = false;
    this.#apply();
  }

  // Re-applies layout after the viewport is resized or becomes visible.
  refresh() {
    if (!this.#empty && (this.#fitPending || this.#fitted)) {
      this.fit();
    } else {
      this.#apply();
    }
  }

  #apply() {
    const { viewport, stage } = this;
    viewport.toggleAttribute("data-empty", this.#empty);
    if (this.#empty) {
      stage.style.transform = "";
      stage.style.removeProperty("--canvas-width");
      stage.style.removeProperty("--canvas-height");
    } else {
      stage.style.transform = `translate(${this.#x}px, ${this.#y}px)`;
      stage.style.setProperty("--canvas-width", `${this.#width * this.#scale}px`);
      stage.style.setProperty("--canvas-height", `${this.#height * this.#scale}px`);
    }

    const cx = this.#empty
      ? viewport.clientWidth / 2
      : this.#x + (this.#width * this.#scale) / 2;
    const cy = this.#empty
      ? viewport.clientHeight / 2
      : this.#y + (this.#height * this.#scale) / 2;
    viewport.style.backgroundPosition = `${cx - dotStep / 2}px ${cy - dotStep / 2}px`;

    this.onChange?.({
      scale: this.#scale,
      minScale,
      maxScale,
      empty: this.#empty,
    });
  }

  #pinchMetrics() {
    const [a, b] = [...this.#pointers.values()];
    return {
      dist: Math.hypot(b.x - a.x, b.y - a.y),
      midX: (a.x + b.x) / 2,
      midY: (a.y + b.y) / 2,
    };
  }

  #bindPointer() {
    const { viewport } = this;

    viewport.addEventListener("pointerdown", (event) => {
      if (this.#empty) {
        return;
      }
      if (event.pointerType === "mouse" && event.button !== 0 && event.button !== 1) {
        return;
      }
      this.#pointers.set(event.pointerId, { x: event.clientX, y: event.clientY });

      if (this.#pointers.size === 1) {
        this.#drag = {
          id: event.pointerId,
          startX: event.clientX,
          startY: event.clientY,
          originX: this.#x,
          originY: this.#y,
          active: false,
        };
      } else if (this.#pointers.size === 2) {
        if (this.#drag?.active) {
          delete viewport.dataset.dragging;
        }
        this.#drag = null;
        for (const id of this.#pointers.keys()) {
          try {
            viewport.setPointerCapture(id);
          } catch {
            // Pointer may already be captured or synthetic.
          }
        }
        this.#pinch = this.#pinchMetrics();
      }
    });

    viewport.addEventListener("pointermove", (event) => {
      if (!this.#pointers.has(event.pointerId)) {
        return;
      }
      this.#pointers.set(event.pointerId, { x: event.clientX, y: event.clientY });

      if (this.#pinch && this.#pointers.size >= 2) {
        const next = this.#pinchMetrics();
        this.pan(next.midX - this.#pinch.midX, next.midY - this.#pinch.midY);
        if (this.#pinch.dist > 0 && next.dist > 0) {
          const rect = viewport.getBoundingClientRect();
          this.zoom(next.dist / this.#pinch.dist, next.midX - rect.left, next.midY - rect.top);
        }
        this.#pinch = next;
        return;
      }

      if (this.#drag && event.pointerId === this.#drag.id) {
        const dx = event.clientX - this.#drag.startX;
        const dy = event.clientY - this.#drag.startY;
        if (!this.#drag.active && Math.hypot(dx, dy) >= dragThreshold) {
          this.#drag.active = true;
          try {
            viewport.setPointerCapture(event.pointerId);
          } catch {
            // Ignore capture errors on synthetic events.
          }
          viewport.dataset.dragging = "";
        }
        if (this.#drag.active) {
          this.#x = this.#drag.originX + dx;
          this.#y = this.#drag.originY + dy;
          this.#fitted = false;
          this.#fitPending = false;
          this.#apply();
        }
      }
    });

    const endPointer = (event) => {
      if (!this.#pointers.has(event.pointerId)) {
        return;
      }
      this.#pointers.delete(event.pointerId);

      if (this.#drag && event.pointerId === this.#drag.id) {
        if (this.#drag.active) {
          this.#suppressClick = true;
          setTimeout(() => {
            this.#suppressClick = false;
          }, 0);
          delete viewport.dataset.dragging;
        }
        this.#drag = null;
      }

      if (this.#pinch && this.#pointers.size < 2) {
        this.#pinch = null;
        if (this.#pointers.size === 1) {
          const [[id, point]] = this.#pointers.entries();
          this.#drag = {
            id,
            startX: point.x,
            startY: point.y,
            originX: this.#x,
            originY: this.#y,
            active: true,
          };
          viewport.dataset.dragging = "";
        }
      }
    };

    viewport.addEventListener("pointerup", endPointer);
    viewport.addEventListener("pointercancel", endPointer);

    // Suppress link clicks immediately after a drag gesture.
    viewport.addEventListener(
      "click",
      (event) => {
        if (this.#suppressClick) {
          event.preventDefault();
          event.stopPropagation();
          this.#suppressClick = false;
        }
      },
      true,
    );

    viewport.addEventListener("dblclick", (event) => {
      if (this.#empty || this.#suppressClick || isLink(event)) {
        return;
      }
      if (!this.#fitted) {
        this.fit();
        return;
      }
      const rect = viewport.getBoundingClientRect();
      const target = this.#scale < 1 ? 1 : 2;
      this.zoom(target / this.#scale, event.clientX - rect.left, event.clientY - rect.top);
    });
  }

  #bindWheel() {
    const { viewport } = this;

    // Prevent Safari page zoom during trackpad pinch; wheel handles the zoom.
    const blockGesture = (event) => event.preventDefault();
    viewport.addEventListener("gesturestart", blockGesture);
    viewport.addEventListener("gesturechange", blockGesture);

    viewport.addEventListener(
      "wheel",
      (event) => {
        if (this.#empty) {
          return;
        }
        event.preventDefault();

        let dx = event.deltaX;
        let dy = event.deltaY;
        if (event.deltaMode === WheelEvent.DOM_DELTA_LINE) {
          dx *= 24;
          dy *= 24;
        } else if (event.deltaMode === WheelEvent.DOM_DELTA_PAGE) {
          dx *= viewport.clientWidth;
          dy *= viewport.clientHeight;
        }

        const rect = viewport.getBoundingClientRect();
        const px = event.clientX - rect.left;
        const py = event.clientY - rect.top;

        if (event.ctrlKey || event.metaKey) {
          this.#wheelMode = "zoom";
          this.#lastWheel = event.timeStamp;
          const sensitivity = Math.abs(dy) < 50 ? 120 : 300;
          this.zoom(Math.exp(-dy / sensitivity), px, py);
          return;
        }

        if (event.shiftKey && dx === 0) {
          this.pan(-dy, 0);
          return;
        }

        if (event.timeStamp - this.#lastWheel > wheelGestureGap) {
          this.#wheelMode = isMouseWheel(event) ? "zoom" : "pan";
        }
        this.#lastWheel = event.timeStamp;

        if (this.#wheelMode === "zoom") {
          this.zoom(Math.exp(-dy / 300), px, py);
        } else {
          this.pan(-dx, -dy);
        }
      },
      { passive: false },
    );
  }

  #bindKeyboard() {
    this.viewport.addEventListener("keydown", (event) => {
      if (this.#empty || event.ctrlKey || event.metaKey || event.altKey) {
        return;
      }
      const step = event.shiftKey ? 120 : 48;
      switch (event.key) {
        case "+":
        case "=":
          event.preventDefault();
          this.zoomIn();
          break;
        case "-":
        case "_":
          event.preventDefault();
          this.zoomOut();
          break;
        case "0":
          event.preventDefault();
          this.fit();
          break;
        case "1":
          event.preventDefault();
          this.actualSize();
          break;
        case "ArrowUp":
          event.preventDefault();
          this.pan(0, step);
          break;
        case "ArrowDown":
          event.preventDefault();
          this.pan(0, -step);
          break;
        case "ArrowLeft":
          event.preventDefault();
          this.pan(step, 0);
          break;
        case "ArrowRight":
          event.preventDefault();
          this.pan(-step, 0);
          break;
      }
    });
  }
}
