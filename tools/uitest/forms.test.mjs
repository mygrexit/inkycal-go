// Fields, focus and saving: what is typed or chosen reaches settings.json and nothing gets lost.
import { test } from "node:test";
import assert from "node:assert/strict";
import { writeFileSync } from "node:fs";
import { open, text, base } from "./open.mjs";

test("assistant: every 15 minutes replaces fixed update times", async t => {
  const { page, saved, save } = await open(t, base([text([0, 0, 12, 4])], { update_times: ["06:00"] }));
  await page.click("#wizard-open");
  for (let i = 0; i < 3; i++) await page.click("#wizard-next");
  await page.getByText("Every 15 minutes").click();
  await page.click("#wizard-next");
  await save();
  const s = saved();
  assert.equal(s.update_interval, 15);
  assert.equal(s.update_times, undefined, `update_times still ${JSON.stringify(s.update_times)}: they win over update_interval on the panel`);
});

test("assistant: a weather tile without coordinates is not reported as complete", async t => {
  const full = { position: 1, name: "Fullweather", config: { cell: [0, 0, 12, 8], padding_x: 16, padding_y: 12, fontsize: 14, language: "en", provider: "open-meteo" } };
  const { page } = await open(t, base([full]));
  await page.click("#wizard-open");
  for (let i = 0; i < 2; i++) await page.click("#wizard-next");
  const body = await page.textContent("#wizard-body");
  assert.ok(!body.includes("Every tile has what it needs"), body);
});

test("one click on Show works right after typing a key", async t => {
  const todo = { position: 1, name: "Todoist", config: { cell: [0, 0, 12, 4], padding_x: 16, padding_y: 12, fontsize: 14, language: "en" } };
  const { page } = await open(t, base([todo]));
  await page.click(".tile");
  await page.locator("#inspector input[type=password]").pressSequentially("abc");
  await page.getByRole("button", { name: "Show", exact: true }).click();
  assert.equal(await page.locator("#inspector .secret input").getAttribute("type"), "text", "the click was swallowed");
});

test("a pasted calendar address is tested by itself, the click into the next row works", async t => {
  const cal = { position: 1, name: "Calendar", config: { cell: [0, 0, 12, 8], padding_x: 16, padding_y: 12, fontsize: 14, language: "en" } };
  const { page } = await open(t, base([cal]));
  await page.click(".tile");
  await page.locator("[data-key=ical_urls-0]").fill("http://127.0.0.1:1/a.ics");
  await page.locator("[data-key=ical_urls-1]").click();
  await page.waitForSelector(".result.bad");
  assert.equal(await page.evaluate(() => document.activeElement.dataset.key), "ical_urls-1", "the click was swallowed");
});

test("Tab moves to the next field after an edit, and Backspace there never deletes the tile", async t => {
  const { page } = await open(t, base([text([0, 0, 12, 4])]));
  await page.click(".tile");
  await page.locator("#inspector textarea").click();
  await page.keyboard.type("abc");
  await page.keyboard.press("Tab");
  const active = await page.evaluate(() => document.activeElement.tagName);
  await page.keyboard.press("Backspace");
  assert.equal(await page.locator(".tile").count(), 1, `tile deleted (focus after Tab was on ${active})`);
});

test("clicking the next field after an edit focuses it, Backspace never deletes the tile", async t => {
  const { page } = await open(t, base([text([0, 0, 12, 4], 1, { source: "file", filepath: "/x" })]));
  await page.click(".tile");
  await page.locator("#inspector .more > summary").click();
  await page.locator("#inspector input[type=number]").nth(0).fill("20");
  await page.locator("#inspector input[type=number]").nth(1).click();
  const active = await page.evaluate(() => document.activeElement.tagName);
  await page.keyboard.press("Backspace");
  assert.equal(await page.locator(".tile").count(), 1, `tile deleted (focus was on ${active})`);
});

test("an edit made while a save runs is not reported as saved", async t => {
  const { page, saved } = await open(t, base([text([0, 0, 12, 4])]));
  await page.route("**/api/settings", async r => { await new Promise(x => setTimeout(x, 800)); await r.continue(); });
  await page.click(".tile");
  const done = page.waitForResponse(r => r.url().endsWith("/api/settings"));
  await page.click("#save");
  await page.locator("#inspector textarea").fill("typed while saving");
  await done;
  await page.waitForTimeout(1500);
  const status = await page.textContent("#status");
  const onDisk = saved().modules[0].config.text;
  assert.ok(onDisk === "typed while saving" || status !== "Saved", `status "${status}", but the file still has "${onDisk}"`);
});

test("a tile without a cell does not throw away the other tiles' places", async t => {
  const { page, saved, save } = await open(t, base([text([0, 0, 6, 8]), text([6, 0, 6, 8], 2), { position: 3, name: "Greek", config: { padding_x: 16, padding_y: 12, language: "en" } }]));
  await save();
  assert.deepEqual(saved().modules.slice(0, 2).map(m => m.config.cell), [[0, 0, 6, 8], [6, 0, 6, 8]]);
});

