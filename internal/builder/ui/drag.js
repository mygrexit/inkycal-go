// Picking things up: a tile on the panel, one of its edges, or a picture from the gallery.
// Whatever is in the hand follows the pointer; on the page a slot shows where it would
// land, and the other tiles make room at once. Nothing is an edit before it is dropped.
import { $, h, calm, narrow, toast } from "./dom.js";
import { arrange } from "./arrange.js";
import { resizeCell } from "./grid.js";
import { state, modules, cells, grid, page, minimums, spansFor, rectOf, select, putOn, commit, makeTile, append, wishFor, titleOf } from "./state.js";
import { view, place, tileOf, render, arrangeOn, arrangeOff, scrollTowards, remove } from "./stage.js";
import { cut, drawSoon, isShown } from "./preview.js";
import { askNew } from "./inspector.js";

const SLOP = 5; // pixels a press may wander and still be a click

// press follows the pointer of e: start(ev) when it becomes a drag, then move(ev), end(ev)
// or cancel(); click() when it never did.
function press(e, on) {
  const el = e.currentTarget;
  let dragging = false, last = e;
  el.setPointerCapture(e.pointerId); // a fast pointer leaves the element with its first move
  const stop = new AbortController();
  const opts = { signal: stop.signal };
  const finish = () => {
    stop.abort();
    clearInterval(scrolling);
    document.body.classList.remove("dragging", "removable");
  };
  const cancel = () => {
    finish();
    if (dragging) on.cancel();
  };
  // at the edge of a page larger than the window it scrolls on
  const scrolling = setInterval(() => dragging && scrollTowards(last) && on.move(last), 16);
  el.addEventListener("pointermove", ev => {
    if (ev.pointerId !== e.pointerId) return;
    if (!ev.buttons) return cancel(); // the release went unseen
    last = ev;
    if (!dragging) {
      if (Math.hypot(ev.clientX - e.clientX, ev.clientY - e.clientY) < SLOP) return;
      dragging = true;
      document.body.classList.add("dragging");
      $("#toast").hidden = true; // the bin is there
      on.start(ev);
    }
    on.move(ev);
  }, opts);
  el.addEventListener("pointerup", ev => {
    if (ev.pointerId !== e.pointerId) return;
    finish();
    dragging ? on.end(ev) : on.click?.();
  }, opts);
  el.addEventListener("pointercancel", cancel, opts);
  window.addEventListener("keydown", ev => {
    if (ev.key !== "Escape" || !dragging) return;
    ev.preventDefault();
    ev.stopPropagation();
    cancel();
  }, { ...opts, capture: true });
}

// A plan tries places for tile i: i can be one past the last tile for a new one. It writes
// the cells into the settings as it goes, always from the state before the drag.
function plan(i, entry) {
  const before = modules().map(m => ({ cell: m.config.cell, size: m.config.size, fontsize: m.config.fontsize }));
  const start = before.map(b => b.cell);
  const mins = [...minimums(), ...(entry ? [spansFor(entry)] : [])];
  let last = "", best = null;
  const show = next => {
    modules().forEach((m, j) => {
      Object.assign(m.config, before[j]);
      if (String(next[j]) !== String(before[j].cell)) putOn(m.config, next[j]);
      place(tileOf(j), rectOf(next[j]));
    });
  };
  return {
    from: start[i],
    get cell() {
      return best?.[i];
    },
    // aim tries to put the tile on want (null: away from the page). keep holds on to the
    // last good place when there is no room.
    aim(want, { keep, ...options } = {}) {
      if (String(want) === last) return;
      last = String(want);
      const next = want && arrange(grid(), entry ? [...start, want] : start, mins, i, want, { from: start[i], ...options });
      if (!next && keep) return;
      best = next;
      show(next || start);
      if (!isShown()) drawSoon(60);
    },
    back() {
      show(start);
    },
  };
}

// ---------- the hand ----------

// hold shows canvas in the hand, box pixels large, gripped at (gx, gy) inside it.
function hold(canvas, box, gx, gy) {
  const hand = $("#hand");
  hand.replaceChildren(canvas);
  hand.style.width = `${box.width}px`;
  hand.style.height = `${box.height}px`;
  hand.style.transformOrigin = `${gx}px ${gy}px`;
  hand.hidden = false;
  return {
    move(ev) {
      hand.style.translate = `${ev.clientX - gx}px ${ev.clientY - gy}px`;
    },
    // over is the cell of the page the tile in the hand is over, null when it is not.
    over(ev, [cs, rs]) {
      const area = $("#tiles").getBoundingClientRect(), g = grid();
      if (ev.clientX < area.left - 20 || ev.clientX > area.right + 20 || ev.clientY < area.top - 20 || ev.clientY > area.bottom + 20) return null;
      const within = (v, max) => Math.max(0, Math.min(max, Math.round(v)));
      return [
        within((ev.clientX - gx - area.left) / (area.width / g.columns), g.columns - cs),
        within((ev.clientY - gy - area.top) / (area.height / g.rows), g.rows - rs),
        cs, rs,
      ];
    },
    // drop lets it glide onto target (an element) and empties the hand.
    async drop(target) {
      const to = target?.getBoundingClientRect();
      if (to && !calm()) {
        const now = getComputedStyle(hand);
        await hand.animate([
          { translate: now.translate, width: now.width, height: now.height, scale: now.scale, rotate: now.rotate },
          { translate: `${to.left}px ${to.top}px`, width: `${to.width}px`, height: `${to.height}px`, scale: 1, rotate: "0deg" },
        ], { duration: 200, easing: "cubic-bezier(.2,.9,.3,1)" }).finished;
      }
      hand.hidden = true;
    },
  };
}

