// The page: drag and drop, the keyboard, the gallery, the assistant.
import { test } from "node:test";
import assert from "node:assert/strict";
import { open, text, base } from "./open.mjs";

const cellsOf = page => page.evaluate(async () => (await import("./state.js")).cells());
const center = async (page, sel) => { await page.locator(sel).first().scrollIntoViewIfNeeded(); const b = await page.locator(sel).first().boundingBox(); return [b.x + b.width / 2, b.y + b.height / 2, b]; };
async function drag(page, from, to, { drop = true } = {}) {
  await page.mouse.move(...from);
  await page.mouse.down();
  await page.mouse.move(from[0] + 8, from[1] + 8, { steps: 3 });
  await page.mouse.move(...to, { steps: 12 });
  await page.waitForTimeout(120);
  if (drop) { await page.mouse.up(); await page.waitForTimeout(350); }
}
const three = () => base([text([0, 0, 12, 4]), text([0, 4, 12, 6], 2), text([0, 10, 12, 6], 3)]);

test("dragging a tile past its neighbour swaps them, one undo brings them back", async t => {
  const { page } = await open(t, three());
  const [x, y, b] = await center(page, ".tile");
  await drag(page, [x, y], [x, y + b.height * 1.5]);
  assert.deepEqual(await cellsOf(page), [[0, 6, 12, 4], [0, 0, 12, 6], [0, 10, 12, 6]]);
  await page.keyboard.press("Control+z");
  assert.deepEqual(await cellsOf(page), [[0, 0, 12, 4], [0, 4, 12, 6], [0, 10, 12, 6]]);
  assert.equal(await page.locator("#undo").isDisabled(), true);
});

test("Escape in the middle of a drag puts everything back and is no undo step", async t => {
  const { page } = await open(t, three());
  const [x, y, b] = await center(page, ".tile");
  await drag(page, [x, y], [x, y + b.height * 1.5], { drop: false });
  assert.notDeepEqual((await cellsOf(page))[1], [0, 4, 12, 6]);
  await page.keyboard.press("Escape");
  await page.mouse.up();
  await page.waitForTimeout(400);
  assert.deepEqual(await cellsOf(page), [[0, 0, 12, 4], [0, 4, 12, 6], [0, 10, 12, 6]]);
  assert.equal(await page.locator("#undo").isDisabled(), true);
  assert.equal(await page.locator("#hand").isVisible(), false);
  assert.equal(await page.evaluate(() => document.body.className.includes("arranging")), false, "the page picture is back");
});

test("a picture dragged from the gallery becomes a tile where it is dropped", async t => {
  const { page, save, saved } = await open(t, base([text([0, 0, 12, 4])]));
  const p = await page.locator("#page").boundingBox();
  await drag(page, (await center(page, "[data-module=Greek] .sheet")).slice(0, 2), [p.x + p.width / 2, p.y + p.height * 0.6]);
  const cells = await cellsOf(page);
  assert.equal(cells.length, 2);
  assert.ok(cells[1][1] >= 5 && cells[1][1] <= 11, `${cells[1]}`);
  await save();
  assert.equal(saved().modules[1].name, "Greek");
  assert.ok(saved().modules[1].config.size[0] > 0);
});

test("dropped beside the page nothing is added", async t => {
  const { page } = await open(t, base([text([0, 0, 12, 4])]));
  await drag(page, (await center(page, "[data-module=Greek] .sheet")).slice(0, 2), [420, 500]);
  assert.equal(await page.locator(".tile").count(), 1);
  assert.equal(await page.locator("#undo").isDisabled(), true);
});

test("a tile dropped on the bin is removed", async t => {
  const { page } = await open(t, three());
  const bin = await center(page, "#bin");
  await drag(page, (await center(page, ".tile")).slice(0, 2), bin.slice(0, 2));
  assert.deepEqual(await cellsOf(page), [[0, 4, 12, 6], [0, 10, 12, 6]]);
  await page.click("#toast button"); // Undo
  assert.equal((await cellsOf(page)).length, 3);
  assert.deepEqual((await cellsOf(page))[0], [0, 0, 12, 4], "undo has the place from before the drag");
});

