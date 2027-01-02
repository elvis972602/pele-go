// Resizes two side-by-side panels separated by a draggable divider. The share
// of the first panel is kept in a CSS custom property on the container so media
// queries remain in control on narrow viewports.

const defaultRatio = 5 / 11;
const minPanelWidth = 320;
const storageKey = "pele-go-split";

function clamp(value, min, max) {
  return Math.min(Math.max(value, min), max);
}

function readStoredRatio() {
  try {
    const raw = localStorage.getItem(storageKey);
    if (raw === null) {
      return null;
    }
    const value = Number.parseFloat(raw);
    return Number.isFinite(value) && value > 0 && value < 1 ? value : null;
  } catch {
    return null;
  }
}

function writeStoredRatio(ratio) {
  try {
    if (ratio === null) {
      localStorage.removeItem(storageKey);
    } else {
      localStorage.setItem(storageKey, ratio.toFixed(4));
    }
  } catch {
    // Storage is blocked.
  }
}

// Wires pointer dragging, double-click reset and keyboard resizing on divider.
export function setupSplit(container, divider) {
  let ratio = readStoredRatio() ?? defaultRatio;

  const bounds = () => {
    const total = container.clientWidth;
    const handle = divider.offsetWidth;
    const available = total - handle;
    if (available <= 0) {
      return { available: 0, min: 0.2, max: 0.8 };
    }
    const minPx = Math.min(minPanelWidth, total * 0.4);
    const min = clamp(minPx / available, 0.1, 0.45);
    return { available, min, max: 1 - min };
  };

  const apply = (next, { persist = false } = {}) => {
    const { min, max } = bounds();
    ratio = clamp(next, min, max);
    container.style.setProperty("--split", String(ratio));
    divider.setAttribute("aria-valuemin", String(Math.round(min * 100)));
    divider.setAttribute("aria-valuemax", String(Math.round(max * 100)));
    divider.setAttribute("aria-valuenow", String(Math.round(ratio * 100)));
    if (persist) {
      writeStoredRatio(ratio);
    }
  };

  const reset = () => {
    writeStoredRatio(null);
    apply(defaultRatio);
  };

  apply(ratio);

  let drag = null;

  divider.addEventListener("pointerdown", (event) => {
    if (event.button !== 0) {
      return;
    }
    const { available } = bounds();
    if (available <= 0) {
      return;
    }
    event.preventDefault();
    divider.setPointerCapture(event.pointerId);
    const first = divider.previousElementSibling;
    drag = {
      id: event.pointerId,
      startX: event.clientX,
      startWidth: first.getBoundingClientRect().width,
      available,
    };
    divider.dataset.dragging = "";
    document.body.classList.add("resizing");
  });

  divider.addEventListener("pointermove", (event) => {
    if (!drag || event.pointerId !== drag.id) {
      return;
    }
    const width = drag.startWidth + (event.clientX - drag.startX);
    apply(width / drag.available);
  });

  const endDrag = (event) => {
    if (!drag || event.pointerId !== drag.id) {
      return;
    }
    drag = null;
    delete divider.dataset.dragging;
    document.body.classList.remove("resizing");
    writeStoredRatio(ratio);
  };

  divider.addEventListener("pointerup", endDrag);
  divider.addEventListener("pointercancel", endDrag);
  divider.addEventListener("dblclick", reset);

  divider.addEventListener("keydown", (event) => {
    const { min, max } = bounds();
    const step = event.shiftKey ? 0.05 : 0.02;
    if (event.key === "ArrowLeft") {
      event.preventDefault();
      apply(ratio - step, { persist: true });
    } else if (event.key === "ArrowRight") {
      event.preventDefault();
      apply(ratio + step, { persist: true });
    } else if (event.key === "Home") {
      event.preventDefault();
      apply(min, { persist: true });
    } else if (event.key === "End") {
      event.preventDefault();
      apply(max, { persist: true });
    } else if (event.key === "Enter" || event.key === "0") {
      event.preventDefault();
      reset();
    }
  });
}
