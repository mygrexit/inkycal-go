// The controls of the forms, one for each field kind of modules.Field in Go.
import { h, button, icon, iconButton } from "./dom.js";
import { api } from "./api.js";
import { state } from "./state.js";
import { coerce, display, optionLabel, placeName, selectRead, typed } from "./form.js";

const small = text => h("small", {}, text);

// fieldInput is the control for one setting. It calls onChange(value, record, leaving):
// record when the value is meant to stay (typing comes without), leaving when the user is
// on the way to the next field or button. lang is the language of the format examples.
export function fieldInput(field, value, onChange, lang = "en") {
  const shown = display(field, value);
  const el = control(field, shown, onChange, lang);
  if (field.help) el.append(small(field.help));
  return el;
}

function control(field, shown, onChange, lang) {
  switch (field.kind) {
    case "bool":
      return toggle(field, shown, v => onChange(v, true));
    case "select":
      return isYesNo(field) ? toggle(field, shown === "yes", v => onChange(v ? "yes" : "no", true)) : choice(field, shown, onChange, lang);
    case "url_list":
    case "text_list":
      return list(field, shown, onChange);
    case "secret":
      return secret(field, shown, onChange);
    case "multiline":
      return labelled(field, h("textarea", { ...typing(field, onChange), value: shown, class: "prose", rows: 4 }));
  }
  return labelled(field, h("input", { ...typing(field, onChange), value: shown, type: { number: "number", url: "url", time: "time" }[field.kind] || "text", placeholder: field.placeholder }));
}

const labelled = (field, ...inputs) => h("label", { class: "field" }, h("span", {}, title(field)), ...inputs);

const title = field => field.label + (field.required ? " *" : "");

// typing reports every letter, and the final value when the field is left.
function typing(field, onChange) {
  return {
    data: { key: field.key },
    oninput: e => onChange(coerce(field, e.target.value), false),
    onchange: e => onChange(coerce(field, e.target.value), true, typed(field)),
  };
}

function toggle(field, on, onChange) {
  return h("label", { class: "field switch" }, h("span", {}, field.label),
    h("input", { type: "checkbox", role: "switch", checked: on, data: { key: field.key }, onchange: e => onChange(e.target.checked) }));
}

let choices = 0;

const isYesNo = field => field.options.length === 2 && field.options.includes("yes") && field.options.includes("no");

// choice shows up to three short options side by side, more as a list. An option left at
// its default shows the default, as the panel does.
function choice(field, shown, onChange, lang) {
  const label = o => optionLabel(field, o, state.catalog.examples, lang);
  const now = shown === "" && field.default !== undefined ? field.default : shown;
  const pick = raw => {
    const r = selectRead(field, raw);
    if (!r.skip) onChange(r.value, true, false);
  };
  const few = field.options.length <= 3 && !field.custom && !field.empty && field.options.map(label).join("").length <= 30;
  if (few && now !== "") {
    const name = `choice-${++choices}`; // the page and a dialog can show the same setting
    return h("div", { class: "field", role: "radiogroup", "aria-label": field.label }, h("span", {}, field.label),
      h("div", { class: "segments" }, field.options.map(o => h("label", {},
        h("input", { type: "radio", name, value: String(o), checked: String(o) === String(now), data: String(o) === String(now) ? { key: field.key } : {}, onchange: () => pick(String(o)) }),
        h("span", {}, label(o))))));
  }
  const known = now === "" || field.options.some(o => String(o) === String(now));
  const select = h("select", { data: { key: field.key }, onchange: () => pick(select.value) },
    now === "" || field.empty ? new Option(field.empty || "Choose…", "") : null,
    field.options.map(o => new Option(label(o), String(o))));
  if (!field.custom) {
    select.value = String(now);
    return labelled(field, select);
  }
  // a typed value for formats the list does not offer
  const own = h("input", { type: "text", value: known ? "" : String(now), hidden: known, "aria-label": `${field.label}: your own`,
    onchange: () => onChange(own.value.trim() || undefined, true, true) });
  select.append(new Option("Other…", "__custom"));
  select.value = known ? String(now) : "__custom";
  select.addEventListener("change", () => {
    own.hidden = select.value !== "__custom";
    if (!own.hidden) own.focus();
  });
  return labelled(field, select, own);
}

function secret(field, shown, onChange) {
  const input = h("input", { ...typing(field, onChange), type: "password", value: shown, autocomplete: "off" });
  const eye = iconButton("eye", "Show", e => {
    e.preventDefault();
    const hidden = input.type === "password";
    input.type = hidden ? "text" : "password";
    eye.replaceChildren(icon(hidden ? "hide" : "eye"));
    eye.title = hidden ? "Hide" : "Show";
    eye.setAttribute("aria-label", eye.title);
  });
  return labelled(field, h("div", { class: "secret with-button" }, input, eye));
}

// list has one row per entry and an empty one to add the next. field.check(entry) may
// return a promise of {ok, text} that is shown under the row.
function list(field, shown, onChange) {
  const rows = h("div", { class: "rows" });
  const read = () => coerce(field, [...rows.querySelectorAll("input")].map(i => i.value).join("\n"));
  const entries = value => display(field, value).split("\n").filter(Boolean);
  const fill = all => {
    rows.replaceChildren();
    for (const entry of [...all, ""]) rows.append(listRow(field, rows.children.length, entry, { typed: grow, left, removed }));
  };
  const grow = row => {
    if (row === rows.lastElementChild) rows.append(listRow(field, rows.children.length, "", { typed: grow, left, removed }));
    onChange(read(), false);
  };
  const left = () => {
    const value = read();
    if (entries(value).length >= rows.children.length) fill(entries(value)); // several pasted into one row
    onChange(value, true, true);
  };
  const removed = row => {
    row.remove();
    fill(entries(read()));
    onChange(read(), true, true);
  };
  fill(entries(shown));
  return h("div", { class: "field", role: "group", "aria-label": field.label }, h("span", {}, title(field)), rows);
}

