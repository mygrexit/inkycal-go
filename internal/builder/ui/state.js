// What the builder is working on: the catalog, the settings, the undo steps, and every
// change to them. The other files show it: they register with onChange.
import { cellRect, minSpans, bestFree, makeRoom, placeMissing, fromLegacy, moveCell } from "./grid.js";
import { arrange, grow } from "./arrange.js";
import { newTile, borrow, placeTile, moveTile, innerOf } from "./tile.js";
import { flag } from "./form.js";

export const state = {
  catalog: null,
  settings: null,
  ids: [], // one per module: tells a tile that moved from another one in its place
  selected: -1,
  saved: "",
  errors: {}, // module index → {error, hint} from the last preview
  fonts: [], // uploaded custom fonts
  sizes: {}, // module name → [w, h] of its gallery picture: what a new tile starts with
};

const past = [];
let future = [];
let nextId = 1;
const listeners = [];

// onChange calls fn(what) after every change: what.kind is "edit" for new settings and
// "select" for another tile; what.typing means the user is still in a typed field, or on
// the way out of it, so the form must stay as it is.
export const onChange = fn => listeners.push(fn);
const changed = what => listeners.forEach(fn => fn(what));

// ---------- reading ----------

export const grid = () => state.settings.grid || state.catalog.grid;
export const modules = () => state.settings.modules;
export const metaOf = name => state.catalog.modules.find(m => m.name === name);
export const cells = () => modules().map(m => m.config.cell);
export const panel = () => state.catalog.panels[state.settings.model];
export const panelInks = () => panel()?.inks || "bwr";
export const canUndo = () => past.length > 1;
export const canRedo = () => future.length > 0;

// page is the panel in portrait, as it is laid out: areaH is the height the tiles share.
export function page() {
  const { w, h } = panel() || { w: 800, h: 480 };
  const info = flag(state.settings.info_section) ? Number(state.settings.info_section_height) || 70 : 0;
  return { pageW: h, pageH: w, info, areaH: w - info };
}

export const rectOf = cell => cellRect(grid(), cell, page().pageW, page().areaH);

// spansFor is the smallest [columns, rows] a tile can have.
export function spansFor(entry) {
  const p = page(), c = entry.config;
  return minSpans(grid(), metaOf(entry.name) || { min_w: 1, min_h: 1 }, p.pageW, p.areaH, Number(c.padding_x) || 0, Number(c.padding_y) || 0);
}

export const minimums = () => modules().map(spansFor);

export function innerSize(entry) {
  const p = page();
  return innerOf(grid(), entry.config, p.pageW, p.areaH);
}

// wishFor is the size a new tile would like: it comes out looking like its picture in the
// gallery, which is drawn for a page 480 pixels wide (7.5″). Nearly the full width becomes
// the full width.
export function wishFor(entry) {
  const p = page(), g = grid();
  const [minC, minR] = spansFor(entry);
  const [w, h] = state.sizes[entry.name]?.map(px => (px * p.pageW) / 480) || [p.pageW, p.areaH / 4];
  const cols = Math.min(g.columns, Math.max(minC, Math.round(w / (p.pageW / g.columns))));
  const rows = Math.min(g.rows, Math.max(minR, Math.round(h / (p.areaH / g.rows))));
  return [cols * 3 >= g.columns * 2 ? g.columns : cols, rows];
}

export function defaultLanguage() {
  const used = modules().map(m => m.config.language).find(Boolean);
  if (used) return used;
  return navigator.language && navigator.language.startsWith("de") ? "de" : "en";
}

// ---------- history ----------

export const snapshot = () => JSON.stringify(state.settings);
export const isDirty = () => snapshot() !== state.saved;

// commit records the current settings as one undo step. typing: see onChange.
export function commit({ typing = false } = {}) {
  syncSizes();
  const json = snapshot();
  if (past.at(-1)?.json !== json) {
    past.push({ json, ids: [...state.ids] });
    if (past.length > 100) past.shift();
    future = [];
  }
  changed({ kind: "edit", typing });
}

// touched tells the others about a change that is not an undo step yet: a typed letter, or a
// slider on its way (live: show every step of it).
export const touched = ({ live = false } = {}) => changed({ kind: "edit", typing: true, unfinished: true, live });

function restore({ json, ids }) {
  const selected = state.ids[state.selected];
  state.settings = JSON.parse(json);
  state.ids = [...ids];
  state.selected = state.ids.indexOf(selected);
  changed({ kind: "edit" });
}

export function undo() {
  if (!canUndo()) return;
  future.push(past.pop());
  restore(past.at(-1));
}

export function redo() {
  if (!canRedo()) return;
  const step = future.pop();
  past.push(step);
  restore(step);
}

// startOver begins a new history with the current settings. asSaved: they are what the
// file has, apart from details the builder writes in its own way.
export function startOver({ asSaved }) {
  state.ids = modules().map(() => nextId++);
  syncSizes();
  if (asSaved) state.saved = snapshot();
  past.length = 0;
  future = [];
  past.push({ json: snapshot(), ids: [...state.ids] });
  changed({ kind: "edit" });
}

// syncSizes writes each module's pixel size next to its cell (upstream Inkycal reads it).
function syncSizes() {
  for (const m of modules()) {
    if (!m.config.cell) continue;
    const r = rectOf(m.config.cell);
    m.config.size = [r.w, r.h];
  }
}

// ---------- tiles ----------

export function select(i) {
  if (state.selected === i) return;
  state.selected = i;
  changed({ kind: "select" });
}