test("a pulled edge takes room from the neighbour down to its minimum", async t => {
  const { page } = await open(t, three());
  await page.click(".tile");
  const [x, y, b] = await center(page, ".tile.selected .handle[data-edge=s]");
  const p = await page.locator("#page").boundingBox();
  await drag(page, [x, y], [x, y + p.height / 16 * 2]);
  assert.deepEqual(await cellsOf(page), [[0, 0, 12, 6], [0, 6, 12, 4], [0, 10, 12, 6]]);
});

test("arrow keys go past a neighbour, Ctrl+D copies, Ctrl+K finds", async t => {
  const { page } = await open(t, base([text([0, 0, 12, 4], 1, { text: "mine", fontsize: 31 }), text([0, 4, 12, 4], 2)]));
  await page.click(".tile");
  await page.keyboard.press("ArrowDown");
  assert.deepEqual(await cellsOf(page), [[0, 4, 12, 4], [0, 0, 12, 4]]);
  await page.keyboard.press("Control+d");
  assert.equal(await page.locator(".tile").count(), 3);
  assert.equal(await page.locator("#inspector textarea").first().inputValue(), "mine");
  assert.equal(await page.evaluate(async () => (await import("./state.js")).modules()[2].config.fontsize), 31, "a size set by hand is copied");
  await page.keyboard.press("Control+k");
  await page.keyboard.type("add greek");
  await page.keyboard.press("Enter");
  assert.equal(await page.locator(".tile").count(), 4);
});

test("several addresses pasted into one row become rows", async t => {
  const feeds = { position: 1, name: "Feeds", config: { cell: [0, 0, 12, 4], padding_x: 16, padding_y: 12, fontsize: 14, language: "en" } };
  const { page, save, saved } = await open(t, base([feeds]));
  await page.click(".tile", { position: { x: 10, y: 10 } });
  await page.locator("[data-key=feed_urls-0]").fill("http://a.test/1, http://a.test/2");
  await page.keyboard.press("Tab");
  assert.equal(await page.locator("#inspector .entry").count(), 3);
  assert.equal(await page.locator("[data-key=feed_urls-1]").inputValue(), "http://a.test/2");
  await page.getByRole("button", { name: "Remove this one" }).first().click();
  await save();
  assert.equal(saved().modules[0].config.feed_urls, "http://a.test/2");
});

test("the assistant asks for the town once and fills every weather tile", async t => {
  const w = (position, cell, name) => ({ position, name, config: { cell, padding_x: 16, padding_y: 12, fontsize: 14, language: "en", provider: "open-meteo" } });
  const { page, save, saved } = await open(t, base([w(1, [0, 0, 12, 4], "Weather"), w(2, [0, 4, 12, 8], "Fullweather")]));
  await page.route("**/api/geocode**", r => r.fulfill({ json: [{ name: "Hamburg", label: "Hamburg, Germany", location: "Hamburg,DE", latitude: 53.55073, longitude: 9.99302 }] }));
  await page.click("#wizard-open");
  for (let i = 0; i < 2; i++) await page.click("#wizard-next");
  assert.equal(await page.locator("#wizard .place").count(), 1);
  await page.locator("#wizard .place input").pressSequentially("Hamb");
  await page.getByRole("option", { name: "Hamburg, Germany" }).click();
  await page.click("#wizard-next");
  await page.click("#wizard-next");
  await save();
  for (const m of saved().modules) assert.deepEqual([m.config.location, m.config.latitude, m.config.longitude], ["Hamburg,DE", 53.551, 9.993]);
});