test("typed custom format is kept when another tile is clicked", async t => {
  const ag = { position: 1, name: "Agenda", config: { cell: [0, 0, 12, 8], padding_x: 16, padding_y: 12, fontsize: 14, language: "en", date_format: "ddd D MMM" } };
  const { page, saved, save } = await open(t, base([ag, text([0, 8, 12, 4], 2)]));
  await page.click(".tile >> nth=0");
  await page.locator("#inspector select").first().selectOption("__custom");
  await page.locator("#inspector input[type=text]").first().pressSequentially("YYYY");
  await page.click(".tile >> nth=1");
  await save();
  assert.equal(saved().modules[0].config.date_format, "YYYY");
});

test("typed custom format is saved with Ctrl+S", async t => {
  const ag = { position: 1, name: "Agenda", config: { cell: [0, 0, 12, 8], padding_x: 16, padding_y: 12, fontsize: 14, language: "en", date_format: "ddd D MMM" } };
  const { page, saved } = await open(t, base([ag]));
  await page.click(".tile >> nth=0");
  await page.locator("#inspector select").first().selectOption("__custom");
  await page.locator("#inspector input[type=text]").first().pressSequentially("YYYY");
  const done = page.waitForResponse(r => r.url().endsWith("/api/settings"));
  await page.keyboard.press("Control+s");
  await done;
  await page.waitForTimeout(200);
  assert.equal(saved().modules[0].config.date_format, "YYYY", `status "${await page.textContent("#status")}"`);
});

test("Backspace in the assistant does not delete the tile behind it", async t => {
  const { page } = await open(t, base([text([0, 0, 12, 4])]));
  await page.click(".tile");
  await page.click("#wizard-open");
  await page.click("#wizard-next");
  await page.keyboard.press("Backspace");
  assert.equal(await page.locator(".tile").count(), 1, "tile deleted behind the open dialog");
});

test("an automatic font size stays automatic when the display changes", async t => {
  // 984 × 326 minus padding on the 12.48″: automatic size 23
  const { page, saved, save } = await open(t, base([text([0, 0, 12, 4], 1, { fontsize: 23 })], { model: "epd_12_in_48_colour_V2" }));
  await page.click("#display-chip");
  await page.locator("#display-list .option").filter({ hasText: "800 × 480" }).first().click();
  await save();
  const c = saved().modules[0].config;
  assert.deepEqual(c.size, [480, 200]);
  assert.equal(c.fontsize, 12, `fontsize ${c.fontsize}: still the 12.48″ size`);
});

test("an upstream Todoist tile shows that priority 1 is marked (the panel's default)", async t => {
  const todo = { position: 1, name: "Todoist", config: { size: [480, 800], api_key: "", project_filter: "", padding_x: 10, padding_y: 10, fontsize: 12, language: "en" } };
  const { page } = await open(t, { model: "epd_7_in_5_v2_colour", update_interval: 60, orientation: 0, modules: [todo] });
  await page.click(".tile");
  await page.locator("#inspector .more > summary").click();
  assert.equal(await page.getByLabel("Mark priority 1 in red").isChecked(), true);
});

test("a choice made with the keyboard keeps the focus and More options open", async t => {
  const cal = { position: 1, name: "Calendar", config: { cell: [0, 4, 12, 8], padding_x: 16, padding_y: 12, fontsize: 14, language: "en" } };
  const { page, saved, save } = await open(t, base([cal]));
  await page.click(".tile");
  await page.locator("#inspector summary").filter({ hasText: "More options" }).click();
  await page.getByLabel("Merge identical events").focus();
  await page.keyboard.press("Space");
  assert.equal(await page.getByLabel("Merge identical events").isVisible(), true, "More options closed");
  assert.equal(await page.evaluate(() => document.activeElement.dataset.key), "dedupe_events");
  await page.keyboard.press("ArrowDown");
  await save();
  assert.deepEqual(saved().modules[0].config.cell, [0, 4, 12, 8], "the arrow key moved the tile");
  assert.equal(saved().modules[0].config.dedupe_events, true);
});

test("typed values update what depends on them in place", async t => {
  const todo = { position: 1, name: "Todoist", config: { cell: [0, 0, 12, 4], padding_x: 16, padding_y: 12, fontsize: 14, language: "en" } };
  const { page } = await open(t, base([todo], { model: "epd_12_in_48_colour_V2" }));
  await page.click(".tile");
  const mark = page.locator("#inspector .field:has(.secret) .err");
  assert.equal(await mark.isVisible(), true);
  await page.locator("#inspector input[type=password]").pressSequentially("k");
  assert.equal(await mark.isVisible(), false);
  await page.locator("#inspector .more > summary").click();
  const auto = page.getByRole("button", { name: /^Auto/ });
  const before = await auto.textContent();
  await page.locator("[data-key=padding_x]").fill("0");
  assert.notEqual(await auto.textContent(), before);
  await page.click("#undo");
  assert.equal(await page.locator("#inspector input[type=password]").inputValue(), "k");
  assert.equal(await page.locator("[data-key=padding_x]").inputValue(), "16");
});

