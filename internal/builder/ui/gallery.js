// The gallery on the left: every module as the picture it draws, to drag onto the panel
// or to click.
import { $, h, narrow, toast } from "./dom.js";
import { state, panelInks, makeTile, addTile, metaOf, undo, onChange, modules } from "./state.js";
import { sample, sampleSize, loadSamples } from "./preview.js";
import { paletteGroups } from "./palette.js";
import { liftNew } from "./drag.js";

const address = name => `tiles/${name}.png`;

// picture is a module's gallery picture in the panel's colours, null for a module without.
export function picture(name) {
  const canvas = sample(address(name));
  return canvas.width && sampleSize(address(name)) ? canvas : null;
}

// loadPictures gets them all, and with them the size a new tile starts with.
export async function loadPictures() {
  const names = state.catalog.modules.map(m => m.name);
  await loadSamples(names.map(address));
  for (const n of names) if (sampleSize(address(n))) state.sizes[n] = sampleSize(address(n));
}

// add puts a new tile on the page by itself and says what that did to the others.
export function add(name) {
  const { no, shrunk } = addTile(makeTile(name));
  const title = metaOf(name).title;
  if (no) toast(`No room for ${title}: make another tile smaller first.`);
  else if (shrunk) toast(`The page was full: ${shrunk} got smaller to make room.`, ["Undo", undo]);
  if (!no && narrow()) delete document.body.dataset.sheet;
}

export function openGallery() {
  document.body.dataset.sheet = "gallery";
  $("#gallery").animate([{ scale: 1 }, { scale: 1.015 }, { scale: 1 }], 260);
  $("#gallery .card-tile")?.focus({ preventScroll: true });
}

let painted = "";

// renderGallery draws the cards again when the panel has other colours.
function renderGallery() {
  const colours = panelInks() + state.settings.colour_ink;
  if (painted === colours) return;
  painted = colours;
  $("#gallery-list").replaceChildren(...paletteGroups(state.catalog).flatMap(g => [
    h("h3", {}, g.title),
    h("div", { class: "cards" }, g.entries.map(card)),
  ]));
}

function card({ title, description, name }) {
  const canvas = picture(name);
  const wide = canvas?.width > 440; // a picture as wide as a page gets a row of its own
  const el = h("div", { class: `card-tile${wide ? " wide-tile" : ""}`, tabIndex: 0, role: "button", title: description, "aria-label": `Add ${title}: ${description}`, data: { module: name },
    onkeydown: e => {
      if (e.key !== "Enter" && e.key !== " ") return;
      e.preventDefault();
      add(name);
    } }, h("div", { class: "sheet" }, canvas || h("span", { class: "no-picture" }, title)), h("span", {}, title));
  el.addEventListener("pointerdown", e => {
    if (e.button === 0) liftNew(e, name, picture(name) || h("canvas"), el.querySelector(".sheet"), () => add(name));
  });
  return el;
}

export function wireGallery() {
  onChange(() => renderGallery());
}