test("what a tile still needs is one click away, also after saving", async t => {
  const todo = { position: 1, name: "Todoist", config: { cell: [0, 0, 12, 4], padding_x: 16, padding_y: 12, fontsize: 14, language: "en" } };
  const { page } = await open(t, base([todo]));
  await page.getByRole("button", { name: "Enter your Todoist token" }).click();
  assert.equal(await page.evaluate(() => document.activeElement.dataset.key), "api_key");
  await page.click("#save");
  await page.locator("#toast button").click();
  assert.equal(await page.evaluate(() => document.activeElement.dataset.key), "api_key");
});

test("update times: hours are tapped, the last one stays", async t => {
  const { page, save, saved } = await open(t, base([text([0, 0, 12, 4])], { update_times: ["06:00"] }));
  await page.click("[data-key=hour-18]");
  await save();
  assert.deepEqual(saved().update_times, ["06:00", "18:00"]);
  await page.click("[data-key=hour-18]");
  await page.click("[data-key=hour-6]");
  await save();
  assert.deepEqual(saved().update_times, ["06:00"]);
});

test("a fast pull moves the edge, and nothing sticks to the mouse afterwards", async t => {
  const { page } = await open(t, three());
  await page.click(".tile");
  const [x, y] = await center(page, ".tile.selected .handle[data-edge=s]");
  const p = await page.locator("#page").boundingBox();
  await page.mouse.move(x, y);
  await page.mouse.down();
  await page.mouse.move(x, y + p.height / 16 * 2); // at once, far outside the handle
  await page.mouse.up();
  await page.waitForTimeout(350);
  const now = [[0, 0, 12, 6], [0, 6, 12, 4], [0, 10, 12, 6]];
  assert.deepEqual(await cellsOf(page), now);
  await page.mouse.move(x, y - 60);
  await page.mouse.move(x, y + 90, { steps: 5 });
  assert.deepEqual(await cellsOf(page), now, "a drag without a button");
  assert.equal(await page.evaluate(() => document.body.classList.contains("dragging")), false);
});

test("a fast pull out of the gallery adds the tile", async t => {
  const { page } = await open(t, base([text([0, 0, 12, 4])]));
  const p = await page.locator("#page").boundingBox();
  await page.mouse.move(...(await center(page, "[data-module=Greek] .sheet")).slice(0, 2));
  await page.mouse.down();
  await page.mouse.move(p.x + p.width / 2, p.y + p.height * 0.6);
  await page.mouse.up();
  await page.waitForTimeout(350);
  assert.equal(await page.locator(".tile").count(), 2);
});

test("Undo in a message takes back what the message says, or it is gone", async t => {
  const { page } = await open(t, three());
  await page.click(".tile");
  await page.locator("#tile-bar").getByRole("button", { name: "Remove" }).click();
  assert.match(await page.textContent("#toast"), /removed/);
  await page.click("[data-module=Greek]");
  assert.equal(await page.locator("#toast button").count(), 0, "Undo would now remove the new tile");
  await page.keyboard.press("Escape");
  await page.keyboard.press("Control+z");
  await page.keyboard.press("Control+z");
  assert.equal(await page.locator(".tile").count(), 3);
});

test("a new page wakes once a day, in the form and after undo", async t => {
  const { page, save, saved } = await open(t);
  const wakes = () => page.locator("#inspector [data-key=update_mode]").evaluate(el => el.value);
  for (let i = 0; i < 3; i++) await page.click("#wizard-next"); // an empty page skips one
  assert.equal(await page.locator("#wizard").isVisible(), false);
  assert.equal(await wakes(), "times", "the form shows another schedule than the settings have");
  await page.click("[data-module=Greek]");
  await page.keyboard.press("Escape");
  await page.keyboard.press("Control+z");
  assert.equal(await page.locator(".tile").count(), 0);
  assert.equal(await wakes(), "times");
  await save();
  assert.deepEqual(saved().update_times, ["06:00"]);
});

