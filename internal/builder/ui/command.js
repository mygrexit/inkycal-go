// The command box (Ctrl+K): everything the builder can do, found by typing.
import { $, h } from "./dom.js";
import { matching } from "./palette.js";

let list = () => [];
let shown = [], at = 0;

// wireCommands gets a function that lists the commands as they are now: [{title, hint, run}].
export function wireCommands(commands) {
  list = commands;
  const input = $("#command-search");
  input.addEventListener("input", () => render(0));
  input.addEventListener("keydown", e => {
    const by = { ArrowDown: 1, ArrowUp: -1 }[e.key];
    if (by) {
      e.preventDefault();
      render((at + by + shown.length) % shown.length);
    } else if (e.key === "Enter") {
      e.preventDefault();
      run(shown[at]);
    }
  });
  $("#command-open").addEventListener("click", openCommands);
}

export function openCommands() {
  $("#command-search").value = "";
  render(0);
  $("#command").showModal();
}

function run(command) {
  if (!command) return;
  $("#command").close();
  command.run();
}

function render(active) {
  shown = matching(list(), $("#command-search").value);
  at = active;
  const items = shown.map((c, i) => h("button", { type: "button", role: "option", id: `command-${i}`, "aria-selected": String(i === at), tabIndex: -1, onclick: () => run(c) }, h("span", {}, c.title), h("small", {}, c.hint)));
  $("#command-list").replaceChildren(...(items.length ? items : [h("p", { class: "muted" }, "Nothing found.")]));
  $("#command-search").setAttribute("aria-activedescendant", items.length ? `command-${at}` : "");
  items[at]?.scrollIntoView({ block: "nearest" });
}
