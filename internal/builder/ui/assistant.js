// The assistant: display, template, what the tiles need, updates. Four steps from an
// empty page to one that works.
import { $, h, button, icon, toast } from "./dom.js";
import { state, modules, metaOf, titleOf, page, panel, rectOf, replacePage, commit, defaultLanguage } from "./state.js";
import { displayList, chooseDisplay } from "./displays.js";
import { sample, loadSamples, onPreview } from "./preview.js";
import { missing, question } from "./form.js";
import { inkCss } from "./look.js";
import { picture, openGallery } from "./gallery.js";
import { panelName } from "./panels.js";
import { moduleField } from "./inspector.js";
import { updatesEditor } from "./updates.js";
import { SCHEDULES, applySchedule, applyTemplate, templateFits, pickSchedule } from "./wizard.js";

const STEPS = [
  { title: "Which display do you have?", text: "Size and colours are on the box, V1 or V2 on a sticker on the back.", body: displayStep },
  { title: "What should it show?", text: "Start from a page and change anything later.", body: templateStep },
  { title: "Fill it with your things", text: "Only what your tiles need. It stays on this computer and on your panel.", body: connectStep },
  { title: "When should it update?", text: "Fewer updates, longer battery life.", body: updateStep },
];

let at = 0;
let save = () => {};
let asked = new Set(); // what step 3 has asked for: it stays there, filled in, to change it

const templatePicture = id => `templates/${id}.png`;

// wireAssistant gets the save of the app: a new page ends with it.
export function wireAssistant(onSave) {
  save = onSave;
  $("#wizard-open").addEventListener("click", () => openAssistant());
  $("#wizard-next").addEventListener("click", next);
  $("#wizard-back").addEventListener("click", () => show(at - 1));
  $("#wizard-skip").addEventListener("click", () => $("#wizard").close());
  onPreview(() => mirror());
}

export async function openAssistant() {
  asked = new Set();
  await loadSamples((state.catalog.templates || []).map(t => templatePicture(t.id)));
  show(0);
  $("#wizard").showModal();
}

function next() {
  if (at < STEPS.length - 1) return show(at + 1);
  $("#wizard").close();
  if (!modules().length) {
    openGallery();
    return toast("Now drag something onto your page.");
  }
  const ready = modules().every(m => !question(metaOf(m.name), m.config));
  toast(ready ? "Your page is ready. Save writes it for the panel." : "Your page is there. The tiles say what they still need.", ["Save", save]);
}

function show(step) {
  // an empty page needs nothing
  if (STEPS[step].body === connectStep && !modules().length) step += step > at ? 1 : -1;
  at = step;
  const { title, text, body } = STEPS[at];
  $("#wizard-steps").replaceChildren(...STEPS.map((s, i) => h("li", { "aria-current": i === at ? "step" : null, class: i < at ? "done" : "" }, button(String(i + 1), () => i !== at && show(i), { title: s.title, "aria-label": s.title }))));
  $("#wizard-back").disabled = at === 0;
  $("#wizard-next").textContent = at === STEPS.length - 1 ? "Done" : at || !panel() ? "Next" : `Use ${panelName(panel())}`;
  $("#wizard-next").disabled = !panel();
  $("#wizard-body").replaceChildren(h("h2", {}, title), h("p", { class: "muted" }, text), ...body());
  $("#wizard-body").scrollTop = 0;
}

// mirror shows the page beside a form, as the panel would draw it now. A tile that still
// needs something shows the sample of what it will be, as on the page itself.
function mirror(canvas = $("#wizard .easel canvas")) {
  const paper = $("#paper");
  if (!canvas || !paper.width || !modules().length) return; // an empty page is blank paper
  canvas.width = paper.width;
  canvas.height = paper.height;
  const ctx = canvas.getContext("2d");
  ctx.drawImage(paper, 0, 0);
  for (const m of modules()) {
    const example = question(metaOf(m.name), m.config) && picture(m.name);
    if (!example || !m.config.cell) continue;
    const r = rectOf(m.config.cell), zoom = r.w / example.width, rows = Math.min(example.height, r.h / zoom);
    ctx.fillStyle = inkCss("white");
    ctx.fillRect(r.x, r.y, r.w, r.h);
    ctx.globalAlpha = 0.26;
    ctx.drawImage(example, 0, 0, example.width, rows, r.x, r.y, r.w, rows * zoom);
    ctx.globalAlpha = 1;
  }
}

