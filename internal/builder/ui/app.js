// inkycal builder: arrange the modules on the panel and see the page as the panel draws
// it. This file starts it: loading, saving, the bar at the top, the keyboard.
import { $, h, button, icon, say, toast, endOffer } from "./dom.js";
import { api, token } from "./api.js";
import { state, modules, metaOf, titleOf, panel, cells, spansFor, grid, canUndo, canRedo, undo, redo, commit, select, duplicateTile, step, resizeTo, toGrid, startOver, snapshot, isDirty, onChange } from "./state.js";
import { resizeCell } from "./grid.js";
import { normalize, question } from "./form.js";
import { SCHEDULES, applySchedule } from "./wizard.js";
import { panelName } from "./panels.js";
import { loadFonts } from "./look.js";
import { refreshData, onPreview } from "./preview.js";
import { wireStage, setView, flash, remove, tileOf } from "./stage.js";
import { wireGallery, loadPictures, add } from "./gallery.js";
import { wireInspector, askFor } from "./inspector.js";
import { openDisplays, inkDots } from "./displays.js";
import { wireAssistant, openAssistant } from "./assistant.js";
import { wireCommands, openCommands } from "./command.js";

// ---------- the bar ----------

function setStatus(text, kind = "") {
  $("#status").textContent = text;
  $("#status").className = kind;
}

function renderTop() {
  const p = panel();
  $("#display-chip").replaceChildren(icon("screen"), h("span", {}, p ? panelName(p) : "Choose your display"), p ? inkDots(p.inks, true) : "");
  $("#undo").disabled = !canUndo();
  $("#redo").disabled = !canRedo();
  document.body.classList.toggle("tile-selected", state.selected >= 0);
  setStatus(isDirty() ? "Unsaved changes" : "Saved", isDirty() ? "dirty" : "");
}

// the light on the wall: of the system until the switch is used
const evening = () => document.documentElement.dataset.light === "evening";

function setLight(light) {
  document.documentElement.dataset.light = light;
  $("#light").replaceChildren(icon(evening() ? "day" : "night"));
}

function switchLight() {
  setLight(evening() ? "day" : "evening");
  localStorage.setItem("inkycal-light", document.documentElement.dataset.light);
}

// ---------- load and save ----------

async function save() {
  try {
    const sent = snapshot();
    await api("PUT", "/api/settings", state.settings);
    state.saved = sent;
    flash();
    if (isDirty()) return renderTop(); // edited while the file was written
    const open = modules().map((m, i) => ({ i, m, ask: question(metaOf(m.name), m.config) })).filter(x => x.ask);
    setStatus("Saved");
    if (!open.length) toast("Saved. The panel shows it when it wakes or restarts.");
    else toast(`Saved, but ${titleOf(open[0].m)} still needs something.`, [open[0].ask.text, () => askFor(open[0].i, open[0].ask.key)]);
  } catch (err) {
    setStatus("Not saved", "error");
    toast("Not saved: " + err.message);
  }
}

// stopped takes the place of the page when there is nothing to work on.
function stopped(title, text) {
  document.body.className = "stopped";
  document.body.replaceChildren(h("main", {}, icon("warn"), h("h1", {}, title), h("p", {}, text), button("Try again", () => location.reload(), { class: "primary" })));
}

async function load() {
  if (!token) return stopped("Open the whole address", "The builder printed it in the terminal. It ends in #token=… and keeps other people in your network out.");
  let isNew = false, converted = "";
  try {
    state.catalog = await (await api("GET", "/api/catalog")).json();
    const [res] = await Promise.all([api("GET", "/api/settings"), loadFonts(), loadPictures()]);
    isNew = res.headers.get("X-Inkycal-New") === "1";
    const s = await res.json();
    s.modules = (s.modules || []).sort((a, b) => (a.position || 0) - (b.position || 0));
    for (const m of s.modules) m.config = normalize(m.name, m.config || {});
    state.settings = isNew ? applySchedule(s, SCHEDULES.find(x => x.id === "daily")) : s;
    converted = toGrid();
    if (converted) toast(converted + " Nothing is written until you save.");
  } catch (err) {
    return stopped("The builder cannot open your page", err.message);
  }
  document.body.classList.remove("loading");
  startOver({ asSaved: !isNew && !converted });
  if (isNew) openAssistant();
  else if (!panel()) openDisplays({ unknown: state.settings.model });
}

// ---------- keyboard ----------