test("both grid fields can be changed one after the other", async t => {
  const { page, saved, save } = await open(t, base([text([0, 0, 2, 2])]));
  await page.locator("#inspector .more > summary").click();
  await page.locator("[data-key=columns]").fill("6");
  await page.locator("[data-key=rows]").fill("8");
  await save();
  assert.deepEqual(saved().grid, { columns: 6, rows: 8 });
});

test("Backspace on a button of the inspector does not delete the tile, on the tile it does", async t => {
  const todo = { position: 1, name: "Todoist", config: { cell: [0, 0, 12, 4], padding_x: 16, padding_y: 12, fontsize: 14, language: "en" } };
  const { page } = await open(t, base([todo]));
  await page.click(".tile");
  await page.getByRole("button", { name: "Show", exact: true }).click();
  await page.keyboard.press("Backspace");
  assert.equal(await page.locator(".tile").count(), 1);
  await page.click(".tile", { position: { x: 10, y: 10 } });
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("ArrowDown");
  assert.match(await page.locator(".tile").getAttribute("aria-label"), /row 3,/);
  await page.keyboard.press("Backspace");
  assert.equal(await page.locator(".tile").count(), 0);
});

test("Ctrl+S in a grid field saves the typed number and leaves the cursor there", async t => {
  const { page, saved } = await open(t, base([text([0, 0, 2, 2])]));
  await page.locator("#inspector .more > summary").click();
  await page.locator("[data-key=columns]").focus();
  await page.keyboard.press("Control+a");
  await page.keyboard.type("6");
  await page.keyboard.press("Control+s");
  await page.waitForFunction(() => document.querySelector("#status").textContent.startsWith("Saved"));
  assert.equal(saved().grid.columns, 6);
  assert.equal(await page.evaluate(() => document.activeElement.dataset.key), "columns");
});

const towns = {
  hamb: [{ name: "Hamburg", label: "Hamburg, Germany", location: "Hamburg,DE", latitude: 53.55, longitude: 9.99 }],
  berl: [{ name: "Berlin", label: "Berlin, Germany", location: "Berlin,DE", latitude: 52.52, longitude: 13.41 }],
  neus: [{ name: "Neustadt", label: "Neustadt, Bavaria, Germany", location: "Neustadt,DE", latitude: 49.58, longitude: 10.61 }, { name: "Neustadt", label: "Neustadt, Hesse, Germany", location: "Neustadt,DE", latitude: 50.85, longitude: 9.11 }],
};
const findTowns = page => page.route("**/api/geocode**", r => r.fulfill({ json: towns[new URL(r.request().url()).searchParams.get("q").slice(0, 4).toLowerCase()] || [] }));
const weather = () => ({ position: 1, name: "Weather", config: { cell: [0, 0, 12, 4], padding_x: 16, padding_y: 12, fontsize: 14, language: "en", provider: "open-meteo", location: "Hamburg,DE", latitude: 53.55, longitude: 9.99 } });

test("a town that was typed but not picked is taken when there is only one, else asked for", async t => {
  const { page, save, saved } = await open(t, base([weather()]));
  await findTowns(page);
  await page.click(".tile");
  const town = page.locator("#inspector .place input");
  assert.equal(await town.inputValue(), "Hamburg, Germany");
  await town.fill("Berlin");
  await page.keyboard.press("Tab");
  await page.waitForFunction(() => document.querySelector("#inspector .place input").value === "Berlin, Germany");
  await save();
  assert.deepEqual([saved().modules[0].config.location, saved().modules[0].config.latitude], ["Berlin,DE", 52.52]);
  await town.fill("Neustadt");
  await page.locator("#inspector .more > summary").click();
  await page.getByText("Pick your town from the list").waitFor();
  await page.getByRole("option", { name: "Neustadt, Hesse, Germany" }).click();
  await save();
  assert.equal(saved().modules[0].config.latitude, 50.85);
  await town.fill("Nowhere at all");
  await page.keyboard.press("Tab");
  await page.getByText("Nothing found").waitFor();
  await town.fill("");
  await page.keyboard.press("Tab");
  assert.equal(await town.inputValue(), "Neustadt, Germany", "left empty, the town stays what it was");
});

test("a broken file is named with the place of the mistake", async t => {
  const { page, file } = await open(t, base([]));
  writeFileSync(file, '{\n  "modules": [],\n}');
  await page.reload();
  await page.getByRole("heading", { name: "The builder cannot open your page" }).waitFor();
  assert.match(await page.textContent("main"), /settings\.json has a mistake in line 3, column 1/);
  writeFileSync(file, JSON.stringify(base([text([0, 0, 12, 4])])));
  await page.getByRole("button", { name: "Try again" }).click();
  await page.waitForSelector(".tile");
});
