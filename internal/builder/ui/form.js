// Form logic for the inspector: turning input values into settings.json values and back.
// Field kinds come from modules.FieldKind in Go.

// typed tells the fields that report a change only when the user leaves them, so in the
// middle of a Tab or a click on something else; switches and lists do it at once.
export const typed = field => field.kind !== "bool" && field.kind !== "select";

// Addresses are separated by a new line or a comma, but may have commas of their own
// ("?types=1,2"). Such a list is stored as an array: in a text the panel splits at each one.
const betweenURLs = /\n|,\s|,(?=[a-z][a-z0-9+.-]*:\/\/)/i;
const isList = kind => kind === "url_list" || kind === "text_list";

// coerce turns an input's value into the settings.json value; undefined removes the key.
export function coerce(field, raw) {
  switch (field.kind) {
    case "bool":
      return Boolean(raw);
    case "number": {
      const s = String(raw).trim();
      if (s === "") return undefined;
      const n = Number(s);
      return Number.isFinite(n) ? n : undefined;
    }
    case "select": {
      const hit = (field.options || []).find(o => String(o) === String(raw));
      return hit === undefined ? undefined : hit;
    }
  }
  if (isList(field.kind)) {
    const items = String(raw).split(field.kind === "url_list" ? betweenURLs : "\n").map(s => s.trim()).filter(Boolean);
    if (field.kind === "url_list" && items.some(s => s.includes(","))) return items;
    return items.length ? items.join(", ") : undefined;
  }
  const s = String(raw ?? "").trim();
  return s === "" ? undefined : s;
}

// listOf reads a list like config.StringList: an array, or a text with commas.
export const listOf = value => (Array.isArray(value) ? value : String(value ?? "").split(",")).map(s => String(s).trim()).filter(Boolean);

// flag reads a switch like config.FlexBool: upstream files have "True" and "False" as text.
export const flag = value => String(value).trim().toLowerCase() === "true";

// display turns a settings.json value into the input's value. A switch without a value
// shows the module's default, as that is what the panel uses.
export function display(field, value) {
  if (field.kind === "bool") return flag(value === undefined ? field.default : value);
  if (value === undefined || value === null) return "";
  if (isList(field.kind)) return listOf(value).join("\n");
  return value;
}

export function visible(field, values) {
  const cond = field.show_if;
  return !cond || cond.values.some(v => String(v) === String(values[cond.key]));
}

// missing lists the required, visible fields that have no value. Without coordinates the
// place counts as missing too: picking it fills them in, they are under "More options".
export function missing(meta, values) {
  const keys = (meta.fields || [])
    .filter(f => f.required && visible(f, values))
    .filter(f => values[f.key] === undefined || values[f.key] === null || String(values[f.key]).trim() === "")
    .map(f => f.key);
  const place = (meta.fields || []).find(f => f.kind === "place");
  if (place && !keys.includes(place.key) && (keys.includes("latitude") || keys.includes("longitude"))) keys.unshift(place.key);
  return keys;
}

// question asks for the first thing a tile cannot do without: {key, text}, null when it has
// everything.
export function question(meta, values) {
  const key = meta && missing(meta, values)[0];
  if (!key) return null;
  return { key, text: meta.fields.find(f => f.key === key).ask };
}

// partition splits the visible fields into the essentials and "More options".
export function partition(meta, values) {
  const shown = (meta.fields || []).filter(f => visible(f, values));
  return { basic: shown.filter(f => !f.advanced), advanced: shown.filter(f => f.advanced) };
}

// unprintable: the panel's own fonts lack some letters of this text (emoji, Chinese …).
export const unprintable = text => /\p{Emoji_Presentation}|[^\p{Script=Latin}\p{Script=Greek}\p{Script=Cyrillic}\p{Script=Common}\p{Script=Inherited}]/u.test(text ?? "");

// placeName is a stored place in words: "Hamburg,DE" is "Hamburg, Germany".
export function placeName(location, lang) {
  const [, town, country] = String(location ?? "").match(/^(.*\S)\s*,\s*([A-Z]{2})$/) || [];
  const language = String(lang).startsWith("de") ? "de" : "en"; // what the panel speaks
  return town ? `${town}, ${new Intl.DisplayNames([language], { type: "region" }).of(country)}` : String(location ?? "");
}

// optionLabel is what a select shows for an option: a rendered example for date and
// time formats, the field's own label, or the value.
export function optionLabel(field, option, examples, lang) {
  const key = String(option);
  if ((field.key === "date_format" || field.key === "time_format") && examples && examples[lang] && examples[lang][key]) {
    return examples[lang][key];
  }
  if (field.labels && field.labels[key]) return field.labels[key];
  return key;
}

const PICTURES = ["Inkyimage", "Slideshow", "Inkyserver"];

// normalize fills in what older (upstream) settings leave implicit, so the inspector
// shows what the panel does: a TextToDisplay without "source" reads its filepath, a
// picture without "palette" is black and white (a new tile starts with the colour).
export function normalize(name, config) {
  if (name === "TextToDisplay" && !config.source) {
    const p = String(config.filepath || "").toLowerCase();
    const source = config.text ? "text" : p.startsWith("http://") || p.startsWith("https://") ? "url" : p ? "file" : "text";
    return { ...config, source };
  }
  if ((name === "Weather" || name === "Fullweather") && !config.provider) {
    return { ...config, provider: config.api_key ? "openweathermap" : "open-meteo" };
  }
  if (PICTURES.includes(name) && !config.palette) return { ...config, palette: "bw" };
  return config;
}

// selectRead turns a select's value into a change; "Other…" changes nothing until a
// value is typed into its text box.
export function selectRead(field, raw) {
  if (raw === "__custom") return { skip: true };
  return { value: coerce(field, raw) };
}
