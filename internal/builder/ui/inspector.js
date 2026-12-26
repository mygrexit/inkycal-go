// The settings on the right: of the selected tile, or of the page when none is.
import { $, h, button, icon, iconButton, narrow, onNarrow } from "./dom.js";
import { state, modules, metaOf, titleOf, grid, cells, page, panel, commit, touched, select, reflow, spansFor, innerSize, resizeTo, step, onChange } from "./state.js";
import { onPreview } from "./preview.js";
import { nudge } from "./grid.js";
import { autoFontOf } from "./tile.js";
import { flag, missing, partition, question, unprintable } from "./form.js";
import { effective } from "./style.js";
import { fieldInput, placeInput, calendarHelp, checkCalendar } from "./fields.js";
import { lookEditor } from "./look.js";
import { ORIENTATIONS, panelName } from "./panels.js";
import { openDisplays, inkDots } from "./displays.js";
import { updatesEditor } from "./updates.js";

const LANGS = { en: "English", de: "Deutsch" };
const COMMON_KEYS = ["size", "cell", "padding_x", "padding_y", "fontsize", "language"];

function setValue(obj, key, value) {
  if (value === undefined) delete obj[key];
  else obj[key] = value;
}

// edits is a fieldInput callback for obj[key]: typing previews, leaving the field is an
// undo step.
export function edits(obj, key, done = commit) {
  return (v, record, leaving) => {
    setValue(obj, key, v);
    if (record) done({ typing: leaving });
    else touched();
  };
}

// moduleField is the control for one field of a tile; values may stand for several tiles
// (the assistant asks once for all of them).
export function moduleField(f, values) {
  const lang = values.language || "en";
  if (f.kind === "place") {
    return placeInput(f, values[f.key], (p, leaving) => {
      Object.assign(values, { [f.key]: p.location, latitude: p.latitude, longitude: p.longitude });
      commit({ typing: leaving });
    }, lang);
  }
  if (f.kind === "multiline") return writing(f, values);
  if (f.key !== "ical_urls") return fieldInput(f, values[f.key], edits(values, f.key), lang);
  const el = fieldInput({ ...f, check: checkCalendar, placeholder: "https://…/basic.ics" }, values[f.key], edits(values, f.key), lang);
  el.append(calendarHelp());
  return el;
}

// writing is a text field that says which letters the panel cannot draw. An uploaded font may
// have them.
function writing(f, values) {
  const note = h("p", { class: "err" }, "The panel has no emoji and only Latin, Greek and Cyrillic letters. The others show as empty boxes.");
  const check = () => (note.hidden = !unprintable(values[f.key]) || (effective(state.settings.theme, values.style).font || "").startsWith("fonts/"));
  const change = edits(values, f.key);
  const el = fieldInput(f, values[f.key], (...args) => {
    change(...args);
    check();
  });
  check();
  el.append(note);
  return el;
}

let inspected = -1; // the id of the tile on show, -1 = the page
let followers = [];

// follow runs update now and after every edit: for the parts that depend on a typed value,
// which does not rebuild the form.
function follow(update) {
  followers.push(update);
  update();
}

// render rebuilds the form. What was unfolded stays open and the control in use keeps the
// focus: without it the next key would act on the tile.
function render() {
  const box = $("#inspector");
  const id = state.ids[state.selected] ?? -1;
  const same = inspected === id;
  const open = same ? [...box.querySelectorAll("details[open][data-fold]")].map(d => d.dataset.fold) : [];
  const key = same && box.contains(document.activeElement) && document.activeElement.dataset.key;
  const top = same ? box.scrollTop : 0;
  inspected = id;
  followers = [];
  box.replaceChildren(...(modules()[state.selected] ? tileSettings(state.selected) : pageSettings()).filter(Boolean));
  for (const d of box.querySelectorAll("details[data-fold]")) if (open.includes(d.dataset.fold)) d.open = true;
  box.scrollTop = top;
  if (key) box.querySelector(`[data-key="${key}"]`)?.focus({ preventScroll: true });
}

const heading = (title, text, close) => h("div", { class: "head" }, h("div", {}, h("h2", {}, title), text ? h("p", { class: "muted" }, text) : null), close);

const section = (title, ...kids) => h("section", {}, h("h3", {}, title), ...kids);

const fold = (id, title, ...kids) => h("details", { class: "more", data: { fold: id } }, h("summary", {}, title), ...kids);

// ---------- a tile ----------