function withPage(...form) {
  const canvas = h("canvas");
  mirror(canvas);
  return [h("div", { class: "beside" }, h("div", {}, form), h("span", { class: "poster easel" }, canvas))];
}

function displayStep() {
  return displayList(model => {
    chooseDisplay(model);
    show(at + 1);
  });
}

function templateStep() {
  const p = page();
  const keep = modules().length > 0;
  const option = (title, text, picture, onclick, disabled) => h("button", { type: "button", class: "template", onclick, disabled },
    h("span", { class: "poster" }, picture), h("strong", {}, title), h("small", {}, text));
  const own = h("canvas");
  mirror(own);
  return [h("div", { class: "templates" },
    option(keep ? "Keep my page" : "Empty page", keep ? "Go on with the tiles you have." : "Drag in what you like.", own, () => show(at + 1)),
    (state.catalog.templates || []).map(tpl => {
      const fits = templateFits(tpl, state.catalog, p.pageW, p.areaH);
      return option(tpl.title, fits ? tpl.description : "Too big for this display.", sample(templatePicture(tpl.id)), () => {
        if (keep && !confirm("Replace the current tiles with this page?")) return;
        replacePage(applyTemplate(state.settings, tpl, state.catalog, defaultLanguage(), p.pageW, p.areaH));
        show(at + 1);
      }, !fits);
    }))];
}

// connectStep asks for each thing once, even when several tiles need it: the town for all
// weather tiles, the calendars for all calendar tiles.
function connectStep() {
  const questions = new Map(); // field key, or key and tile → {field, tiles}
  modules().forEach((m, i) => {
    const meta = metaOf(m.name);
    if (!meta) return;
    const needs = missing(meta, m.config);
    for (const f of meta.fields) {
      const calendar = f.key === "ical_urls";
      const open = calendar ? !m.config.ical_urls : needs.includes(f.key) && !(f.advanced && f.kind !== "place");
      const own = `${f.key} ${state.ids[i]}`;
      if (!open && !asked.has(own)) continue;
      asked.add(own);
      const key = f.kind === "place" || calendar ? f.key : own;
      if (!questions.has(key)) questions.set(key, { field: f, tiles: [] });
      questions.get(key).tiles.push(m);
    }
  });
  if (!questions.size) return withPage(h("p", { class: "all-set" }, icon("check"), "Every tile has what it needs."));
  return withPage(h("div", { class: "questions" }, [...questions.values()].map(({ field, tiles }) => {
    // one form for all of them: what is set here goes into every tile
    const values = new Proxy(tiles[0].config, {
      set: (_, k, v) => tiles.every(m => Reflect.set(m.config, k, v)),
      deleteProperty: (_, k) => tiles.every(m => Reflect.deleteProperty(m.config, k)),
    });
    const optional = !field.required && field.kind !== "place";
    return h("section", {}, h("h3", {}, [...new Set(tiles.map(titleOf))].join(" and "), optional ? h("small", {}, "optional") : null), moduleField(field, values));
  })));
}

function updateStep() {
  const now = pickSchedule(state.settings);
  const pick = sc => {
    state.settings = applySchedule(state.settings, sc);
    commit();
    show(at);
  };
  return withPage(
    h("div", { class: "schedules" }, SCHEDULES.filter(s => !s.keep).map(sc => h("button", { type: "button", class: "option", "aria-pressed": String(sc.id === now), onclick: () => pick(sc) }, h("strong", {}, sc.label)))),
    updatesEditor(),
  );
}
