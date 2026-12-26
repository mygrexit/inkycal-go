import { test } from "node:test";
import assert from "node:assert/strict";
import { arrange, grow } from "./arrange.js";
import { overlaps, inside } from "./grid.js";

const grid = { columns: 12, rows: 16 };
const min = n => Array.from({ length: n }, () => [3, 2]);

function check(cells, mins, before) {
  cells.forEach((a, i) => {
    assert.ok(inside(grid, a), `${a} leaves the page`);
    assert.ok(a[2] >= Math.min(mins[i][0], before[i][2]) && a[3] >= Math.min(mins[i][1], before[i][3]), `${a} is below the minimum ${mins[i]}`);
    cells.forEach((b, j) => i < j && assert.ok(!overlaps(a, b), `${a} covers ${b}`));
  });
}

test("a tile on a free place moves nobody", () => {
  const cells = [[0, 0, 12, 4], [0, 4, 12, 4]];
  assert.deepEqual(arrange(grid, cells, min(2), 0, [0, 9, 12, 4], { from: cells[0] }), [[0, 9, 12, 4], [0, 4, 12, 4]]);
});

test("dragged past its neighbour, two bands change places", () => {
  const cells = [[0, 0, 12, 4], [0, 4, 12, 6], [0, 10, 12, 6]];
  assert.deepEqual(arrange(grid, cells, min(3), 0, [0, 6, 12, 4], { from: cells[0] }), [[0, 6, 12, 4], [0, 0, 12, 6], [0, 10, 12, 6]]);
  assert.deepEqual(arrange(grid, cells, min(3), 1, [0, 0, 12, 6], { from: cells[1] }), [[0, 6, 12, 4], [0, 0, 12, 6], [0, 10, 12, 6]]);
});

test("a small move over a neighbour changes nothing yet", () => {
  const cells = [[0, 0, 12, 4], [0, 4, 12, 6]];
  assert.deepEqual(arrange(grid, cells, min(2), 0, [0, 1, 12, 4], { from: cells[0] }), cells);
});

test("side by side, two tiles change places too", () => {
  const cells = [[0, 0, 6, 4], [6, 0, 6, 4], [0, 4, 12, 12]];
  assert.deepEqual(arrange(grid, cells, min(3), 0, [5, 0, 6, 4], { from: cells[0] }), [[6, 0, 6, 4], [0, 0, 6, 4], [0, 4, 12, 12]]);
});

test("a new tile pushes the ones below it down, in their order", () => {
  const cells = [[0, 0, 12, 4], [0, 4, 12, 4], [0, 8, 12, 4], [0, 4, 12, 4]];
  assert.deepEqual(arrange(grid, cells, min(4), 3, [0, 4, 12, 4]), [[0, 0, 12, 4], [0, 8, 12, 4], [0, 12, 12, 4], [0, 4, 12, 4]]);
});

test("on a full page the tile below a new one gets smaller", () => {
  const cells = [[0, 0, 12, 4], [0, 4, 12, 12], [0, 4, 12, 4]];
  assert.deepEqual(arrange(grid, cells, min(3), 2, [0, 4, 12, 4]), [[0, 0, 12, 4], [0, 8, 12, 8], [0, 4, 12, 4]]);
});

test("a dragged edge takes from the neighbour, exactly as far as it is dragged", () => {
  const cells = [[0, 0, 12, 4], [0, 4, 12, 12]];
  assert.deepEqual(arrange(grid, cells, min(2), 0, [0, 0, 12, 7], { pinned: true }), [[0, 0, 12, 7], [0, 7, 12, 9]]);
  assert.equal(arrange(grid, cells, min(2), 0, [0, 0, 12, 15], { pinned: true }), null, "the neighbour keeps its minimum");
});

test("a dragged edge moves a neighbour that has room behind it", () => {
  const cells = [[0, 0, 12, 4], [0, 4, 12, 4]];
  assert.deepEqual(arrange(grid, cells, min(2), 0, [0, 0, 12, 6], { pinned: true }), [[0, 0, 12, 6], [0, 6, 12, 4]]);
});

test("no room is null, not a broken page", () => {
  const cells = [[0, 0, 12, 16], [0, 0, 6, 8]];
  assert.equal(arrange(grid, cells, [[12, 10], [6, 8]], 1, [0, 4, 6, 8]), null);
});

test("grow fills the free space around a tile", () => {
  assert.deepEqual(grow(grid, [[2, 2, 3, 2], [0, 8, 12, 8]], 0), [0, 0, 12, 8]);
  assert.deepEqual(grow(grid, [[0, 0, 6, 4], [6, 0, 6, 4], [0, 4, 12, 12]], 0), [0, 0, 6, 4]);
});

// a small generator with a seed, so a failure can be repeated
function random(seed) {
  return n => {
    seed = (Math.imul(seed, 1103515245) + 12345) & 0x7fffffff;
    return seed % n;
  };
}

test("on random pages nothing ever overlaps, leaves the page or gets too small", () => {
  const rnd = random(7);
  let solved = 0, slowest = 0;
  for (let n = 0; n < 400; n++) {
    const cells = [], mins = [];
    for (let k = 0; k < 40 && cells.length < 9; k++) {
      const m = [2 + rnd(4), 1 + rnd(3)];
      const cell = [rnd(12), rnd(16), m[0] + rnd(6), m[1] + rnd(5)];
      if (inside(grid, cell) && cells.every(o => !overlaps(o, cell))) {
        cells.push(cell);
        mins.push(m);
      }
    }
    const i = rnd(cells.length), [, , cs, rs] = cells[i];
    const want = [rnd(13 - cs), rnd(17 - rs), cs, rs];
    const start = performance.now();
    const out = arrange(grid, cells, mins, i, want, { from: cells[i] });
    slowest = Math.max(slowest, performance.now() - start);
    if (!out) continue;
    solved++;
    check(out, mins, cells);
  }
  assert.ok(solved > 380, `${solved} of 400 solved`);
  assert.ok(slowest < 400, `the slowest took ${Math.round(slowest)} ms`);
});
