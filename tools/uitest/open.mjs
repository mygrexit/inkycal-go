// Opens the builder in a real browser for the tests in this folder. They are not part of
// `make check`, because it needs Playwright (require("playwright") must find it):
//   make uitest            CHROME=/path/to/chrome for another browser
import { before, after } from "node:test";
import assert from "node:assert/strict";
import { createRequire } from "node:module";
import { spawn } from "node:child_process";
import { mkdtempSync, writeFileSync, readFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const { chromium } = createRequire(import.meta.url)("playwright");
const BIN = process.env.INKYCAL_BIN; // set by make uitest
let browser;
before(async () => { browser = await chromium.launch({ executablePath: process.env.CHROME, args: ["--no-sandbox"] }); });
after(() => browser.close());

// open starts a builder on the settings (none: a new file) and opens it.
export async function open(t, settings) {
  const dir = mkdtempSync(join(tmpdir(), "inkycal-ui-"));
  const file = join(dir, "settings.json");
  if (settings) writeFileSync(file, JSON.stringify(settings));
  const proc = spawn(BIN, ["--mode", "builder", "--settings", file, "--state-dir", join(dir, "state"), "--listen", "127.0.0.1:0"]);
  t.after(() => proc.kill());
  const url = await new Promise((res, rej) => {
    let out = "";
    proc.stdout.on("data", d => { out += d; const m = out.match(/open (http:\S+)/); if (m) res(m[1]); });
    proc.on("exit", c => rej(new Error("builder exited " + c)));
  });
  const page = await browser.newPage({ viewport: { width: 1500, height: 1000 } });
  t.after(() => page.close());
  page.on("pageerror", e => console.log("pageerror", e.message));
  await page.goto(url);
  await page.waitForSelector("#display-chip:not(:empty)");
  const saved = () => JSON.parse(readFileSync(file, "utf8"));
  const save = async () => {
    const done = page.waitForResponse(r => r.url().endsWith("/api/settings") && r.request().method() === "PUT");
    await page.click("#save");
    assert.equal((await done).status(), 200);
  };
  return { page, saved, save, file };
}

// text is a tile, base a settings file with these tiles.
export const text = (cell, position = 1, more = {}) => ({ position, name: "TextToDisplay", config: { cell, padding_x: 16, padding_y: 12, fontsize: 14, language: "en", source: "text", text: "hello", ...more } });
export const base = (modules, more = {}) => ({ model: "epd_7_in_5_v2_colour", update_interval: 60, orientation: 0, info_section: false, grid: { columns: 12, rows: 16 }, modules, ...more });