function tileSettings(i) {
  const entry = modules()[i], meta = metaOf(entry.name), values = entry.config;
  const out = [heading(titleOf(entry), meta?.description, iconButton("close", "Close (Esc)", () => select(-1)))];
  out.push(h("div", { id: "module-error" }));
  queueMicrotask(renderError);

  const more = fold("more", "More options");
  if (meta) {
    const { basic, advanced } = partition(meta, values);
    const form = h("section");
    for (const f of [...basic, ...advanced]) {
      const el = moduleField(f, values);
      const mark = h("span", { class: "err" }, "Please fill in");
      el.append(mark);
      follow(() => {
        // picking a place fills in the coordinates, so only the place is marked
        mark.hidden = !missing(meta, values).includes(f.key) || (f.advanced && meta.fields.some(x => x.kind === "place"));
        el.classList.toggle("missing", !mark.hidden);
      });
      (f.advanced ? more : form).append(el);
    }
    if (form.children.length) out.push(form);
  } else {
    out.push(h("section", {}, h("p", { class: "muted" }, "There is no form for this module: edit its settings as JSON."), rawEditor(entry)));
  }
  out.push(section("Look", lookEditor(values, "style", state.settings.theme)));

  const p = page();
  const auto = () => autoFontOf(state.catalog, grid(), values, p.pageW, p.areaH);
  const number = (key, label) => fieldInput({ key, label, kind: "number" }, values[key], edits(values, key));
  const font = number("fontsize", "Base text size (px)");
  const autoButton = button("", () => {
    values.fontsize = auto();
    commit();
  }, { class: "quiet" });
  follow(() => (autoButton.textContent = `Auto (${auto()} px)`));
  font.append(autoButton);
  const info = h("p", { class: "muted" });
  const [c, r, cs, rs] = values.cell;
  follow(() => (info.textContent = `Column ${c + 1}, row ${r + 1}, ${cs} × ${rs} cells, ${innerSize(entry).join(" × ")} px inside`));
  more.append(
    fieldInput({ key: "language", label: "Language", kind: "select", options: Object.keys(LANGS), labels: LANGS, required: true }, values.language || "en", edits(values, "language")),
    h("div", { class: "row" }, number("padding_x", "Margin left, right"), number("padding_y", "Margin top, bottom")),
    font, moves(i), info);
  out.push(more);
  return out;
}

const MOVES = [
  ["up", "up", "Move up"], ["left", "left", "Move left"], ["right", "right", "Move right"], ["down", "down", "Move down"],
  ["shorter", "minus", "Shorter"], ["taller", "add", "Taller"], ["narrower", "minus", "Narrower"], ["wider", "add", "Wider"],
];
const STEPS = { up: [0, -1], left: [-1, 0], right: [1, 0], down: [0, 1] };

// moves are buttons for what a drag does: for the keyboard, switches and small fingers.
function moves(i) {
  const mins = modules().map(spansFor);
  const one = ([action, sym, label]) => iconButton(sym, label, () => {
    if (STEPS[action]) step(i, ...STEPS[action]);
    else resizeTo(i, resized(action));
  }, { data: { key: `move-${action}` } });
  const resized = action => {
    const [c, r, cs, rs] = cells()[i];
    return { taller: [c, r, cs, rs + 1], wider: [c, r, cs + 1, rs] }[action] || nudge(grid(), cells(), mins, i, action);
  };
  const group = (title, ...names) => h("div", { class: "moves", role: "group", "aria-label": title }, h("span", {}, title), MOVES.filter(m => names.includes(m[0])).map(one));
  return h("div", { class: "field" }, group("Position", "up", "left", "right", "down"), group("Height", "shorter", "taller"), group("Width", "narrower", "wider"),
    narrow() ? null : h("small", {}, "On the keyboard: arrows move the tile, with Shift they change its size, Del removes it."));
}

// renderError says in plain words why the tile could not be drawn.
function renderError() {
  const el = $("#module-error");
  if (!el) return;
  const m = modules()[state.selected];
  const e = m && !question(metaOf(m.name), m.config) && state.errors[state.selected]; // else the form asks for it
  el.className = e ? "notice" : "";
  el.replaceChildren(...(e ? [icon("warn"), h("div", {}, h("strong", {}, e.hint || "This tile could not be drawn."), h("small", {}, e.error))] : []));
}

