# The builder

The builder is where you make your page: you arrange it in the browser, and what you see is what the panel
will draw.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/builder-dark.webp">
  <img src="images/builder.webp" alt="The builder with a page for a 12.48 inch panel, the calendar tile selected">
</picture>

On the left is the **gallery** with everything a page can show. In the middle hangs your **page**. On the
right are the **settings**, of the page or of the tile you have clicked. A **tile** is one module on the page.

## Open it

On your computer, in the folder you got from GitHub ([Try it on your computer](../README.md#try-it-on-your-computer)):

```bash
go run ./cmd/inkycal --mode builder --settings settings.json
```

It prints an address that ends in `#token=…`. Open it in a browser. The token keeps other people in your
network out of your calendars, and it stays the same, so you can bookmark the address. `Ctrl+C` in the
terminal stops the builder.

[On the Pi](#on-the-pi-and-on-your-phone) it works the same way, and then you can reach it from your phone.

## Your first page

For a new file the **assistant** opens by itself. Later you find it at the top of the window.

| First | then |
|---|---|
| <img src="images/assistant-1-display.webp" alt="Step 1: the displays, drawn to scale"> | <img src="images/assistant-2-template.webp" alt="Step 2: finished pages to start from"> |
| **1. Your display.** They are drawn to scale. Type `7.5 red` to find yours. | **2. A page to start from.** Or the empty one. |
| <img src="images/assistant-3-things.webp" alt="Step 3: town and calendar"> | <img src="images/assistant-4-updates.webp" alt="Step 4: update times and battery"> |
| **3. Your things.** The town for the weather, the address of your calendar. Each is asked for once, even if several tiles need it. | **4. When it updates.** With a rough guess how long the battery lasts. |

Then press **Save**. That writes `settings.json`, the one file the panel needs.

## Arrange the page

<img src="images/drag.webp" alt="Dragging a module onto the page and a tile to another place; the others make room">

| To | do this |
|---|---|
| add a tile | drag it out of the gallery, or click it; while you point at it, a blue field shows where a click puts it |
| move a tile | drag it; the others make room, and nothing is final before you let go |
| change its size | drag an edge or a corner |
| remove it | drag it to *Drop here to remove* at the bottom, or press `Delete`; *Undo* brings it back |
| copy it, or let it fill the space around it | use the dark bar beside the selected tile |
| take back a step | `Ctrl+Z`, as often as you like |

On a full page the others give up what they can spare. When that is not enough, the builder says so: make a tile
smaller first.

## Fill the tiles

Click a tile and its settings appear on the right. What it cannot work without comes first, everything else is
under **More options**. For a new tile the cursor is already in the field it needs. A tile that still needs something
shows a pale example and a button that says what; one that cannot be drawn says why, and a click takes you to its
settings.

**Weather** wants the name of your town. Type a few letters and pick it from the list; no account needed. The next
weather tile knows it already.

**Calendars** want a secret address that ends in `.ics`. *Where do I find this address?* explains it for Google,
Apple, Outlook, Nextcloud and waste collection dates. As soon as you paste one, the builder reads it and shows
what comes next, so you know it is the right one:

<img src="images/calendar-address.webp" width="380" alt="The settings of the calendar: the address with the next three events below it, and the help">

> [!WARNING]
> Such an address is like a key: whoever has it can read the calendar. It is stored in `settings.json`, so do
> not post that file.

What every module can do is in [Modules](modules.md).

## Give it a look

With no tile selected, **Look of the page** sets paper, ink, type and text size for everything. A tile can have
its own look on top of that: here the weather is red and the word of the day black, and the page is set in the
serif type.

<img src="images/looks.webp" width="560" alt="A page with a red and a black tile, in serif type">

The builder only offers the inks your panel has. Your own fonts work too: upload a `.ttf` or `.otf` under
**Fine-tune**.

## When it updates

<img src="images/updates.webp" width="380" align="right" alt="The hours of the day to tap, and the battery estimate">

Under **Updates** you tap the hours at which the panel should wake up, or type a time in between. Below it stands
how long the battery should last. That is a calculation, not a promise: Wi-Fi and cold rooms make a difference.
[Battery mode](battery.md) says what makes it last longer.

**Every few minutes** is for a frame on a cable.

<br clear="right">

## Look closely

At the bottom of the window you choose how you look at the page:

- **Wall**: the whole panel in its frame.
- **Real size**: about as large as the real one, to check whether you can read it from across the room.
- **Pixels**: every pixel exactly as the panel gets it, with only its own inks.

The sun and moon switch between day and evening light. The round arrow fetches weather and calendars again;
otherwise the builder keeps them for ten minutes.

## Save

**Save** (`Ctrl+S`) writes `settings.json`. The version before it stays next to it as `settings.json.bak`, so one
bad save is never the end.

The panel reads the file when its program starts. A frame on battery does that every time it wakes. One that stays on
needs a restart after you have saved:

```bash
sudo systemctl restart inkycal-go
```

If you made the page on your computer, [copy the file to the Pi](install.md#2-put-a-settingsjson-on-the-card) first.

## On the Pi and on your phone

Start the builder on the Pi so that your network can reach it:

```bash
sudo inkycal --mode builder --listen 0.0.0.0:8080
```

It opens the settings the panel uses. Open the printed address on any device at home. On a phone, **Add** and
**Page** replace the two sides; under **Page** you also find the assistant and the evening light. Drag tiles with your
finger; out of the gallery you pull them up.

<img src="images/phone-gallery.webp" width="260" alt="The gallery on a phone"> <img src="images/phone-tile.webp" width="260" alt="A selected tile on a phone">

> [!NOTE]
> A frame in battery mode switches itself off after an update. [Keep it on](battery.md#keep-the-pi-on) while you work on it, and
> stop the builder with `Ctrl+C` when you are done.

> [!WARNING]
> The connection is not encrypted. Use it at home, not in a network you share with strangers.

## Keyboard

| Key | What it does |
|---|---|
| `Ctrl+K` | find anything: a tile, a module to add, something to do with the page |
| `Tab` | go from tile to tile |
| arrows | move the selected tile |
| `Shift` + arrows | change its size |
| `Ctrl+D` | copy it |
| `Delete` | remove it |
| `Esc` | let go of it |
| `Ctrl+Z`, `Ctrl+Shift+Z` | undo, redo |
| `Ctrl+S` | save |

On a Mac it is `⌘` instead of `Ctrl`.

`Ctrl+K` finds what you type, so you never have to look for a button:

<img src="images/find.webp" width="420" alt="The search box with the words add we and what it found">

## Coming from the Inkycal web generator

Open the file it made with `--settings`. The builder understands it and puts its modules, which are stacked there,
onto a grid. Nothing is written until you save. [More about moving from Inkycal](from-inkycal.md).
