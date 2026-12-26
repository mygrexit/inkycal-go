import { test } from "node:test";
import assert from "node:assert/strict";
import { coerce, display, flag, typed, visible, missing, placeName, question, unprintable } from "./form.js";

test("coerce keeps JSON types: numeric select options stay numbers", () => {
  const sel = { kind: "select", options: [24, 12] };
  assert.equal(coerce(sel, "12"), 12);
  assert.equal(coerce({ kind: "select", options: ["metric", "imperial"] }, "imperial"), "imperial");
  assert.equal(coerce({ kind: "number" }, "3.5"), 3.5);
  assert.equal(coerce({ kind: "number" }, ""), undefined);
  assert.equal(coerce({ kind: "number" }, "abc"), undefined);
  assert.equal(coerce({ kind: "bool" }, true), true);
  assert.equal(coerce({ kind: "text" }, "  Berlin  "), "Berlin");
  assert.equal(coerce({ kind: "text" }, "   "), undefined);
});

test("lists are one entry per line in the form and comma-separated in settings.json", () => {
  const f = { kind: "url_list" };
  assert.equal(coerce(f, "https://a.ics\n\n https://b.ics \n"), "https://a.ics, https://b.ics");
  assert.equal(display(f, "https://a.ics, https://b.ics"), "https://a.ics\nhttps://b.ics");
  assert.equal(display(f, ["x", "y"]), "x\ny");
  assert.equal(display({ kind: "text_list" }, null), "");
  assert.equal(coerce({ kind: "text_list" }, ""), undefined);
});

test("a switch shows what the panel does: the default without a value, text like a boolean", () => {
  const events = { key: "show_events", kind: "bool", default: true };
  assert.equal(display(events, undefined), true);
  assert.equal(display(events, false), false);
  assert.equal(display(events, null), false); // as config.FlexBool reads it
  assert.equal(display(events, "False"), false);
  assert.equal(display({ kind: "bool" }, "True"), true);
  assert.equal(display({ kind: "bool" }, undefined), false);
  assert.equal(flag("False"), false);
});

test("an address keeps its own commas, two on one line stay two", () => {
  const f = { kind: "url_list" };
  const url = "https://abfall.example/ics?street=12&types=1,2,3";
  assert.deepEqual(coerce(f, url), [url]);
  assert.equal(display(f, [url]), url);
  const typed = display(f, [url, "https://b.example/x.ics"]) + "\nhttps://c.example/y.ics"; // a third line added
  assert.deepEqual(coerce(f, typed), [url, "https://b.example/x.ics", "https://c.example/y.ics"]);
  assert.equal(coerce(f, "https://a.ics,https://b.ics, webcal://c.ics"), "https://a.ics, https://b.ics, webcal://c.ics");
  assert.equal(coerce({ kind: "text_list" }, "AAPL, MSFT\nSAP"), "AAPL, MSFT, SAP");
});

test("typed fields report their change on the way out, choices at once", () => {
  for (const kind of ["text", "secret", "url", "url_list", "text_list", "number", "multiline"]) assert.equal(typed({ kind }), true, kind);
  for (const kind of ["bool", "select"]) assert.equal(typed({ kind }), false, kind);
});

test("visible honours show_if", () => {
  const f = { key: "url", show_if: { key: "source.type", values: ["json"] } };
  assert.equal(visible(f, { "source.type": "json" }), true);
  assert.equal(visible(f, { "source.type": "csv" }), false);
  assert.equal(visible({ key: "x" }, {}), true);
});

test("missing lists required visible fields without a value", () => {
  const meta = { fields: [
    { key: "api_key", kind: "secret", required: true },
    { key: "location", kind: "text", required: true },
    { key: "units", kind: "select", options: ["metric"] },
  ] };
  assert.deepEqual(missing(meta, { api_key: "k" }), ["location"]);
  assert.deepEqual(missing(meta, { api_key: "k", location: "Berlin" }), []);
});

test("a weather tile without coordinates misses its place, whether that is required or not", () => {
  const coordinates = ["latitude", "longitude"].map(key => ({ key, kind: "number", required: true, advanced: true }));
  for (const required of [true, false]) {
    const meta = { fields: [{ key: "location", kind: "place", required }, ...coordinates] };
    assert.deepEqual(missing(meta, {}), ["location", "latitude", "longitude"]);
    assert.deepEqual(missing(meta, { location: "Berlin" }), ["location", "latitude", "longitude"]);
    assert.deepEqual(missing(meta, { location: "Berlin", latitude: 52.5, longitude: 13.4 }), []);
  }
});

