// The panel in its frame: the page picture, the tiles on it, the bar at the selected tile.
//
// At rest the page picture shows everything and the tiles are only outlines. While tiles
// move (body.arranging) each one carries its own cut-out of the last preview, so it can
// slide to its new place at once; the next preview takes over from there.
import { $, h, icon, iconButton, narrow, toast } from "./dom.js";
import { state, modules, metaOf, titleOf, page, panel, grid, cells, rectOf, select, removeTile, duplicateTile, applyCells, roomAround, undo, onChange } from "./state.js";
import { cut, sample, isShown, onPreview, drawSoon } from "./preview.js";
import { bestFree } from "./grid.js";
import { question } from "./form.js";
import { effective } from "./style.js";
import { inkCss, lookSwatches } from "./look.js";
import { liftTile } from "./drag.js";
import { picture, openGallery } from "./gallery.js";
import { askFor } from "./inspector.js";

export const EDGES = ["n", "s", "e", "w", "ne", "nw", "se", "sw"];
const VIEWS = ["wall", "real", "pixels"];
export const view = { mode: "wall", scale: 1 };

const tiles = new Map(); // id → element

export const tileOf = i => tiles.get(state.ids[i]);

// ---------- size ----------

// layout sizes the frame and the page for the view: on the wall as large as it fits, in
// real size as on a desk (a CSS inch), or one screen pixel for each of the panel's.
function layout() {
  const p = page(), stage = $("#stage"), css = getComputedStyle(stage);
  const w = stage.clientWidth - parseFloat(css.paddingLeft) - parseFloat(css.paddingRight);
  const tall = stage.clientHeight - parseFloat(css.paddingTop) - parseFloat(css.paddingBottom);
  // the frame grows with the panel: 9 % of its width on every side
  const fit = Math.min(w / (p.pageW * 1.18), tall / (p.pageH + p.pageW * 0.18));
  const inches = panel()?.inches || 7.5;
  view.scale = Math.max(0.1, { wall: fit, real: (inches * 96) / Math.hypot(p.pageW, p.pageH), pixels: 1 }[view.mode]);
  const el = $("#page");
  el.style.width = `${p.pageW * view.scale}px`;
  el.style.height = `${p.pageH * view.scale}px`;
  $("#frame").style.setProperty("--unit", `${p.pageW * view.scale * 0.01}px`);
  const area = $("#tiles");
  area.style.height = `${p.areaH * view.scale}px`;
  area.style.setProperty("--columns", grid().columns);
  area.style.setProperty("--rows", grid().rows);
  const look = effective(state.settings.theme, null);
  area.style.setProperty("--paper", inkCss(look.colors.paper));
}

export function place(el, rect) {
  el.style.left = `${rect.x * view.scale}px`;
  el.style.top = `${rect.y * view.scale}px`;
  el.style.width = `${rect.w * view.scale}px`;
  el.style.height = `${rect.h * view.scale}px`;
}

export function setView(mode) {
  view.mode = mode;
  for (const v of VIEWS) {
    document.body.classList.toggle(v, v === mode);
    $(`#view-${v}`).setAttribute("aria-pressed", String(v === mode));
  }
  if (state.settings) render();
}

// scrollTowards moves a page larger than the window while the pointer of ev is at its edge.
export function scrollTowards(ev) {
  const stage = $("#stage"), r = stage.getBoundingClientRect(), EDGE = 48;
  if (ev.clientX < r.left || ev.clientX > r.right) return false; // still over the gallery
  const by = (at, from, to) => (at < from + EDGE ? -1 : at > to - EDGE ? 1 : 0) * 9;
  const { scrollLeft, scrollTop } = stage;
  stage.scrollBy(by(ev.clientX, r.left, r.right), by(ev.clientY, r.top, r.bottom));
  return stage.scrollLeft !== scrollLeft || stage.scrollTop !== scrollTop;
}

// pan pulls the wall with the frame on it.
function pan(e) {
  const stage = $("#stage"), { scrollLeft, scrollTop } = stage;
  if (e.pointerType === "touch") return; // scrolls by itself
  const stop = new AbortController();
  stage.setPointerCapture(e.pointerId);
  stage.addEventListener("pointermove", ev => stage.scrollTo(scrollLeft + e.clientX - ev.clientX, scrollTop + e.clientY - ev.clientY), { signal: stop.signal });
  stage.addEventListener("lostpointercapture", () => stop.abort(), { signal: stop.signal });
}