function rawEditor(entry) {
  const rest = Object.fromEntries(Object.entries(entry.config).filter(([k]) => !COMMON_KEYS.includes(k)));
  const err = h("span", { class: "err", hidden: true });
  const area = h("textarea", { rows: 12, value: JSON.stringify(rest, null, 2), "aria-label": "Settings as JSON", onchange: () => {
    err.hidden = true;
    try {
      const v = JSON.parse(area.value);
      for (const k of Object.keys(entry.config)) if (!COMMON_KEYS.includes(k)) delete entry.config[k];
      Object.assign(entry.config, v);
      commit({ typing: true });
    } catch (e) {
      err.textContent = "Not valid JSON: " + e.message;
      err.hidden = false;
    }
  } });
  return h("label", { class: "field" }, area, err);
}

// askFor opens the settings of tile i, with the cursor in the field key if there is one.
export function askFor(i, key) {
  select(i);
  document.body.dataset.sheet = "inspector";
  const input = key && $("#inspector").querySelector(`[data-key="${key}"], [data-key="${key}-0"]`);
  input?.scrollIntoView({ block: "center" });
  input?.focus();
}

// askNew asks for the first thing the newest tile needs: the cursor is there already. Not on
// a phone, where the keyboard would cover the page. False when nothing is asked.
export function askNew() {
  const i = modules().length - 1, ask = question(metaOf(modules()[i].name), modules()[i].config);
  if (!ask || narrow()) return false;
  askFor(i, ask.key);
  return true;
}

// ---------- the page ----------

function pageSettings() {
  const s = state.settings;
  const on = (key, done) => edits(s, key, done);
  const bool = (key, label, help, done) => fieldInput({ key, label, help, kind: "bool" }, s[key], on(key, done));
  const p = panel();
  const cols = (key, label) => fieldInput({ key, label, kind: "number" }, grid()[key], (v, record, leaving) => {
    if (!record || !v || v < 1) return;
    s.grid = { ...grid(), [key]: Math.round(v) };
    reflow({ typing: leaving });
  });
  const closeSheet = iconButton("close", "Close", () => delete document.body.dataset.sheet, { class: "round sheet-close" });
  return [
    heading("Page", narrow() ? "" : "Click a tile to change it, or drag one in from the left.", closeSheet),
    section("Display",
      h("button", { type: "button", class: "device", onclick: openDisplays }, icon("screen"),
        h("span", {}, h("strong", {}, p ? panelName(p) : "Choose your display"), p ? h("small", {}, `${p.w} × ${p.h} px`, inkDots(p.inks, true)) : null), h("span", { class: "go" }, "Change")),
      fieldInput({ key: "orientation", label: "It hangs", help: "Turn it when the cable should leave on the other side", kind: "select", options: ORIENTATIONS.map(o => o.value), labels: Object.fromEntries(ORIENTATIONS.map(o => [String(o.value), o.label])), required: true },
        s.orientation ?? 0, on("orientation")),
      p?.inks === "bwr" ? fieldInput({ key: "colour_ink", label: "Its colour is", kind: "select", options: ["red", "yellow"], labels: { red: "Red", yellow: "Yellow" }, required: true }, s.colour_ink || "red", on("colour_ink")) : null),
    section("Updates", updatesEditor()),
    section("Look of the page", lookEditor(s, "theme", null),
      bool("dividers", "Hairlines between tiles"),
      bool("border_around_modules", "Frame around every tile"),
      bool("info_section", "Info line at the bottom", "Time of the last update and battery", reflow),
      flag(s.info_section) ? fieldInput({ key: "info_section_height", label: "Height of the info line (px)", kind: "number" }, s.info_section_height, on("info_section_height", reflow)) : null),
    // on a phone these have no place around the page
    narrow() ? section("Also", ...[["wand", "Templates and setup", "#wizard-open"], ["day", "Day or evening light", "#light"], ["reload", "Fetch live data again", "#refresh"]].map(([sym, label, id]) =>
      h("button", { type: "button", class: "device", onclick: () => $(id).click() }, icon(sym), h("strong", {}, label)))) : null,
    fold("panel", "More options",
      bool("image_hash", "Skip the refresh when nothing changed"),
      bool("disable_calibration", "Never run a calibration"),
      h("div", { class: "row" }, cols("columns", "Grid columns"), cols("rows", "Grid rows"))),
  ];
}

export function wireInspector() {
  onChange(what => {
    if (what.kind === "select" || !what.typing) render();
    else for (const update of followers) update();
  });
  onPreview(renderError);
  onNarrow(() => state.settings && render());
}
