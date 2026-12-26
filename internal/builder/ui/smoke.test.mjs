// The files that build the page need a browser; these checks catch the breakage a refactor
// of them would otherwise only show there.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync, readdirSync } from "node:fs";

const here = new URL(".", import.meta.url);
const read = name => readFileSync(new URL(name, here), "utf8");
const files = readdirSync(here).filter(f => f.endsWith(".js"));
const source = Object.fromEntries(files.map(f => [f, read(f)]));
const all = Object.values(source).join("\n");
const html = read("index.html");

const found = (text, pattern) => new Set([...text.matchAll(pattern)].map(m => m[1]));

test("every #id the scripts look up exists in index.html or is made by them", () => {
  const ids = new Set([...found(html, /\sid="([^"]+)"/g), ...found(all, /\bid: "([\w-]+)"/g)]);
  const used = found(all, /\$\("#([\w-]+)[" ]/g);
  assert.ok(used.size > 20, `only ${used.size} lookups found; did the $() helper change?`);
  assert.deepEqual([...used].filter(id => !ids.has(id)), [], "ids missing from index.html");
});

test("every icon in index.html and the scripts is drawn", () => {
  const icons = found(source["dom.js"].match(/const ICONS = \{[^}]+\}/)[0], /^ {2}(\w+):/gm);
  const used = [...found(html, /data-icon="([^"]+)"/g), ...found(all, /\bicon\("(\w+)"/g), ...found(all, /\biconButton\("(\w+)"/g)];
  assert.ok(used.length > 15, `only ${used.length} icons found`);
  assert.deepEqual(used.filter(name => !icons.has(name)), []);
});

test("every name a script imports is exported by its module, and used", () => {
  let imports = 0;
  for (const [file, text] of Object.entries(source)) {
    for (const [line, names, from] of text.matchAll(/^import \{([^}]+)\} from "\.\/([\w-]+\.js)";$/gm)) {
      imports++;
      const exported = found(source[from], /^export (?:async )?(?:function|const|let) ([\w$]+)/gm);
      const body = new Set(text.replace(line, "").replace(/^import .*$/gm, "").match(/[\w$]+/g));
      for (const name of names.split(",").map(n => n.trim()).filter(Boolean)) {
        assert.ok(exported.has(name), `${from} does not export ${name}, which ${file} imports`);
        assert.ok(body.has(name), `${file} imports ${name} without using it`);
      }
    }
  }
  assert.ok(imports > 40, `only ${imports} imports found`);
});

test("every API route the scripts call is served by the builder", () => {
  const routes = [...found(read("../builder.go"), /mux\.Handle(?:Func)?\("([A-Z]+ \/[^"]*)"/g)].map(r => r.replace(/\{\w+\}$/, ""));
  const calls = [...all.matchAll(/api\("([A-Z]+)", *[`"](\/api\/[\w-]+\/?)/g)].map(m => `${m[1]} ${m[2]}`);
  assert.ok(calls.length >= 7, `only ${calls.length} API calls found`);
  assert.deepEqual(calls.filter(c => !routes.includes(c)), [], "routes missing from builder.go");
});
