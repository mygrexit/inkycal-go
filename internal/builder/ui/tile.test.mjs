import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { newTile, borrow, placeTile, moveTile, autoFontOf } from "./tile.js";
import { autoFont } from "./grid.js";

const catalog = {
  modules: [{ name: "Weather", fields: [{ key: "provider", default: "open-meteo" }, { key: "units", default: "metric" }] }],
  tile_padding: [16, 12],
  grid: { columns: 12, rows: 16 },
  font_rule: { h_div: 9, w_div: 40, min: 12, max: 32 },
};

test("autoFont gives the sizes Go's modules.AutoFont gives (shared fixture)", () => {
  const fx = JSON.parse(readFileSync(new URL("./testdata/autofont.json", import.meta.url)));
  for (const [w, h, want] of fx.cases) assert.equal(autoFont(fx.rule, w, h), want, `${w}×${h}`);
});

test("newTile: field defaults, then the preset, then the catalog's padding and the language", () => {
  const t = newTile(catalog, "Weather", { units: "imperial", padding_x: 99, language: "fr" }, "de");
  assert.equal(t.name, "Weather");
  assert.deepEqual(t.config, { provider: "open-meteo", units: "imperial", padding_x: 16, padding_y: 12, language: "de" });
  assert.equal(t.config.cell, undefined);
  assert.deepEqual(newTile(catalog, "Unknown", {}, "en").config, { padding_x: 16, padding_y: 12, language: "en" });
});

test("placeTile sets cell, pixel size and the automatic font size", () => {
  const t = newTile(catalog, "Weather", {}, "en");
  const cell = [0, 0, 12, 4];
  placeTile(catalog, catalog.grid, t.config, cell, 984, 1304);
  assert.deepEqual(t.config.cell, cell);
  assert.notEqual(t.config.cell, cell, "a copy, not the caller's array");
  assert.deepEqual(t.config.size, [984, 326]);
  assert.equal(t.config.fontsize, autoFont(catalog.font_rule, 984 - 32, 326 - 24));
  assert.equal(autoFontOf(catalog, catalog.grid, t.config, 984, 1304), t.config.fontsize);
});

test("moveTile: an automatic font size follows the display, one set by hand stays", () => {
  const big = [984, 1304], small = [480, 800];
  const at = fontsize => ({ cell: [0, 0, 12, 4], size: [984, 326], padding_x: 16, padding_y: 12, fontsize });
  const auto = at(autoFont(catalog.font_rule, 984 - 32, 326 - 24));
  moveTile(catalog, catalog.grid, auto, [0, 0, 12, 4], ...small);
  assert.deepEqual(auto.size, [480, 200]);
  assert.equal(auto.fontsize, autoFontOf(catalog, catalog.grid, auto, ...small));
  assert.ok(auto.fontsize < 23);

  const byHand = at(17);
  moveTile(catalog, catalog.grid, byHand, [0, 4, 6, 4], ...big);
  assert.deepEqual([byHand.cell, byHand.fontsize], [[0, 4, 6, 4], 17]);
});

test("borrow takes the calendars and the town from a tile of the same kind, nothing else", () => {
  const field = key => ({ key });
  const cat = { modules: [
    { name: "Calendar", group: "calendar", fields: [field("ical_urls"), field("weekday_prefix")] },
    { name: "Agenda", group: "calendar", fields: [field("ical_urls"), field("columns")] },
    { name: "Todoist", group: "calendar", fields: [field("api_key")] },
    { name: "Weather", group: "weather", fields: ["provider", "location", "latitude", "longitude", "api_key"].map(field) },
    { name: "Fullweather", group: "weather", fields: ["provider", "location", "latitude", "longitude", "api_key"].map(field) },
  ] };
  const page = [
    { name: "Weather", config: { provider: "open-meteo" } },
    { name: "Calendar", config: { ical_urls: "https://a.test/x.ics", weekday_prefix: true, cell: [0, 0, 1, 1] } },
    { name: "Fullweather", config: { provider: "open-meteo", location: "Hamburg,DE", latitude: 53.5, longitude: 0, api_key: "" } },
  ];
  assert.deepEqual(borrow(cat, "Agenda", page), { ical_urls: "https://a.test/x.ics" });
  assert.deepEqual(borrow(cat, "Todoist", page), {});
  assert.deepEqual(borrow(cat, "Weather", page), { provider: "open-meteo", location: "Hamburg,DE", latitude: 53.5, longitude: 0 });
  assert.deepEqual(borrow(cat, "Weather", page.slice(0, 2)), {}, "a service without a town is no help");
  assert.deepEqual(borrow(cat, "Webshot", page), {});
});