// ---------- tiles ----------

export function render() {
  layout();
  renderTiles();
  renderFree();
  renderBar();
}

// arrangeOn lets the tiles carry their own pictures; onPreview ends it.
export function arrangeOn() {
  if (document.body.classList.contains("arranging")) return;
  document.body.classList.add("arranging");
  for (const [id, el] of tiles) print(id, el);
}

// arrangeOff hands over to the page picture, once it shows the tiles where they are now.
export function arrangeOff() {
  if (isShown()) document.body.classList.remove("arranging");
  else drawSoon(0);
}

// print puts the tile's cut-out on it; a tile no preview has drawn yet shows the picture
// from the gallery.
function print(id, el) {
  const canvas = el.querySelector(".print");
  if (cut(id, canvas)) {
    canvas.classList.remove("sample");
  } else {
    const src = picture(modules()[state.ids.indexOf(id)]?.name);
    if (!src?.width) return;
    canvas.width = src.width;
    canvas.height = src.height;
    canvas.getContext("2d").drawImage(src, 0, 0);
    canvas.classList.add("sample");
  }
  canvas.style.width = `${canvas.width * view.scale}px`;
}

// renderTiles brings the elements in line with the settings; they stay the same elements
// as long as the tile lives, so a new place is a movement.
function renderTiles() {
  const box = $("#tiles");
  for (const [id, el] of tiles) {
    if (state.ids.includes(id)) continue;
    el.remove();
    tiles.delete(id);
  }
  modules().forEach((m, i) => {
    if (!m.config.cell) return;
    const id = state.ids[i];
    let el = tiles.get(id);
    if (!el) {
      el = newElement(id);
      tiles.set(id, el);
    }
    if (box.children[i] !== el) box.insertBefore(el, box.children[i] || null); // tab order
    describe(el, m, i);
    place(el, rectOf(m.config.cell));
    if (document.body.classList.contains("arranging")) print(id, el);
  });
}

function newElement(id) {
  const index = () => state.ids.indexOf(id);
  const el = h("div", { class: "tile", tabIndex: 0, role: "button" },
    h("div", { class: "clip" }, h("canvas", { class: "print" })),
    h("div", { class: "todo" }),
    h("span", { class: "label" }),
    EDGES.map(edge => h("div", { class: "handle", data: { edge } })));
  el.addEventListener("pointerdown", e => e.button === 0 && !e.target.closest(".todo button") && liftTile(e, index(), el));
  el.addEventListener("focus", () => select(index()));
  return el;
}

function describe(el, m, i) {
  const [c, r, cs, rs] = m.config.cell;
  const ask = question(metaOf(m.name), m.config);
  const error = !ask && state.errors[i], id = state.ids[i];
  const look = effective(state.settings.theme, m.config.style);
  el.dataset.index = i;
  el.classList.toggle("selected", i === state.selected);
  el.classList.toggle("error", Boolean(error));
  el.style.setProperty("--paper", inkCss(look.colors.paper));
  el.setAttribute("aria-label", `${titleOf(m)}, column ${c + 1}, row ${r + 1}, ${cs} × ${rs}`);
  el.querySelector(".label").replaceChildren(...(error ? [icon("warn")] : []), titleOf(m));
  const todo = el.querySelector(".todo"), text = ask?.text || (error && (error.hint || "This tile could not be drawn.")) || "";
  if (todo.dataset.text === text) return;
  todo.dataset.text = text;
  const open = () => askFor(state.ids.indexOf(id), ask?.key);
  todo.replaceChildren(...(text ? [picture(m.name) || "", h("button", { type: "button", class: ask ? "primary" : "primary problem", title: text, onclick: open }, icon(ask ? "add" : "warn"), h("span", {}, text))] : []));
}

