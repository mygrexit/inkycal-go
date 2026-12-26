// What there is to choose from: the groups of the gallery, and finding a command.

export const GROUPS = [
  ["weather", "Weather & time"],
  ["calendar", "Calendar & tasks"],
  ["info", "News, notes & fun"],
  ["pictures", "Pictures"],
];

export function paletteGroups(catalog) {
  const out = GROUPS.map(([id, title]) => ({ id, title, entries: [] }));
  const byId = Object.fromEntries(out.map(g => [g.id, g]));
  for (const meta of catalog.modules) {
    (byId[meta.group] || byId.info).entries.push({ title: meta.title, description: meta.description, name: meta.name });
  }
  return out.filter(g => g.entries.length);
}

// matching finds the commands of the command box: every word typed has to begin a word of
// the title or of its further words. Those found by the title alone come first.
export function matching(commands, query) {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  if (!words.length) return commands;
  const found = text => words.every(w => text.toLowerCase().split(/[\s(),]+/).some(o => o.startsWith(w)));
  const byTitle = commands.filter(c => found(c.title));
  return [...byTitle, ...commands.filter(c => !byTitle.includes(c) && found(`${c.title} ${c.words || ""}`))];
}