test("the button that says what a tile needs is inside flat tiles too", async t => {
  const todo = (position, name, cell) => ({ position, name, config: { cell, padding_x: 16, padding_y: 12, fontsize: 14, language: "en", provider: "open-meteo" } });
  const { page } = await open(t, base([todo(1, "Fullweather", [0, 0, 12, 3]), todo(2, "Todoist", [0, 3, 10, 2]), todo(3, "Stocks", [0, 5, 12, 1])]));
  for (const tile of await page.locator(".tile").all()) {
    const outer = await tile.boundingBox(), inner = await tile.locator(".todo button").boundingBox();
    assert.ok(inner.y >= outer.y - 6 && inner.y + inner.height <= outer.y + outer.height + 6, `${JSON.stringify(inner)} in ${JSON.stringify(outer)}`);
  }
});

test("an empty page: the assistant shows paper, asks for nothing and ends at the gallery", async t => {
  const { page } = await open(t);
  assert.equal(await page.textContent("#wizard-next"), "Use 7.5″ V2 (B)");
  assert.equal(await page.locator("#wizard .option").first().getAttribute("aria-pressed"), "true", "the chosen display comes first");
  await page.click("#wizard-next");
  await page.getByRole("button", { name: "Empty page" }).click();
  assert.match(await page.textContent("#wizard-body"), /When should it update/);
  await page.waitForTimeout(400);
  assert.equal(await page.evaluate(() => {
    const c = document.querySelector("#wizard .easel canvas");
    return [...c.getContext("2d").getImageData(0, 0, c.width, c.height).data].some(v => v && v < 200);
  }), false, "something is written on the empty page");
  await page.click("#wizard-back");
  assert.match(await page.textContent("#wizard-body"), /What should it show/);
  await page.click("#wizard-next");
  await page.click("#wizard-next");
  assert.match(await page.textContent("#toast"), /drag something onto your page/);
});

test("the assistant keeps its questions when you go back", async t => {
  const todo = { position: 1, name: "Todoist", config: { cell: [0, 0, 12, 4], padding_x: 16, padding_y: 12, fontsize: 14, language: "en" } };
  const { page } = await open(t, base([todo]));
  await page.click("#wizard-open");
  await page.click("#wizard-next");
  await page.click("#wizard-next");
  await page.locator("#wizard [data-key=api_key]").fill("wrong");
  await page.click("#wizard-next");
  await page.click("#wizard-back");
  assert.equal(await page.locator("#wizard [data-key=api_key]").inputValue(), "wrong");
});

test("a tile that cannot be drawn says why, and a click opens its settings", async t => {
  const bad = { position: 1, name: "Agenda", config: { cell: [0, 0, 12, 8], padding_x: 16, padding_y: 12, fontsize: 14, language: "en", ical_urls: "just nonsense" } };
  const { page } = await open(t, base([bad]));
  await page.locator(".todo .problem").click();
  assert.match(await page.textContent(".todo .problem"), /not a web address/);
  assert.match(await page.textContent("#module-error"), /not a web address/);
});

test("on a smaller display a tile grows to what it needs", async t => {
  const small = (position, cell) => ({ position, name: "Weather", config: { cell, padding_x: 16, padding_y: 12, fontsize: 14, language: "en", provider: "open-meteo", location: "Hamburg,DE", latitude: 53.55, longitude: 9.99 } });
  const { page } = await open(t, base([small(1, [0, 0, 12, 2]), text([0, 2, 12, 6], 2)]));
  await page.click("#display-chip");
  await page.locator("#display-list .option").filter({ hasText: "400 × 300" }).first().click();
  const [first, second] = await cellsOf(page);
  assert.ok(first[3] > 2, `still ${first}`);
  assert.equal(second[1], first[3], "the one below made room");
});

