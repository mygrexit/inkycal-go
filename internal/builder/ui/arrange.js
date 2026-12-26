// Where the tiles go when one of them is put somewhere else: the others make room for it.
// Cells are [col, row, colSpan, rowSpan] as in grid.js. Everything here is computed from the
// layout before the drag, so the others return to their places when the tile moves on.
import { fits, overlaps } from "./grid.js";

// Prices of a solution; the cheapest one wins. A step of a whole page (width or height)
// costs 1, for the tile in the hand more: it should land where it is held.
const HELD = 1.5;
// What it costs a tile to lose this share of its area. Rather move it than cut it, and
// rather cut two a little than one a lot.
const cutting = share => 2 * share + 3 * share * share;
const SAME_WAY = 0.3; // a tile makes room towards the place the held one left, not ahead of it
const REACH = [3, 4]; // how many columns and rows from the hand the tile may land

const put = (cells, i, cell) => cells.map((c, j) => (j === i ? cell : c));
const area = cell => cell[2] * cell[3];

// arrange puts tile i on want and returns all cells, or null when there is no room. from is
// where the tile was before (null for a new one). A pinned tile (its edge is being dragged)
// lands exactly on want.
export function arrange(grid, cells, mins, i, want, { from = null, pinned = false } = {}) {
  if (fits(grid, cells, want, i)) return put(cells, i, want);
  const flow = pinned ? [0, 0] : from ? [Math.sign(want[0] - from[0]), Math.sign(want[1] - from[1])] : [-1, -1];
  let best = null, limit = Infinity;
  for (const { cell, cost } of pinned ? [{ cell: want, cost: 0 }] : landings(grid, want, mins[i])) {
    if (cost >= limit) break;
    const rest = makeWay(grid, put(cells, i, cell), mins, [i], flow, limit - cost);
    if (rest) {
      limit = cost + rest.cost;
      best = rest.cells;
    }
  }
  return best;
}

// landings are the places near want, and smaller sizes there, the cheapest first.
function landings(grid, [wc, wr, wcs, wrs], [minC, minR]) {
  const out = [];
  for (let cs = wcs; cs >= Math.min(minC, wcs); cs--) {
    for (let rs = wrs; rs >= Math.min(minR, wrs); rs--) {
      if (cs < wcs && rs < wrs && (wcs - cs) * wrs !== (wrs - rs) * wcs) continue; // one side, or in proportion
      const cut = cutting(1 - (cs * rs) / (wcs * wrs));
      for (let dc = -REACH[0]; dc <= REACH[0]; dc++) {
        for (let dr = -REACH[1]; dr <= REACH[1]; dr++) {
          const c = wc + dc, r = wr + dr;
          if (c < 0 || r < 0 || c + cs > grid.columns || r + rs > grid.rows) continue;
          out.push({ cell: [c, r, cs, rs], cost: cut + HELD * (Math.abs(dc) / grid.columns + Math.abs(dr) / grid.rows) });
        }
      }
    }
  }
  return out.sort((a, b) => a.cost - b.cost);
}

// makeWay moves or trims every tile that a settled one covers, and in turn the ones those
// cover, for less than limit; null when that is not possible.
function makeWay(grid, cells, mins, settled, flow, limit) {
  const t = cells.findIndex((c, j) => !settled.includes(j) && settled.some(s => overlaps(c, cells[s])));
  if (t < 0) return { cells, cost: 0 };
  let best = null;
  for (const way of ways(grid, cells[t], mins[t], settled.map(s => cells[s]), flow)) {
    if (way.cost >= limit) break;
    const rest = makeWay(grid, put(cells, t, way.cell), mins, [...settled, t], flow, limit - way.cost);
    if (!rest) continue;
    limit = way.cost + rest.cost;
    best = { cells: rest.cells, cost: limit };
  }
  return best;
}

// ways lists how a tile can clear the settled ones: step aside in four directions, smaller
// if the page ends there, or give up the covered side. The cheapest first.
function ways(grid, tile, [minC, minR], settled, flow) {
  const out = [];
  const add = (cell, steps, along) => {
    if (cell[2] < Math.min(minC, tile[2]) || cell[3] < Math.min(minR, tile[3])) return;
    if (settled.some(s => overlaps(cell, s))) return;
    const cut = cutting(1 - area(cell) / area(tile));
    out.push({ cell, cost: steps + cut + (along && steps ? SAME_WAY : 0) });
  };
  const [c, r, cs, rs] = tile;
  const hit = settled.filter(s => overlaps(tile, s));
  const top = Math.min(...hit.map(s => s[1])), bottom = Math.max(...hit.map(s => s[1] + s[3]));
  const left = Math.min(...hit.map(s => s[0])), right = Math.max(...hit.map(s => s[0] + s[2]));

  // step aside; past every settled tile that is in the way there too
  const past = (from, step, blocked) => {
    let at = from;
    while (at !== null && blocked(at)) at = step(at);
    return at;
  };
  const down = past(bottom, y => (y < grid.rows ? y + 1 : null), y => settled.some(s => overlaps(s, [c, y, cs, Math.min(rs, grid.rows - y)])));
  if (down !== null && down < grid.rows) add([c, down, cs, Math.min(rs, grid.rows - down)], (down - r) / grid.rows, flow[1] > 0);
  const up = past(top, y => (y > 0 ? y - 1 : null), y => settled.some(s => overlaps(s, [c, y - Math.min(rs, y), cs, Math.min(rs, y)])));
  if (up) add([c, up - Math.min(rs, up), cs, Math.min(rs, up)], (r + rs - up) / grid.rows, flow[1] < 0);
  const east = past(right, x => (x < grid.columns ? x + 1 : null), x => settled.some(s => overlaps(s, [x, r, Math.min(cs, grid.columns - x), rs])));
  if (east !== null && east < grid.columns) add([east, r, Math.min(cs, grid.columns - east), rs], (east - c) / grid.columns, flow[0] > 0);
  const west = past(left, x => (x > 0 ? x - 1 : null), x => settled.some(s => overlaps(s, [x - Math.min(cs, x), r, Math.min(cs, x), rs])));
  if (west) add([west - Math.min(cs, west), r, Math.min(cs, west), rs], (c + cs - west) / grid.columns, flow[0] < 0);

  // or give up the covered side
  if (bottom < r + rs) add([c, bottom, cs, r + rs - bottom], 0);
  if (top > r) add([c, r, cs, top - r], 0);
  if (right < c + cs) add([right, r, c + cs - right, rs], 0);
  if (left > c) add([c, r, left - c, rs], 0);
  return out.sort((a, b) => a.cost - b.cost);
}

// grow is the largest cell around tile i that no other tile is in.
export function grow(grid, cells, i) {
  const [c, r, cs, rs] = cells[i];
  let best = cells[i];
  for (let c0 = c; c0 >= 0; c0--) {
    for (let r0 = r; r0 >= 0; r0--) {
      if (!fits(grid, cells, [c0, r0, c + cs - c0, r + rs - r0], i)) break;
      for (let c1 = c + cs; c1 <= grid.columns; c1++) {
        for (let r1 = r + rs; r1 <= grid.rows; r1++) {
          const cell = [c0, r0, c1 - c0, r1 - r0];
          if (!fits(grid, cells, cell, i)) break;
          if (area(cell) > area(best)) best = cell;
        }
      }
    }
  }
  return best;
}