test("partition puts advanced fields behind More options", async () => {
  const { partition } = await import("./form.js");
  const meta = { fields: [{ key: "a" }, { key: "b", advanced: true }, { key: "c", show_if: { key: "a", values: ["x"] } }] };
  const { basic, advanced } = partition(meta, { a: "y" });
  assert.deepEqual(basic.map(f => f.key), ["a"]);
  assert.deepEqual(advanced.map(f => f.key), ["b"]);
});

test("optionLabel shows format examples", async () => {
  const { optionLabel } = await import("./form.js");
  const examples = { de: { "D MMM": "13 Okt" } };
  assert.equal(optionLabel({ key: "date_format" }, "D MMM", examples, "de"), "13 Okt");
  assert.equal(optionLabel({ key: "units", labels: { metric: "°C, m/s" } }, "metric", examples, "de"), "°C, m/s");
  assert.equal(optionLabel({ key: "x" }, 24, examples, "de"), "24");
});

test("normalize derives the text source of upstream settings", async () => {
  const { normalize } = await import("./form.js");
  assert.deepEqual(normalize("TextToDisplay", { filepath: "https://x/t.txt" }).source, "url");
  assert.deepEqual(normalize("TextToDisplay", { filepath: "/home/pi/t.txt" }).source, "file");
  assert.deepEqual(normalize("TextToDisplay", { text: "Hi" }).source, "text");
  assert.deepEqual(normalize("TextToDisplay", { source: "file", filepath: "/x" }).source, "file");
  assert.deepEqual(normalize("Stocks", { tickers: "A" }), { tickers: "A" });
});

test("normalize keeps upstream weather on OpenWeatherMap", async () => {
  const { normalize } = await import("./form.js");
  assert.equal(normalize("Weather", { api_key: "k" }).provider, "openweathermap");
  assert.equal(normalize("Weather", { latitude: 1 }).provider, "open-meteo");
  assert.equal(normalize("Weather", { provider: "open-meteo", api_key: "k" }).provider, "open-meteo");
  assert.equal(normalize("Fullweather", { api_key: "k", latitude: 1 }).provider, "openweathermap"); // upstream
  assert.equal(normalize("Fullweather", { latitude: 1 }).provider, "open-meteo");
});

test("normalize shows a picture without a palette as the panel draws it: black and white", async () => {
  const { normalize } = await import("./form.js");
  for (const name of ["Inkyimage", "Slideshow", "Inkyserver"]) {
    assert.equal(normalize(name, { path: "/a.png" }).palette, "bw");
    assert.equal(normalize(name, { path: "/a.png", palette: "bwr" }).palette, "bwr");
  }
});

test("choosing Other… keeps the current value until something is typed", async () => {
  const { selectRead } = await import("./form.js");
  const f = { key: "date_format", kind: "select", options: ["D MMM"], custom: true };
  assert.deepEqual(selectRead(f, "__custom"), { skip: true });
  assert.deepEqual(selectRead(f, "D MMM"), { value: "D MMM" });
});

test("question asks for the first thing a tile cannot do without", () => {
  const meta = { fields: [
    { key: "location", kind: "place", ask: "Choose your town" },
    { key: "latitude", kind: "number", label: "Latitude", required: true },
    { key: "api_key", kind: "secret", ask: "Enter the API key", required: true, show_if: { key: "provider", values: ["owm"] } },
    { key: "urls", kind: "url_list", ask: "Choose your news", required: true },
  ] };
  assert.deepEqual(question(meta, {}), { key: "location", text: "Choose your town" });
  assert.deepEqual(question(meta, { latitude: 1, provider: "owm" }), { key: "api_key", text: "Enter the API key" });
  assert.deepEqual(question(meta, { latitude: 1 }), { key: "urls", text: "Choose your news" });
  assert.equal(question(meta, { latitude: 1, urls: "http://a.test" }), null);
  assert.equal(question(undefined, {}), null, "a module the builder does not know");
});

test("placeName: a stored place in words, anything else as it is", () => {
  assert.equal(placeName("Hamburg,DE", "en"), "Hamburg, Germany");
  assert.equal(placeName("Bad Homburg, DE", "de"), "Bad Homburg, Deutschland");
  assert.equal(placeName("2950159", "en"), "2950159"); // a city number of OpenWeatherMap
  assert.equal(placeName("Berlin", "en"), "Berlin");
  assert.equal(placeName(undefined, "en"), "");
});

test("unprintable: emoji and scripts the panel's fonts do not have", () => {
  for (const text of ["", undefined, "Müll rausbringen – 3 €", "Γειά, привет… 20 °C ½ “ok”", "e\u0301"]) assert.equal(unprintable(text), false, text);
  for (const text of ["Party 🎉", "日本", "שלום"]) assert.equal(unprintable(text), true, text);
});