test("a display the builder does not know: it asks for yours", async t => {
  const { page } = await open(t, base([text([0, 0, 12, 4])], { model: "epd_99_in_9" }));
  assert.match(await page.textContent("#display-dialog"), /does not know the display "epd_99_in_9"/);
  assert.equal(await page.locator("#toast").isVisible(), false);
  await page.locator("#display-list .option").first().click();
  await page.waitForFunction(() => !document.body.classList.contains("arranging"));
});

test("on a full page a new tile gets a fair share", async t => {
  const { page } = await open(t, base([text([0, 0, 12, 16])]));
  await page.click("[data-module=Agenda]");
  const [, added] = await cellsOf(page);
  assert.ok(added[3] >= 4, `Agenda got ${added}`);
  assert.match(await page.textContent("#toast"), /got smaller to make room/);
});

test("a picture in the gallery shows where it would go, and what it needs is asked at once", async t => {
  const { page } = await open(t, base([text([0, 0, 12, 4])]));
  await page.hover("[data-module=Weather]");
  const slot = await page.locator("#slot").boundingBox();
  await page.click("[data-module=Weather]");
  await page.waitForTimeout(400);
  assert.equal(await page.locator("#slot").isVisible(), false);
  const tile = await page.locator(".tile").nth(1).boundingBox();
  assert.ok(Math.abs(slot.y - tile.y) < 3 && Math.abs(slot.height - tile.height) < 3, `${JSON.stringify(slot)} ${JSON.stringify(tile)}`);
  assert.equal(await page.evaluate(() => document.activeElement.dataset.key), "location");
  await page.keyboard.press("Control+z"); // nothing typed yet: it takes back the tile
  assert.equal(await page.locator(".tile").count(), 1);
});

test("the page follows the text size while it is pulled, as one step to undo", async t => {
  const { page } = await open(t, base([text([0, 0, 12, 4])]));
  await page.waitForSelector("body:not(.busy)");
  const drawn = page.waitForResponse(r => r.url().includes("/api/preview"));
  await page.locator("#inspector [data-key=scale]").evaluate(el => { el.value = 150; el.dispatchEvent(new Event("input", { bubbles: true })); });
  assert.equal(JSON.parse((await drawn).request().postData()).theme.scale, 1.5);
  assert.equal(await page.locator("#undo").isDisabled(), true, "not an undo step before it is let go");
  await page.locator("#inspector [data-key=scale]").evaluate(el => el.dispatchEvent(new Event("change", { bubbles: true })));
  await page.click("#undo");
  assert.equal(await page.locator("#inspector [data-key=scale]").inputValue(), "100");
});

test("the keyboard says what it did, Ctrl+K removes and turns", async t => {
  const { page, save, saved } = await open(t, three());
  await page.click(".tile");
  await page.keyboard.press("ArrowDown");
  assert.match(await page.textContent("#said"), /^Text & notes, column 1, row 7/);
  await page.keyboard.press("Control+k");
  await page.keyboard.type("delete");
  await page.keyboard.press("Enter");
  assert.equal(await page.locator(".tile").count(), 2);
  await page.keyboard.press("Control+k");
  await page.keyboard.type("rotate");
  await page.keyboard.press("Enter");
  await save();
  assert.equal(saved().orientation, 180);
});

test("a phone on its side keeps the page in view, and the assistant is in the page's sheet", async t => {
  const { page } = await open(t, three());
  await page.setViewportSize({ width: 844, height: 390 });
  await page.click("#tabs [data-sheet=gallery]");
  await page.waitForTimeout(500);
  const p = await page.locator("#page").boundingBox(), sheet = await page.locator("#gallery").boundingBox();
  assert.ok(p.height > 220 && p.x + p.width <= sheet.x, `${JSON.stringify(p)} beside ${JSON.stringify(sheet)}`);
  await page.click("#tabs [data-sheet=inspector]");
  await page.getByRole("button", { name: "Templates and setup" }).click();
  await page.waitForSelector("#wizard[open]");
});
