// Making a tile: what the palette and the templates both write for a new tile. The
// numbers (padding, grid, font rule) come from Go in the catalog; nothing here repeats them.
import { cellRect, autoFont } from "./grid.js";

// newTile is a tile without a place yet: the module's field defaults, then preset,
// then the catalog's padding and the language (those two the preset cannot change).
export function newTile(catalog, name, preset, language) {
  const meta = catalog.modules.find(m => m.name === name) || { fields: [] };
  const defaults = Object.fromEntries((meta.fields || []).filter(f => f.default !== undefined).map(f => [f.key, f.default]));
  const [px, py] = catalog.tile_padding;
  return { position: 0, name, config: { ...defaults, ...preset, padding_x: px, padding_y: py, language } };
}

// placeTile puts config's tile on cell: its pixel size (upstream reads it) and the
// automatic font size for its inner area.
export function placeTile(catalog, grid, config, cell, pageW, areaH) {
  config.cell = [...cell];
  const r = cellRect(grid, cell, pageW, areaH);
  config.size = [r.w, r.h];
  config.fontsize = autoFontOf(catalog, grid, config, pageW, areaH);
}

// moveTile puts config's tile on another cell, or on its own again after the page or the
// grid changed. A font size that was automatic for the size it had (config.size) stays so.
export function moveTile(catalog, grid, config, cell, pageW, areaH) {
  const { size: [w, h], fontsize } = config;
  const auto = autoFont(catalog.font_rule, w - 2 * (Number(config.padding_x) || 0), h - 2 * (Number(config.padding_y) || 0));
  placeTile(catalog, grid, config, cell, pageW, areaH);
  if (Number(fontsize) !== auto) config.fontsize = fontsize;
}

// innerOf is the area config's tile draws in where it is now: its cell minus padding.
export function innerOf(grid, config, pageW, areaH) {
  const r = cellRect(grid, config.cell, pageW, areaH);
  return [r.w - 2 * (Number(config.padding_x) || 0), r.h - 2 * (Number(config.padding_y) || 0)];
}

// autoFontOf is the automatic font size for config's tile where it is now.
export function autoFontOf(catalog, grid, config, pageW, areaH) {
  return autoFont(catalog.font_rule, ...innerOf(grid, config, pageW, areaH));
}