function onKey(e) {
  const typing = ["INPUT", "TEXTAREA", "SELECT"].includes(document.activeElement?.tagName);
  const dialog = document.querySelector("dialog[open]");
  const key = e.key.toLowerCase();
  if (e.ctrlKey || e.metaKey) {
    if (key === "s") {
      e.preventDefault();
      // some fields hand over their value only when they are left
      const field = document.activeElement;
      field?.blur();
      field?.focus({ preventScroll: true });
      save();
    } else if (key === "k" && !dialog) {
      e.preventDefault();
      openCommands();
    } else if (key === "z" && !dialog && !(typing && document.activeElement.value)) { // an empty field has nothing to take back
      e.preventDefault();
      e.shiftKey ? redo() : undo();
    } else if (key === "d" && state.selected >= 0 && !dialog) {
      e.preventDefault();
      duplicateTile(state.selected);
    }
    return;
  }
  if (typing || dialog || state.selected < 0) return;
  if (e.key === "Escape") return select(-1);
  // with the focus on a button the keys are not meant for the tile
  if (document.activeElement !== document.body && !document.activeElement?.matches(".tile")) return;
  const by = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }[e.key];
  const i = state.selected;
  if (by) {
    e.preventDefault();
    const done = e.shiftKey ? resizeTo(i, resizeCell(cells()[i], "se", ...by, spansFor(modules()[i]), grid())) : step(i, ...by);
    say(done ? tileOf(i).getAttribute("aria-label") : "No room there");
  } else if (e.key === "Delete" || e.key === "Backspace") {
    e.preventDefault();
    remove(i);
  }
}

function turn() {
  state.settings.orientation = Number(state.settings.orientation) === 180 ? 0 : 180;
  commit();
  toast("Turned: it hangs the other way round now.", ["Undo", undo]);
}

// commands is what Ctrl+K offers.
function commands() {
  const i = state.selected, tile = modules()[i] && titleOf(modules()[i]);
  return [
    ...(tile ? [
      { title: `Remove ${tile}`, hint: "Del", words: "delete bin", run: () => remove(i) },
      { title: `Duplicate ${tile}`, hint: "Ctrl+D", words: "copy", run: () => duplicateTile(i) },
    ] : []),
    ...modules().map((m, i) => ({ title: `Edit ${titleOf(m)}`, hint: `Tile ${i + 1}`, run: () => select(i) })),
    ...state.catalog.modules.map(m => ({ title: `Add ${m.title}`, hint: "New tile", words: m.description, run: () => add(m.name) })),
    { title: "Save", hint: "Ctrl+S", run: save },
    { title: "Undo", hint: "Ctrl+Z", run: undo },
    { title: "Redo", hint: "Ctrl+Shift+Z", run: redo },
    { title: "Page settings", hint: "Look, updates, display", words: "theme schedule battery font", run: () => select(-1) },
    { title: "Turn the page upside down", hint: "When the cable leaves on the other side", words: "rotate flip orientation", run: turn },
    { title: "Change the display", hint: "", words: "panel model", run: openDisplays },
    { title: "Open the assistant", hint: "Templates and setup", words: "wizard help", run: () => openAssistant() },
    { title: "Fetch live data again", hint: "", words: "refresh reload", run: refreshData },
    { title: "View on the wall", hint: "", run: () => setView("wall") },
    { title: "View in real size", hint: "", run: () => setView("real") },
    { title: "View the exact pixels", hint: "", words: "zoom", run: () => setView("pixels") },
    { title: "Switch the light", hint: "Day or evening", words: "dark mode theme", run: switchLight },
  ];
}

function wire() {
  for (const el of document.querySelectorAll("[data-icon]")) el.prepend(icon(el.dataset.icon));
  setLight(localStorage.getItem("inkycal-light") || (window.matchMedia("(prefers-color-scheme: dark)").matches ? "evening" : "day"));
  onChange(renderTop);
  onChange(what => what.kind === "edit" && endOffer());
  wireGallery();
  wireStage();
  wireInspector();
  wireAssistant(save);
  wireCommands(commands);
  onPreview(({ error }) => error && toast(error));

  // a new address with another token: the page must start over with it
  window.addEventListener("hashchange", () => location.reload());
  window.addEventListener("beforeunload", e => {
    if (state.settings && isDirty()) e.preventDefault();
  });
  document.addEventListener("keydown", onKey);
  const click = { "#display-chip": openDisplays, "#undo": undo, "#redo": redo, "#save": save, "#refresh": refreshData, "#light": switchLight, "#display-close": () => $("#display-dialog").close() };
  for (const [id, fn] of Object.entries(click)) $(id).addEventListener("click", fn);
  // a click beside a dialog closes it
  for (const d of document.querySelectorAll("dialog")) d.addEventListener("click", e => e.target === d && d.id !== "wizard" && d.close());
  // phones: one sheet at a time
  for (const tab of document.querySelectorAll("#tabs button")) {
    tab.addEventListener("click", () => {
      const sheet = tab.dataset.sheet;
      if (sheet === "inspector") select(-1);
      if (document.body.dataset.sheet === sheet) delete document.body.dataset.sheet;
      else document.body.dataset.sheet = sheet;
    });
  }
  onChange(what => {
    if (what.kind === "select" && state.selected < 0) delete document.body.dataset.sheet;
  });
}

wire();
load();
