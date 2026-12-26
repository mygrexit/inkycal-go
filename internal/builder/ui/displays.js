// Choosing the display: every panel drawn to scale, searchable by its words.
import { $, h } from "./dom.js";
import { state, panel, reflow } from "./state.js";
import { css, inkCss } from "./look.js";
import { inkTone } from "./paper.js";
import { groupPanels, panelName } from "./panels.js";

const DOTS = { bw: ["black", "white"], bwr: ["black", "white", "colour"], gray16: ["black", "colour", "white"] };

// inkDots are a panel's inks. The colour is red, for the chosen panel the one it is set to.
export const inkDots = (inks, own) => h("span", { class: "inks" }, (DOTS[inks] || DOTS.bwr).map(ink => {
  const dot = h("i");
  dot.style.background = ink === "colour" && !own ? css(inkTone(inks)) : inkCss(ink);
  return dot;
}));

// displayList is a search field above the panels that match, the chosen one first; onPick
// gets the model.
export function displayList(onPick) {
  const list = h("div", { class: "displays" });
  const search = h("input", { type: "search", class: "wide", placeholder: "Search, e.g. 7.5 red", "aria-label": "Search displays", oninput: () => fill() });
  const fill = () => {
    const now = !search.value && panel() ? [{ group: "Chosen", panels: [panel()] }] : [];
    list.replaceChildren(...[...now, ...groupPanels(state.catalog.panel_list || [], search.value)].flatMap(g => [
      h("h4", {}, g.group),
      h("div", { class: "tiles-of" }, g.panels.map(p => {
        const shape = h("span", { class: "shape" }); // portrait, as it hangs; 5 px for an inch
        const diagonal = Math.hypot(p.w, p.h);
        shape.style.width = `${(Math.min(p.w, p.h) / diagonal) * p.inches * 5}px`;
        shape.style.height = `${(Math.max(p.w, p.h) / diagonal) * p.inches * 5}px`;
        return h("button", { type: "button", class: "option", "aria-pressed": String(p.model === state.settings.model), onclick: () => onPick(p.model) },
          h("span", { class: "scale-box" }, shape),
          h("span", {}, h("strong", {}, panelName(p)), h("small", {}, `${p.w} × ${p.h} px`, inkDots(p.inks)), p.hint ? h("small", {}, p.hint) : null));
      })),
    ]));
    if (!list.children.length) list.replaceChildren(h("p", { class: "muted" }, "No display matches."));
  };
  fill();
  return [search, list];
}

export const chooseDisplay = model => {
  if (model === state.settings.model) return;
  state.settings.model = model;
  reflow();
};

// openDisplays: unknown is a model from the file that the builder does not know.
export function openDisplays({ unknown } = {}) {
  const dialog = $("#display-dialog");
  $("#display-unknown").textContent = unknown ? `The builder does not know the display "${unknown}" of this file. Choose yours.` : "";
  const [search, list] = displayList(model => {
    dialog.close();
    chooseDisplay(model);
  });
  $("#display-list").replaceChildren(search, list);
  dialog.showModal();
  search.focus();
}
