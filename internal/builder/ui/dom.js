// Small helpers for building the page: elements, icons, messages.

export const $ = sel => document.querySelector(sel);

// h makes an element: properties (on… are listeners, class and data go where they belong)
// and children; null and false among them are left out.
export function h(tag, props = {}, ...kids) {
  const node = document.createElement(tag);
  for (const [k, v] of Object.entries(props)) {
    if (v === undefined || v === null || v === false) continue;
    if (k === "class") node.className = v;
    else if (k === "data") Object.assign(node.dataset, v);
    else if (k.startsWith("on")) node.addEventListener(k.slice(2), v);
    else if (k in node) node[k] = v;
    else node.setAttribute(k, v === true ? "" : v);
  }
  node.append(...kids.flat().filter(x => x !== null && x !== undefined && x !== false));
  return node;
}

export const button = (text, onclick, props = {}) => h("button", { type: "button", onclick, ...props }, text);

// Icons are drawn on a 24 × 24 grid with one stroke width.
const ICONS = {
  add: "M12 5v14M5 12h14",
  undo: "M9 7 4 12l5 5M4 12h10a5 5 0 0 1 5 5v1",
  redo: "m15 7 5 5-5 5M20 12H10a5 5 0 0 0-5 5v1",
  trash: "M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v5M14 11v5",
  copy: "M9 9h11v11H9zM5 15H4V4h11v1",
  fill: "M9 4H4v5M15 4h5v5M9 20H4v-5M15 20h5v-5",
  close: "M6 6l12 12M18 6 6 18",
  search: "M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14ZM16 16l4 4",
  wand: "M5 19 15 9M13 7l4 4 1-1-4-4zM19 13v4M17 15h4M7 3v4M5 5h4",
  reload: "M19 8a8 8 0 1 0 1 6M20 4v5h-5",
  day: "M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8ZM12 2v2M12 20v2M2 12h2M20 12h2M5 5l1.5 1.5M17.5 17.5 19 19M19 5l-1.5 1.5M6.5 17.5 5 19",
  night: "M20 14.5A8.5 8.5 0 0 1 9.5 4a8.5 8.5 0 1 0 10.5 10.5Z",
  eye: "M2 12s4-6.5 10-6.5S22 12 22 12s-4 6.5-10 6.5S2 12 2 12ZM12 9.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5Z",
  hide: "M4 4l16 16M7 7.5C4 9.200 2 12 2 12s4 6.5 10 6.5c1.5 0 2.900-.4 4.100-1M10 5.700c.6-.1 1.300-.2 2-.2 6 0 10 6.5 10 6.5s-.9 1.5-2.5 3",
  check: "m5 12.5 4.5 4.5L19 7.5",
  warn: "M12 4 2.5 20h19zM12 10v4.5M12 17.5v.1",
  pin: "M12 21s7-6.200 7-11.5a7 7 0 0 0-14 0C5 14.800 12 21 12 21ZM12 7a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5Z",
  page: "M6 3h12v18H6zM9 8h6M9 12h6M9 16h3",
  screen: "M4 5h16v12H4zM9 21h6M12 17v4",
  up: "m6 14 6-6 6 6",
  down: "m6 10 6 6 6-6",
  left: "m14 6-6 6 6 6",
  right: "m10 6 6 6-6 6",
  minus: "M5 12h14",
};

export function icon(name) {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("class", "icon");
  svg.setAttribute("aria-hidden", "true");
  const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
  path.setAttribute("d", ICONS[name]);
  svg.append(path);
  return svg;
}

// iconButton shows only an icon; label is its name for the tooltip and for screen readers.
export function iconButton(name, label, onclick, props = {}) {
  return h("button", { type: "button", class: "round", title: label, "aria-label": label.replace(/ \(.*\)$/, ""), onclick, ...props }, icon(name));
}

// calm: the system asks for less motion.
export const calm = () => window.matchMedia("(prefers-reduced-motion: reduce)").matches;

// narrow: a phone or small tablet, where gallery and settings are sheets. The same as in
// style.css.
const small = () => window.matchMedia("(max-width: 900px), (max-height: 500px)");
export const narrow = () => small().matches;
export const onNarrow = fn => small().addEventListener("change", fn);

// say is for screen readers: what the keyboard has just done.
export const say = text => ($("#said").textContent = text);

let toastTimer = 0;

const hideToast = () => ($("#toast").hidden = true);

// toast says something for a few seconds at the bottom; action is an optional [label, fn].
export function toast(text, action) {
  const box = $("#toast");
  clearTimeout(toastTimer);
  box.replaceChildren(h("span", {}, text), ...(action ? [button(action[0], () => { hideToast(); action[1](); })] : []));
  box.hidden = false;
  toastTimer = setTimeout(hideToast, action ? 9000 : 5000);
}

// endOffer takes away a message with a button: after another edit "Undo" would undo that one.
export function endOffer() {
  if (!$("#toast button")) return;
  $("#toast").replaceChildren();
  hideToast();
}