// putOn gives a tile a cell without an undo step; an automatic font size stays automatic.
export function putOn(config, cell) {
  const p = page();
  moveTile(state.catalog, grid(), config, cell, p.pageW, p.areaH);
}

export function applyCells(next) {
  modules().forEach((m, i) => String(m.config.cell) !== String(next[i]) && putOn(m.config, next[i]));
  commit();
}

// append adds a tile on cell and selects it. A copy keeps what it was given, a new tile
// gets the automatic font size.
export function append(entry, cell) {
  const p = page();
  if (entry.config.size) putOn(entry.config, cell);
  else placeTile(state.catalog, grid(), entry.config, cell, p.pageW, p.areaH);
  modules().push(entry);
  state.ids.push(nextId++);
  renumber();
  state.selected = modules().length - 1;
}

export const makeTile = name => newTile(state.catalog, name, borrow(state.catalog, name, modules()), defaultLanguage());

// landing is where a new tile goes by itself, at most as big as wish: the largest free
// place, or on a full page the room that another tile can spare. That one is shrunk, cells
// has its new size. null: there is no room.
export function landing(entry, wish = wishFor(entry)) {
  const min = spansFor(entry);
  const cell = bestFree(grid(), cells(), min, wish);
  if (cell) return { cell };
  const smaller = by => min.map((n, k) => Math.max(n, Math.round(wish[k] / by)));
  return [1, 2, Infinity].map(by => makeRoom(grid(), cells(), minimums(), smaller(by))).find(Boolean) || null;
}

// addTile puts a tile there. shrunk is the title of the tile that made room, no: none can.
export function addTile(entry, wish) {
  const at = landing(entry, wish);
  if (!at) return { no: true };
  const other = modules()[at.shrunk];
  if (other) putOn(other.config, at.cells[at.shrunk]);
  append(entry, at.cell);
  commit();
  return { shrunk: other && titleOf(other) };
}

export function duplicateTile(i) {
  const entry = structuredClone(modules()[i]);
  return addTile(entry, entry.config.cell.slice(2));
}

export function removeTile(i) {
  modules().splice(i, 1);
  state.ids.splice(i, 1);
  renumber();
  state.selected = -1;
  commit();
}

const renumber = () => modules().forEach((m, i) => (m.position = i + 1));

export const titleOf = entry => metaOf(entry.name)?.title || entry.name;

// step moves tile i one step (dc, dr) with the keyboard: past a neighbour it is as many as
// it takes to change places. False when it cannot go there.
export function step(i, dc, dr) {
  const from = cells()[i], g = grid();
  for (let n = 1; n <= Math.max(g.columns, g.rows); n++) {
    const want = moveCell(from, dc * n, dr * n, g);
    const next = arrange(g, cells(), minimums(), i, want, { from });
    if (next && (next[i][0] - from[0]) * dc + (next[i][1] - from[1]) * dr > 0) {
      applyCells(next);
      return true;
    }
  }
  return false;
}

// resizeTo gives tile i another size; the neighbours make room. False without any.
export function resizeTo(i, cell) {
  const next = arrange(grid(), cells(), minimums(), i, cell, { pinned: true });
  if (!next || String(cell) === String(cells()[i])) return false;
  applyCells(next);
  return true;
}

export const roomAround = i => grow(grid(), cells(), i);

// ---------- the whole page ----------

// reflow keeps every tile inside a page or grid that has changed.
export function reflow(how) {
  const g = grid();
  for (const m of modules()) {
    if (!m.config.cell) continue;
    const [c, r, cs, rs] = m.config.cell;
    const w = Math.min(cs, g.columns), h = Math.min(rs, g.rows);
    putOn(m.config, [Math.min(c, g.columns - w), Math.min(r, g.rows - h), w, h]);
  }
  // a cell of a smaller panel can be too small for a module: it grows, the others make room
  modules().forEach((m, i) => {
    const [minC, minR] = spansFor(m), [c, r, cs, rs] = m.config.cell;
    if (cs >= minC && rs >= minR) return;
    const w = Math.max(cs, minC), h = Math.max(rs, minR);
    const want = [Math.min(c, g.columns - w), Math.min(r, g.rows - h), w, h];
    arrange(g, cells(), minimums(), i, want, { pinned: true })?.forEach((cell, j) => putOn(modules()[j].config, cell));
  });
  commit(how);
}

// replacePage takes over the settings of a template.
export function replacePage(settings) {
  Object.assign(state.settings, settings);
  state.ids = modules().map(() => nextId++);
  state.selected = -1;
  commit();
}

// toGrid gives every tile a cell: a stacked (upstream) layout becomes full-width tiles, on
// a grid only the tiles without a cell get one. Returns what it did, "" for nothing.
export function toGrid() {
  const ms = modules();
  const placed = ms.map(m => (Array.isArray(m.config.cell) ? m.config.cell : null));
  if (placed.every(Boolean)) return "";
  state.settings.grid = state.settings.grid || { ...state.catalog.grid };
  if (placed.some(Boolean)) {
    syncSizes();
    placeMissing(grid(), placed, minimums()).forEach((cell, i) => {
      if (placed[i]) putOn(ms[i].config, cell);
      else ms[i].config.cell = cell;
    });
    return "A tile without a place got a free one.";
  }
  const heights = ms.map(m => (m.config.size || [0, 0])[1]);
  fromLegacy(heights, page().areaH, grid(), minimums().map(([, rows]) => rows)).forEach((cell, i) => (ms[i].config.cell = cell));
  return "This layout was stacked; it is now a grid.";
}
