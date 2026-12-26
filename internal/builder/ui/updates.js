// When the panel wakes up: the hours of a day to tap, or an interval, and what that means
// for the battery.
import { h, button, iconButton } from "./dom.js";
import { state, panel, commit } from "./state.js";
import { fieldInput } from "./fields.js";
import { listOf } from "./form.js";
import { BATTERIES, estimateDays, toggleTime, wakesFor } from "./wizard.js";

const BATTERY_KEY = "inkycal-battery"; // the estimate's battery is a note for this browser
const battery = () => Number(localStorage.getItem(BATTERY_KEY) ?? (state.settings.use_pi_sugar === false ? 0 : 1200));

export function updatesEditor() {
  const s = state.settings;
  const times = listOf(s.update_times);
  const setTimes = list => {
    if (list.length) s.update_times = list;
    else delete s.update_times;
    commit();
  };
  const fixed = times.length > 0;
  const mode = fieldInput({ key: "update_mode", label: "Wakes up", kind: "select", options: ["times", "interval"], labels: { times: "At set times", interval: "Every few minutes" }, required: true },
    fixed ? "times" : "interval", v => setTimes(v === "times" ? ["06:00"] : []));
  return h("div", { class: "updates" }, mode,
    fixed ? dayStrip(times, setTimes) : fieldInput({ key: "update_interval", label: "Minutes between updates", kind: "number" }, s.update_interval, (v, record, leaving) => {
      if (v === undefined) delete s.update_interval;
      else s.update_interval = v;
      if (record) commit({ typing: leaving });
    }),
    batteryLine());
}

// dayStrip is a day of 24 hours to tap; times between the hours are listed below it. The
// last time stays: without any the interval would count.
function dayStrip(times, setTimes) {
  const flip = t => {
    const next = toggleTime(times, t);
    if (next.length) setTimes(next);
  };
  const hours = Array.from({ length: 24 }, (_, i) => `${String(i).padStart(2, "0")}:00`);
  const odd = times.filter(t => !hours.includes(t));
  const extra = h("input", { type: "time", "aria-label": "Another time", data: { key: "extra_time" } });
  return h("div", { class: "field" },
    h("div", { class: "day", role: "group", "aria-label": "Hours with an update" }, hours.map((t, i) =>
      h("button", { type: "button", title: t, "aria-label": t, "aria-pressed": String(times.includes(t)), data: { key: `hour-${i}` }, onclick: () => flip(t) }))),
    h("div", { class: "scale", "aria-hidden": "true" }, ["0", "6", "12", "18", "24"].map(t => h("span", {}, t))),
    h("div", { class: "times" },
      odd.map(t => h("span", { class: "chip" }, t, iconButton("close", `Remove ${t}`, () => flip(t)))),
      extra, button("Add this time", () => extra.value && !times.includes(extra.value) && flip(extra.value), { class: "quiet" })));
}

function batteryLine() {
  const days = h("strong", {}, batteryWords());
  const pick = h("select", { "aria-label": "Battery", data: { key: "battery" }, onchange: () => {
    localStorage.setItem(BATTERY_KEY, pick.value);
    days.textContent = batteryWords();
  } }, BATTERIES.map(b => new Option(b.label, String(b.id))));
  pick.value = String(battery());
  return h("div", { class: "battery" }, days, pick);
}

function batteryWords() {
  if (!battery()) return "On a cable it can wake as often as you like.";
  const days = estimateDays({ wakesPerDay: wakesFor(state.settings), panel: panel(), capacity: battery() });
  return days >= 14 ? `Lasts about ${Math.round(days / 7)} weeks` : `Lasts about ${days} ${days === 1 ? "day" : "days"}`;
}