// renderFree offers the largest free area.
function renderFree() {
  const free = $("#free");
  const g = grid();
  const cell = modules().length ? bestFree(g, cells(), [Math.ceil(g.columns / 4), Math.ceil(g.rows / 8)], [g.columns, g.rows]) : [0, 0, g.columns, g.rows];
  free.hidden = !cell;
  free.classList.toggle("empty", !modules().length);
  free.querySelector("span").textContent = modules().length ? "Add something here" : "Drag something from the gallery here";
  if (cell) place(free, rectOf(cell));
}

// remove takes tile i off the page and offers it back.
export function remove(i) {
  const title = titleOf(modules()[i]);
  removeTile(i);
  toast(`${title} removed.`, ["Undo", undo]);
}

// ---------- the bar at the selected tile ----------

function renderBar() {
  const bar = $("#tile-bar");
  const i = state.selected, m = modules()[i];
  bar.hidden = !m;
  if (!m) return;
  const room = roomAround(i);
  const focused = bar.contains(document.activeElement) && document.activeElement.title;
  bar.replaceChildren(
    ...lookSwatches(m.config, "style", state.settings.theme),
    h("span", { class: "gap" }),
    iconButton("fill", "Fill the free space around it", () => {
      const next = cells();
      next[i] = room;
      applyCells(next);
    }, { disabled: String(room) === String(m.config.cell) }),
    iconButton("copy", "Duplicate (Ctrl+D)", () => duplicateTile(i)),
    iconButton("trash", "Remove (Del)", () => remove(i)),
  );
  if (focused) [...bar.children].find(b => b.title === focused)?.focus();
  // on the wall beside the tile when there is room, else above or below it
  const r = rectOf(m.config.cell), s = view.scale, frame = $("#frame"), half = bar.offsetHeight / 2;
  const beside = view.mode === "wall" && frame.offsetLeft > 60;
  const left = r.x + r.w / 2 < page().pageW * 0.49;
  const below = !beside && r.y * s < 24;
  const x = frame.offsetLeft + $("#page").offsetLeft, y = frame.offsetTop + $("#page").offsetTop;
  bar.classList.toggle("beside-frame", beside);
  bar.classList.toggle("left", beside && left);
  bar.classList.toggle("below", below);
  const inside = (v, half, size) => Math.max(half + 4, Math.min(size - half - 4, v));
  bar.style.left = `${beside ? frame.offsetLeft + (left ? -14 : frame.offsetWidth + 14) : inside(x + (r.x + r.w / 2) * s, bar.offsetWidth / 2, $("#stage").clientWidth)}px`;
  bar.style.top = `${beside ? inside(y + (r.y + r.h / 2) * s, half, frame.offsetTop + frame.offsetHeight) : y + (below ? r.y + r.h : r.y) * s}px`;
}

// ---------- the refresh flash ----------

// flash is what an e-paper panel does when it draws a new page.
export function flash() {
  const el = $("#flash");
  if (el.getAnimations().length || matchMedia("(prefers-reduced-motion: reduce)").matches) return;
  const dark = { background: "#1d1d1b", opacity: 1 }, light = { background: "#e8e5dc", opacity: 1 };
  el.animate([{ ...dark, opacity: 0 }, dark, dark, light, light, dark, dark, { ...light, opacity: 0.9 }, { ...light, opacity: 0 }], { duration: 1100, easing: "steps(24)" });
}

export function wireStage() {
  onChange(what => {
    if (what.kind === "edit" && !what.unfinished) {
      if (!isShown()) arrangeOn();
      drawSoon(0);
    } else if (what.unfinished) {
      drawSoon(what.live ? 0 : undefined);
    }
    render();
  });
  onPreview(({ ok, final }) => {
    if (document.body.classList.contains("dragging")) {
      for (const [id, el] of tiles) print(id, el);
      return;
    }
    if (final && ok) arrangeOff();
    renderTiles();
  });
  for (const v of VIEWS) $(`#view-${v}`).addEventListener("click", () => setView(v));
  $("#free").addEventListener("click", openGallery);
  $("#stage").addEventListener("pointerdown", e => {
    if (e.target.closest(".tile, #tile-bar, #free")) return;
    select(-1);
    pan(e);
  });
  new ResizeObserver(() => state.settings && !document.body.classList.contains("dragging") && render()).observe($("#stage"));
  setView(narrow() ? "wall" : view.mode);
}