function listRow(field, n, value, on) {
  const say = h("p", { class: "result", hidden: true });
  const test = async () => {
    const entry = input.value.trim();
    say.hidden = !field.check || !entry;
    if (say.hidden) return;
    say.className = "result";
    say.textContent = "Testing…";
    const { ok, text } = await field.check(entry);
    if (input.value.trim() !== entry) return; // edited meanwhile
    say.className = `result ${ok ? "ok" : "bad"}`;
    say.replaceChildren(icon(ok ? "check" : "warn"), text);
  };
  const input = h("input", {
    type: field.kind === "url_list" ? "url" : "text", value, placeholder: n ? "Add another…" : field.placeholder || "", "aria-label": `${field.label} ${n + 1}`,
    data: { key: `${field.key}-${n}` }, oninput: () => on.typed(row),
    onchange: () => {
      on.left();
      test();
    },
  });
  const row = h("div", { class: "entry" }, h("div", { class: "with-button" }, input, iconButton("close", "Remove this one", () => on.removed(row))), say);
  if (value) test();
  return row;
}

// ---------- calendars ----------

// checkCalendar asks the server to read a calendar and says in a line what is in it.
export async function checkCalendar(url) {
  try {
    const r = await (await api("POST", "/api/test-calendar", { url })).json();
    if (!r.ok) return { ok: false, text: r.hint || r.error };
    const next = (r.next || []).map(n => `${n.date} ${n.title}`).join(" · ");
    return { ok: true, text: r.hint || `${r.events} ${r.events === 1 ? "event" : "events"} in the next two months: ${next}` };
  } catch (err) {
    return { ok: false, text: err.message };
  }
}

export function calendarHelp() {
  return h("details", { class: "help", data: { fold: "calendar-help" } }, h("summary", {}, "Where do I find this address?"),
    (state.catalog.guides || []).map(g => h("p", {}, h("strong", {}, g.name), " ", g.steps)));
}

// ---------- places ----------

// placeInput suggests towns while one is typed; onPick gets {location, latitude, longitude}
// and leaving: see fieldInput. A town that is only typed counts when it is the only one of
// its name, else the list stays open and asks.
export function placeInput(field, value, onPick, lang = "en") {
  const id = `places-${++choices}`;
  // the cursor stays in the field while the list is used
  const results = h("div", { class: "places", role: "listbox", id, hidden: true, onmousedown: e => e.preventDefault() });
  let timer = 0, asked = 0, chosen = placeName(value, lang);
  const say = text => {
    results.hidden = false;
    results.replaceChildren(small(text));
  };
  const pick = (p, leaving) => {
    results.hidden = true;
    asked++; // an answer on its way is too late
    chosen = input.value = placeName(p.location, lang);
    onPick({ location: p.location, latitude: Math.round(p.latitude * 1000) / 1000, longitude: Math.round(p.longitude * 1000) / 1000 }, leaving);
  };
  const search = async leaving => {
    const q = input.value.trim();
    if (q.length < 2) {
      results.hidden = true;
      return;
    }
    const mine = ++asked;
    try {
      const places = await (await api("GET", `/api/geocode?q=${encodeURIComponent(q)}&lang=${encodeURIComponent(lang)}`)).json();
      if (mine !== asked) return;
      if (!places.length) return say("Nothing found. Try another spelling.");
      if (leaving && places.length === 1) return pick(places[0], true);
      results.hidden = false;
      results.replaceChildren(leaving ? small("Pick your town from the list:") : "", ...places.map(p => button(p.label, () => pick(p, false), { role: "option" })));
    } catch (err) {
      if (mine === asked) say(err.message);
    }
  };
  const left = e => {
    if (el.contains(e.relatedTarget) || input.value === chosen) return;
    clearTimeout(timer);
    if (input.value.trim()) return search(true);
    input.value = chosen; // a tile cannot do without
    results.hidden = true;
  };
  const input = h("input", {
    type: "search", value: chosen, placeholder: "Start typing, e.g. Hamburg", role: "combobox", autocomplete: "off", data: { key: field.key },
    "aria-label": field.label, "aria-controls": id, "aria-autocomplete": "list",
    oninput: () => {
      clearTimeout(timer);
      timer = setTimeout(() => search(false), 250);
    },
    onkeydown: e => {
      if (e.key === "ArrowDown") {
        e.preventDefault();
        results.querySelector("button")?.focus();
      } else if (e.key === "Enter") {
        e.preventDefault();
        const first = !results.hidden && results.querySelector("button");
        first ? first.click() : search(false);
      }
    },
  });
  results.addEventListener("keydown", e => {
    const to = { ArrowDown: "nextElementSibling", ArrowUp: "previousElementSibling" }[e.key];
    if (!to) return;
    e.preventDefault();
    (e.target[to] || input).focus();
  });
  const el = h("div", { class: "field place", onfocusout: left }, h("span", {}, title(field)), h("div", { class: "with-icon" }, icon("pin"), input), results);
  return el;
}
