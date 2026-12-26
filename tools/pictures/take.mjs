// Takes the pictures in docs/images: the builder in a real browser, on the sample data of
// its gallery (TestDemo in internal/builder). Needs Playwright and ffmpeg:
//   make pictures            all of them
//   make pictures ONLY=drag  the ones whose name begins with "drag"
import { spawn, execFileSync } from "node:child_process";
import { createRequire } from "node:module";
import { copyFileSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const { chromium, devices } = createRequire(import.meta.url)("playwright");
const OUT = "docs/images";
const only = process.env.ONLY || "";
const browser = await chromium.launch({ executablePath: process.env.CHROME });
const servers = [];
process.on("exit", () => servers.forEach(s => s.kill("SIGINT")));

// open starts a builder on the demo page (page: false: on a new file) and opens it.
async function open({ page = true, evening = false, width = 1440, height = 900, scale = 2, device } = {}) {
  const dir = mkdtempSync(join(tmpdir(), "inkycal-pictures-"));
  const settings = join(dir, "settings.json");
  if (page) copyFileSync("tools/pictures/demo.json", settings);
  const server = spawn(process.env.DEMO, ["-test.run", "^TestDemo$", "-test.v", "-test.timeout", "0"], { env: { ...process.env, INKYCAL_DEMO: settings, TZ: "Europe/Berlin" } });
  servers.push(server);
  const url = await new Promise((resolve, reject) => {
    let out = "";
    server.stdout.on("data", d => { out += d; const m = out.match(/open (http:\S+)/); if (m) resolve(m[1]); });
    server.on("exit", code => reject(new Error(`the builder ended with ${code}: ${out}`)));
  });
  const context = await browser.newContext({ ...(device ? devices[device] : { viewport: { width, height }, deviceScaleFactor: scale }), colorScheme: evening ? "dark" : "light", locale: "en-GB" });
  const tab = await context.newPage();
  await tab.goto(url);
  await tab.waitForSelector("body:not(.loading):not(.busy)");
  await tab.waitForTimeout(700);
  return { tab, context, close: async () => { await context.close(); server.kill("SIGINT"); rmSync(dir, { recursive: true, force: true }); } };
}

const ffmpeg = (...args) => execFileSync("ffmpeg", ["-loglevel", "error", "-y", ...args]);

// shoot saves what the tab shows as docs/images/<name>.webp; clip is a selector or a box.
async function shoot(tab, name, clip) {
  const box = typeof clip === "string" ? await tab.locator(clip).first().boundingBox() : clip;
  const png = join(tmpdir(), `inkycal-${name}.png`);
  await tab.screenshot({ path: png, ...(box ? { clip: box } : {}) });
  ffmpeg("-i", png, "-quality", "88", "-compression_level", "6", join(OUT, `${name}.webp`));
  rmSync(png);
  console.log(`${OUT}/${name}.webp`);
}

// record films what happens during act as docs/images/<name>.webp, with a visible pointer that
// starts at x, y.
async function record(tab, name, [x, y], act, { fps = 20 } = {}) {
  await tab.evaluate(([x, y]) => {
    const arrow = document.createElement("canvas");
    Object.assign(arrow, { width: 44, height: 60 });
    Object.assign(arrow.style, { position: "fixed", left: 0, top: 0, width: "22px", height: "30px", zIndex: 99, pointerEvents: "none" });
    const c = arrow.getContext("2d");
    c.scale(2, 2);
    c.fill(new Path2D("M2 1v22l5.5-5 3.7 8.6 4-1.7-3.7-8.4 7.5-.6z"));
    c.lineWidth = 1.6;
    c.strokeStyle = "#fff";
    c.stroke(new Path2D("M2 1v22l5.5-5 3.7 8.6 4-1.7-3.7-8.4 7.5-.6z"));
    document.body.append(arrow);
    const point = (x, y) => (arrow.style.translate = `${x - 2}px ${y - 1}px`);
    point(x, y);
    window.addEventListener("pointermove", e => point(e.clientX, e.clientY), true);
  }, [x, y]);
  const dir = mkdtempSync(join(tmpdir(), "inkycal-film-"));
  const cast = await tab.context().newCDPSession(tab);
  const frames = [];
  cast.on("Page.screencastFrame", ({ data, metadata, sessionId }) => {
    frames.push({ data, at: metadata.timestamp });
    cast.send("Page.screencastFrameAck", { sessionId }).catch(() => {});
  });
  await cast.send("Page.startScreencast", { format: "png", everyNthFrame: 1 });
  await act();
  await cast.send("Page.stopScreencast");
  const list = frames.map(({ data, at }, i) => {
    writeFileSync(join(dir, `${i}.png`), Buffer.from(data, "base64"));
    return `file '${i}.png'\nduration ${((frames[i + 1]?.at ?? at + 1.5) - at).toFixed(3)}`;
  });
  writeFileSync(join(dir, "list.txt"), list.join("\n") + `\nfile '${frames.length - 1}.png'\n`);
  ffmpeg("-f", "concat", "-i", join(dir, "list.txt"), "-vf", `fps=${fps}`, "-c:v", "libwebp_anim", "-quality", "72", "-compression_level", "6", "-loop", "0", join(OUT, `${name}.webp`));
  rmSync(dir, { recursive: true });
  console.log(`${OUT}/${name}.webp (${frames.length} frames)`);
}

// glide moves the mouse like a hand does: slower at both ends.
async function glide(tab, [x0, y0], [x1, y1], ms = 800) {
  const start = Date.now();
  for (let t = 0; t < 1; ) {
    t = Math.min(1, (Date.now() - start) / ms);
    const e = t * t * (3 - 2 * t);
    await tab.mouse.move(x0 + (x1 - x0) * e, y0 + (y1 - y0) * e - Math.sin(Math.PI * t) * 14);
    await tab.waitForTimeout(12);
  }
}

const middle = async (tab, selector, n = 0) => {
  const b = await tab.locator(selector).nth(n).boundingBox();
  return [b.x + b.width / 2, b.y + b.height / 2];
};

const pictures = {
  // a tile into the bin, one from the gallery in its place, one to the top with another look
  async drag() {
    const { tab, close } = await open({ width: 1360, height: 820, scale: 1 });
    const page = await tab.locator("#page").boundingBox();
    const spot = (x, y) => [page.x + page.width * x, page.y + page.height * y];
    let at = spot(1.35, 0.55);
    await tab.mouse.move(...at);
    const wait = ms => tab.waitForTimeout(ms);
    const go = async (to, ms) => { await glide(tab, at, to, ms); at = to; };
    const carry = async (to, ms) => {
      await tab.mouse.down();
      await go(to, ms);
      await wait(350);
      await tab.mouse.up();
    };
    await record(tab, "drag", at, async () => {
      await wait(400);
      await go(spot(0.5, 0.78), 600);
      await carry(await middle(tab, "#bin"), 800);
      await wait(500);
      await go(await middle(tab, "[data-module=Agenda] .sheet"), 800);
      await carry(spot(0.55, 0.78), 1100);
      await wait(900);
      await go(await middle(tab, ".tile", 2), 500);
      await carry(spot(0.5, 0.05), 1200);
      await wait(700);
      await go(await middle(tab, "#tile-bar .swatch", 1), 600);
      await tab.mouse.down();
      await tab.mouse.up();
      await wait(600);
      await go(spot(1.35, 0.55), 700);
      await wait(1200);
    });
    await close();
  },
  // the whole window, by day and in the evening
  async builder() {
    for (const evening of [false, true]) {
      const { tab, close } = await open({ evening });
      await tab.locator(".tile").nth(1).click({ position: { x: 20, y: 20 } });
      await tab.waitForTimeout(500);
      await shoot(tab, evening ? "builder-dark" : "builder");
      await close();
    }
  },
  // the panel alone, as it hangs on the wall
  async wall() {
    for (const evening of [false, true]) {
      const { tab, close } = await open({ evening, height: 1000 });
      const b = await tab.locator("#frame").boundingBox();
      for (const part of ["#view-bar", "#gallery", "#inspector", "#free"]) await tab.locator(part).evaluate(el => (el.style.visibility = "hidden"));
      await shoot(tab, evening ? "wall-dark" : "wall", { x: b.x - 48, y: b.y - 24, width: b.width + 96, height: b.height + 72 });
      await close();
    }
  },
  // the assistant on a new file, step by step
  async assistant() {
    const { tab, close } = await open({ page: false, width: 1100, height: 860 });
    const next = async () => { await tab.click("#wizard-next"); await tab.waitForTimeout(500); };
    await shoot(tab, "assistant-1-display", "#wizard");
    await tab.locator("#wizard .option", { hasText: "7.5″ V2 (B)" }).click();
    await tab.waitForTimeout(500);
    await shoot(tab, "assistant-2-template", "#wizard");
    await tab.locator(".template", { hasText: "Family calendar" }).click();
    await tab.waitForTimeout(900);
    await tab.locator("#wizard .place input").pressSequentially("Hills");
    await tab.locator("#wizard .places button").first().waitFor();
    await shoot(tab, "assistant-3-things", "#wizard");
    await tab.locator("#wizard .places button").first().click();
    await tab.locator("[data-key=ical_urls-0]").fill("https://calendar.example/family.ics");
    await tab.keyboard.press("Tab");
    await tab.waitForTimeout(1500);
    await next();
    await shoot(tab, "assistant-4-updates", "#wizard");
    await close();
  },
  // single parts of the window
  async parts() {
    const { tab, close } = await open();
    await shoot(tab, "updates", await around(tab, "#inspector section >> nth=1"));
    await tab.locator(".tile").nth(1).click({ position: { x: 20, y: 20 } });
    await tab.locator("#inspector .help summary").first().click();
    await tab.waitForTimeout(500);
    await shoot(tab, "calendar-address", "#inspector");
    await tab.keyboard.press("Escape");
    await tab.keyboard.press("Control+k");
    await tab.keyboard.type("add we");
    await tab.waitForTimeout(400);
    await shoot(tab, "find", "#command");
    await close();
  },
  // another look for the page and for one tile
  async looks() {
    const { tab, close } = await open();
    await tab.locator(".tile").nth(3).click({ position: { x: 20, y: 20 } });
    await tab.locator("#inspector .swatch").nth(1).click();
    await tab.locator(".tile").nth(0).click({ position: { x: 20, y: 20 } });
    await tab.locator("#inspector .swatch").nth(2).click();
    await tab.keyboard.press("Escape");
    await tab.locator("#stage").click({ position: { x: 10, y: 10 } });
    await tab.locator("#inspector .font.serif").click();
    await tab.waitForTimeout(1200);
    const b = await tab.locator("#frame").boundingBox();
    await shoot(tab, "looks", { x: b.x - 40, y: b.y - 6, width: b.width + 80, height: b.height + 40 });
    await close();
  },
  async phone() {
    const { tab, close } = await open({ device: "iPhone 14" });
    await tab.tap('#tabs [data-sheet="gallery"]');
    await tab.waitForTimeout(700);
    await shoot(tab, "phone-gallery");
    await tab.locator(".tile").nth(1).tap();
    await tab.waitForTimeout(700);
    await shoot(tab, "phone-tile");
    await close();
  },
};

// around is the box around an element with some air.
async function around(tab, selector, air = 16) {
  await tab.locator(selector).first().scrollIntoViewIfNeeded();
  const b = await tab.locator(selector).first().boundingBox();
  return { x: b.x - air, y: b.y - air, width: b.width + 2 * air, height: b.height + 2 * air };
}

mkdirSync(OUT, { recursive: true });
await Promise.all(Object.entries(pictures).filter(([name]) => name.startsWith(only)).map(([, take]) => take()));
await browser.close();
