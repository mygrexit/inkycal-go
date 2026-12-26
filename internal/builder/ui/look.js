// The look of the page (its theme) or of one tile (its style): colours, font, text size.
import { h, button, toast } from "./dom.js";
import { api } from "./api.js";
import { state, panelInks, commit, touched } from "./state.js";
import { fieldInput } from "./fields.js";
import { PAPER, INK, inkTone } from "./paper.js";
import { presetsFor, inkOptions, effective, matchPreset, cleanStyle, fontChoice, applyFont } from "./style.js";

export const css = rgb => `rgb(${rgb.join(" ")})`;

// inkCss is how an ink looks on this panel.
export function inkCss(ink) {
  if (ink === "white") return css(PAPER);
  if (ink === "black") return css(INK);
  return css(inkTone(panelInks(), state.settings.colour_ink));
}

// editing returns set(fn): it hands fn a copy of owner[key], stores what comes back
// without its empty parts and commits, or calls done.
function editing(owner, key) {
  return (fn, done = commit) => {
    const now = owner[key] || {};
    const next = cleanStyle(fn({ ...now, colors: { ...(now.colors || {}) } }));
    if (next) owner[key] = next;
    else delete owner[key];
    done();
  };
}

// lookSwatches are the colour presets as small sheets in the panel's inks.
export function lookSwatches(owner, key, parent) {
  const set = editing(owner, key);
  const current = matchPreset(effective(parent, owner[key]).colors, panelInks());
  return presetsFor(panelInks()).map(p => {
    const dot = h("i");
    const b = h("button", { type: "button", class: "swatch", title: p.label, "aria-label": `Look: ${p.label}`, "aria-pressed": String(current === p.id),
      onclick: () => set(st => ({ ...st, colors: { ...p.colors } })) }, "a", dot);
    b.style.background = inkCss(p.colors.paper);
    b.style.color = inkCss(p.colors.ink);
    dot.style.background = inkCss(p.colors.accent);
    return b;
  });
}

const FONTS = [["sans", "Sans"], ["serif", "Serif"], ["mono", "Mono"]];
const INK_LABEL = { white: "White", black: "Black", colour: "Colour" };

// lookEditor edits owner[key]: a tile's "style", or the page's "theme" (parent is null).
export function lookEditor(owner, key, parent) {
  const isTile = key === "style";
  const set = editing(owner, key);
  const own = owner[key] || {};
  const eff = effective(parent, own);
  const inherit = isTile ? "As the page" : "Standard";
  const box = h("div", { class: "look" });
  box.append(h("div", { class: "swatches" }, lookSwatches(owner, key, parent)));

  // the three built-in pairs show themselves; uploaded files go into the list below
  const chosen = fontChoice(own);
  const shown = own.font ? chosen : eff.font || "sans";
  box.append(h("div", { class: "fonts", role: "group", "aria-label": "Font" }, FONTS.map(([id, label]) =>
    h("button", { type: "button", class: `font ${id}`, "aria-pressed": String(shown === id), onclick: () => set(st => applyFont(st, id)) }, h("b", {}, "Aa"), label))));

  const pct = Math.round((own.scale || eff.scale || 1) * 100);
  const size = h("output", {}, `${pct} %`);
  const store = (percent, done) => set(st => ({ ...st, scale: percent === 100 && !isTile ? 0 : percent / 100 }), done);
  box.append(h("label", { class: "field" }, h("span", {}, "Text size", size),
    h("input", { type: "range", min: "50", max: "200", step: "5", value: String(pct), data: { key: "scale" },
      oninput: e => {
        size.textContent = `${e.target.value} %`;
        store(Number(e.target.value), () => touched({ live: true }));
      },
      onchange: e => store(Number(e.target.value)) })));

  const fine = h("details", { class: "fine", data: { fold: `fine-${key}` } }, h("summary", {}, "Fine-tune"));
  fine.append(h("div", { class: "row" }, [["paper", "Paper"], ["ink", "Text"], ["accent", "Accent"]].map(([part, label]) =>
    fieldInput({ key: part, label, kind: "select", options: inkOptions(panelInks()), labels: INK_LABEL, empty: inherit }, own.colors?.[part], (v, record) => {
      if (record) set(st => ({ ...st, colors: { ...st.colors, [part]: v } }));
    }))));
  if (state.fonts.length) {
    const labels = Object.fromEntries(state.fonts.map(f => {
      const gaps = ["german", "greek"].filter(k => !f.coverage[k]);
      return [f.path, f.name + (gaps.length ? ` (no ${gaps.join(", ")}: falls back)` : "")];
    }));
    fine.append(fieldInput({ key: "font", label: "Your own font", kind: "select", options: Object.keys(labels), labels, empty: "None" },
      chosen.startsWith("fonts/") ? chosen : undefined, (v, record) => record && set(st => applyFont(st, v || ""))));
  }
  if (!isTile) {
    fine.append(h("label", { class: "field upload" }, h("span", {}, "Upload a font (.ttf, .otf)"),
      h("input", { type: "file", accept: ".ttf,.otf", onchange: e => e.target.files[0] && uploadFont(e.target.files[0]) })));
  }
  box.append(fine);
  if (Object.keys(own).length) box.append(button(isTile ? "Use the page's look" : "Back to standard", () => set(() => ({})), { class: "quiet" }));
  return box;
}

export async function loadFonts() {
  try {
    state.fonts = await (await api("GET", "/api/fonts")).json();
  } catch {
    state.fonts = [];
  }
}

async function uploadFont(file) {
  const name = file.name.replace(/[^A-Za-z0-9._-]/g, "-").replace(/^[.]+/, "");
  try {
    await api("PUT", "/api/fonts/" + encodeURIComponent(name), file);
    await loadFonts();
    commit();
    toast(`${name} is there: choose it under "Your own font".`);
  } catch (err) {
    toast("Font not uploaded: " + err.message);
  }
}
