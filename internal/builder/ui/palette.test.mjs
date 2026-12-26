import { test } from "node:test";
import assert from "node:assert/strict";
import { paletteGroups, matching } from "./palette.js";

test("the palette groups modules in a fixed order and skips empty groups", () => {
  const catalog = {
    modules: [
      { name: "Calendar", title: "Calendar", group: "calendar" },
      { name: "Weather", title: "Weather", group: "weather" },
      { name: "Odd", title: "Odd", group: "unknown" },
    ],
  };
  const groups = paletteGroups(catalog);
  assert.deepEqual(groups.map(g => g.id), ["weather", "calendar", "info"]);
  assert.equal(groups[2].entries[0].title, "Odd", "unknown groups land in info");
  assert.equal(groups[0].entries[0].name, "Weather");
});

test("matching: every word begins a word of the command, titles before further words", () => {
  const commands = [{ title: "Add Text", words: "a web address" }, { title: "Add Weather (full)" }, { title: "Add Weather" }, { title: "Save" }];
  const titles = q => matching(commands, q).map(c => c.title);
  assert.deepEqual(titles("add we"), ["Add Weather (full)", "Add Weather", "Add Text"]);
  assert.deepEqual(titles("full"), ["Add Weather (full)"]);
  assert.deepEqual(titles("ather"), []);
  assert.equal(titles(" ").length, 4);
});