// showSlot marks a cell of the page, none without one.
export function showSlot(cell) {
  const slot = $("#slot");
  slot.hidden = !cell;
  if (cell) place(slot, rectOf(cell));
}

const overBin = ev => {
  const r = $("#bin").getBoundingClientRect();
  return ev.clientX > r.left && ev.clientX < r.right && ev.clientY > r.top && ev.clientY < r.bottom;
};

// ---------- what can be picked up ----------

// liftTile starts moving tile i, or dragging the edge under the pointer.
export function liftTile(e, i, el) {
  const edge = e.target.dataset.edge;
  select(i);
  el.focus({ preventScroll: true });
  if (edge) return pullEdge(e, i, edge);
  let hand, moving;
  const leave = on => {
    $("#bin").classList.toggle("over", on);
    $("#hand").classList.toggle("leaving", on);
  };
  const settle = async target => {
    leave(false);
    showSlot(null);
    await hand.drop(target);
    el.classList.remove("lifted");
  };
  press(e, {
    click() {
      if (narrow()) document.body.dataset.sheet = "inspector";
    },
    start() {
      document.body.classList.add("removable");
      const box = el.getBoundingClientRect();
      const canvas = h("canvas");
      moving = plan(i);
      arrangeOn();
      if (!cut(state.ids[i], canvas)) canvas.className = "sample";
      hand = hold(canvas, box, e.clientX - box.left, e.clientY - box.top);
      el.classList.add("lifted");
    },
    move(ev) {
      const bin = overBin(ev);
      leave(bin);
      hand.move(ev);
      moving.aim(bin ? null : hand.over(ev, moving.from.slice(2)));
      showSlot(bin ? null : moving.cell || moving.from);
    },
    end(ev) {
      if (overBin(ev)) {
        moving.back();
        settle(null);
        remove(i);
        return;
      }
      if (!moving.cell) moving.back();
      settle(el);
      commit();
    },
    cancel() {
      moving.back();
      settle(el);
      render();
      arrangeOff();
    },
  });
}

function pullEdge(e, i, edge) {
  let moving;
  const min = spansFor(modules()[i]), stage = $("#stage");
  const x0 = e.clientX + stage.scrollLeft, y0 = e.clientY + stage.scrollTop;
  press(e, {
    start() {
      moving = plan(i);
      arrangeOn();
    },
    move(ev) {
      const p = page(), g = grid();
      const dc = Math.round((ev.clientX + stage.scrollLeft - x0) / ((p.pageW / g.columns) * view.scale));
      const dr = Math.round((ev.clientY + stage.scrollTop - y0) / ((p.areaH / g.rows) * view.scale));
      moving.aim(resizeCell(moving.from, edge, dc, dr, min, g), { pinned: true, keep: true });
    },
    end: () => commit(),
    cancel() {
      moving.back();
      commit();
    },
  });
}

// liftNew starts dragging a new tile out of the gallery: canvas is what the hand shows,
// card the picture it comes from. click is what a press without a drag does.
export function liftNew(e, name, canvas, card, click) {
  let hand, entry, moving, wish;
  press(e, {
    click,
    start() {
      entry = makeTile(name);
      wish = wishFor(entry);
      moving = plan(modules().length, entry);
      const r = rectOf([0, 0, ...wish]);
      const box = { width: r.w * view.scale, height: r.h * view.scale };
      const from = card.getBoundingClientRect();
      hand = hold(canvas, box, ((e.clientX - from.left) / from.width) * box.width, ((e.clientY - from.top) / from.height) * box.height);
      arrangeOn();
    },
    move(ev) {
      hand.move(ev);
      const over = hand.over(ev, wish);
      moving.aim(over);
      showSlot(moving.cell);
      $("#hand").classList.toggle("refused", Boolean(over) && !moving.cell);
    },
    async end(ev) {
      const cell = moving.cell, over = hand.over(ev, wish);
      if (!cell) moving.back();
      $("#hand").classList.remove("refused");
      const landed = hand.drop(cell ? $("#slot") : null);
      if (cell) {
        append(entry, cell);
        commit();
        if (!askNew()) tileOf(modules().length - 1)?.focus({ preventScroll: true });
      } else {
        render();
        arrangeOff();
        if (over) toast(`No room for ${titleOf(entry)}: make another tile smaller first.`);
      }
      await landed;
      showSlot(null);
    },
    cancel() {
      moving.back();
      $("#hand").classList.remove("refused");
      hand.drop(null);
      showSlot(null);
      render();
      arrangeOff();
    },
  });
}
