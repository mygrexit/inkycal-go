// The live preview: the server draws the page with the panel's own code, and this turns
// the answer into pictures: the whole page as e-paper, and single tiles cut out of it.
import { $, h } from "./dom.js";
import { api } from "./api.js";
import { state, modules, page, panel, grid, panelInks } from "./state.js";
import { cellRect } from "./grid.js";
import { toPaper, inkTone } from "./paper.js";

const listeners = [];
// onPreview calls fn({ok, error, final}) when an answer has been drawn; final: it shows the
// settings as they are now, no newer one is on its way.
export const onPreview = fn => listeners.push(fn);

let timer = 0, inFlight = false, pending = false, fresh = false;
let shown = new Map(); // tile id → where it is in the picture

// drawSoon renders the page after a pause, so typing does not send every letter.
export function drawSoon(delay = 300) {
  clearTimeout(timer);
  timer = setTimeout(draw, delay);
}

// refreshData draws with data fetched now instead of the server's 10-minute copies.
export function refreshData() {
  fresh = true;
  drawSoon(0);
}

async function draw() {
  if (!panel()) return; // the dialog to choose one is open
  if (inFlight) {
    pending = true;
    return;
  }
  inFlight = true;
  document.body.classList.add("busy");
  const query = fresh ? "?refresh=1" : "";
  fresh = false;
  const p = page(), g = grid();
  const places = new Map(modules().flatMap((m, i) => (m.config.cell ? [[state.ids[i], cellRect(g, m.config.cell, p.pageW, p.areaH)]] : [])));
  let answer = {};
  try {
    const data = await (await api("POST", "/api/preview" + query, state.settings)).json();
    const img = $("#pixels");
    img.src = data.image;
    await img.decode();
    paint(img);
    shown = places;
    state.errors = Object.fromEntries(data.errors.map(e => [e.position - 1, e]));
    answer = { ok: true };
  } catch (err) {
    answer = { error: err.message };
  }
  inFlight = false;
  const again = pending;
  pending = false;
  if (!again) document.body.classList.remove("busy");
  for (const fn of listeners) fn({ ...answer, final: !again });
  if (again) draw();
}

function paint(img) {
  const canvas = $("#paper");
  canvas.width = img.naturalWidth;
  canvas.height = img.naturalHeight;
  paperOn(canvas, img);
}

function paperOn(canvas, img, ink) {
  const ctx = canvas.getContext("2d", { willReadFrequently: true });
  ctx.drawImage(img, 0, 0);
  const data = ctx.getImageData(0, 0, canvas.width, canvas.height);
  toPaper(data.data, canvas.width, canvas.height, ink);
  ctx.putImageData(data, 0, 0);
}

// cut draws the tile with this id from the last preview onto canvas, in panel pixels.
// False when the preview does not have it.
export function cut(id, canvas) {
  const r = shown.get(id);
  if (!r || !$("#paper").width) return false;
  canvas.width = r.w;
  canvas.height = r.h;
  canvas.getContext("2d").drawImage($("#paper"), r.x, r.y, r.w, r.h, 0, 0, r.w, r.h);
  return true;
}

// isShown: the preview has exactly the tiles of the page, where they are now.
export function isShown() {
  const p = page(), g = grid();
  return shown.size === modules().length && modules().every((m, i) => {
    const r = shown.get(state.ids[i]);
    const now = cellRect(g, m.config.cell, p.pageW, p.areaH);
    return r && r.x === now.x && r.y === now.y && r.w === now.w && r.h === now.h;
  });
}

// ---------- the gallery's pictures ----------

const samples = new Map(); // address → the picture as the server has it

// sample is the picture at src on e-paper in the colours of the chosen panel. Its size is
// there at once when it was loaded before.
export function sample(src) {
  const canvas = h("canvas", { class: "sample" });
  const img = samples.get(src);
  if (!img) return canvas;
  canvas.width = img.naturalWidth;
  canvas.height = img.naturalHeight;
  paperOn(canvas, img, inkTone(panelInks(), state.settings.colour_ink));
  return canvas;
}

export async function loadSamples(addresses) {
  await Promise.all(addresses.map(async src => {
    const img = new Image();
    img.src = src;
    try {
      await img.decode();
      samples.set(src, img);
    } catch {
      // a module without a picture shows its name only
    }
  }));
}

export const sampleSize = src => {
  const img = samples.get(src);
  return img && [img.naturalWidth, img.naturalHeight];
};
