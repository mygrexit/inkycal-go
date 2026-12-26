# Displays

Which e-paper displays work, how to tell which one you have, and how each of them was checked.

All of them are made by [Waveshare](https://www.waveshare.com/).

<!-- generated: displays -->
| Display | Pixels | Inks | `model` | Checked |
|---|---|---|---|---|
| **4.2″** | 400 × 300 | black, white | `epd_4_in_2` | byte by byte |
| **4.2″ (B/C)**<br>Red (B) or yellow (C). | 400 × 300 | black, white, red | `epd_4_in_2_colour` | byte by byte |
| **5.83″ V1**<br>The older version; a sticker on the back says V2 on newer ones. | 600 × 448 | black, white | `epd_5_in_83` | byte by byte |
| **5.83″ V1 (B/C)**<br>The older version; a sticker on the back says V2 on newer ones. | 600 × 448 | black, white, red | `epd_5_in_83_colour` | byte by byte |
| **5.83″ V2**<br>The current version; a sticker on the back says V2. | 648 × 480 | black, white | `epd_5_in_83_V2` | byte by byte |
| **5.83″ V2 (B)**<br>The current version; a sticker on the back says V2. | 648 × 480 | black, white (red is printed black) | `epd5in83b_V2` | byte by byte |
| **7.5″ V1**<br>The first 7.5″ panel. | 640 × 384 | black, white | `epd_7_in_5` | byte by byte |
| **7.5″ V1 (B/C)**<br>The first 7.5″ panel. Red (B) or yellow (C). | 640 × 384 | black, white, red | `epd_7_in_5_colour` | byte by byte |
| **7.5″ V2**<br>The most common 7.5″ panel. | 800 × 480 | black, white | `epd_7_in_5_v2` | byte by byte |
| **7.5″ V2 (B)**<br>The most common 7.5″ panel. | 800 × 480 | black, white, red | `epd_7_in_5_v2_colour` | byte by byte |
| **7.5″ HD**<br>Sold as HD or V3. | 880 × 528 | black, white | `epd_7_in_5_v3` | byte by byte |
| **7.5″ HD (B)**<br>Sold as HD or V3. | 880 × 528 | black, white, red | `epd_7_in_5_v3_colour` | byte by byte |
| **7.8″ IT8951 HAT** | 1872 × 1404 | black, white, dark grey | `7_in_8` | against the source only |
| **9.7″ IT8951 HAT** | 1200 × 825 | black, white, dark grey | `9_in_7` | against the source only |
| **10.3″ IT8951 HAT** | 1872 × 1404 | black, white, dark grey | `10_in_3` | against the source only |
| **12.48″** | 1304 × 984 | black, white | `epd_12_in_48` | byte by byte |
| **12.48″ V1 (B)**<br>Older colour version; the current one is V2. | 1304 × 984 | black, white, red | `epd_12_in_48_colour` | byte by byte |
| **12.48″ V2**<br>The current colour version; a sticker on the back says V2. | 1304 × 984 | black, white, red | `epd_12_in_48_colour_V2` | ✅ on a real panel, and byte by byte |
| **13.3″ (K)** | 960 × 680 | black, white | `epd_13_in_3` | byte by byte |
| **13.3″ (B)** | 960 × 680 | black, white, red | `epd_13_in_3_colour` | byte by byte |
| **No display (PNG, 7.5″ size)**<br>Writes the picture to a file, for trying things out. | 800 × 480 | a file | `image_file` | – |
| **No display (PNG, 12.48″ size)**<br>Writes the picture to a file, for trying things out. | 1304 × 984 | a file | `image_file_12_in_48` | – |
<!-- end -->

Write the `model` into [settings.json](settings.md#display), or pick the display in the [builder](builder.md). The
list and the names are those of upstream Inkycal, so a file you already have keeps working.

## Which one do I have?

Three things tell displays apart: the size, the pixels and the ink.

1. **Size.** Measure the picture area from corner to corner. 7.5″ is 19 cm, 12.48″ is 32 cm.
2. **Version.** Waveshare has sold several versions of the same size. Look at the back: newer ones have a sticker that
   says V2. The product page of your order names the pixels.
3. **Ink.** In Waveshare's names, (B) prints black, white and red, and (C) black, white and yellow. Without a letter
   it is black and white; the 13.3″ is called (K) then.

For a yellow display choose the red one of the same size, they work alike. Then set
[`colour_ink`](settings.md#display) to `"yellow"`, so the builder's preview has the right colour.

## What "checked" means

**On a real panel:** the 12.48″ V2 is the one this project was made for. It is the only display that has ever
shown a picture with this program.

**Byte by byte:** the driver sends exactly what upstream Inkycal sends. A script in
[tools/epdtrace](../tools/epdtrace) runs Inkycal's own Python driver without a display and writes down every command
and every byte. The [recordings](../internal/epd/testdata/trace) are compared with this program in every test run.
This finds mistakes in the translation. It cannot find a wrong wire or a pause that is too short.

**Against the source only:** upstream drives the three IT8951 displays with a C program, and there is no recording of
it. The driver was translated from it by hand.

<details>
<summary>Two small print items about the recordings</summary>

- On the 12.48″ V2, upstream asks one part of the display for its status once more than needed. This program leaves
  that question out, and it was tested on the real panel that way.
- Upstream crashes on the 5.83″ V2 (B), because it treats it as black and white and then misses the red part of the
  picture. The recording was made with that part added as "no red". That is why this display prints red as black
  here.

</details>

If you have one of the untested displays, it may simply work, or need a fix in its driver. Follow the
[installation](install.md) and look at the first picture before you build a frame around it.

## Connecting it

Displays with a Waveshare HAT sit on the 40 pins of the Pi, there is nothing to choose. The pins are those of
upstream Inkycal; if you use single wires, you find them in
[hat_linux.go](../internal/epd/hat_linux.go), [hat12_linux.go](../internal/epd/hat12_linux.go) for the 12.48″ and
[hatit8951_linux.go](../internal/epd/hatit8951_linux.go) for the IT8951.

The display talks to the Pi over SPI, which is off on a new Raspberry Pi OS. The [installer](install.md) switches it
on. By hand it takes one line in `/boot/firmware/config.txt` and a restart:

```ini
dtparam=spi=on
```

Afterwards this command names a device instead of an error:

```bash
ls /dev/spidev0.0
```

### The 12.48″ and the IT8951 displays need one more line

```ini
dtoverlay=spi0-0cs
```

Over SPI, a "chip select" pin tells a chip that it is meant. The 12.48″ display is made of four parts and has four of
them, on GPIO 7, 8, 17 and 18, which this program switches itself. Without the line, the Pi keeps 7 and 8 for itself
and the program stops with `is dtoverlay=spi0-0cs set?` in its log. The IT8951 displays use GPIO 8 in the same way;
without the line a fallback steps in, which nobody has tried yet.

> [!WARNING]
> All other displays need the Pi to switch GPIO 8. If you move from a 12.48″ to a smaller display, take the line out
> again, or the new display stays blank.

### VCOM, only for the IT8951 displays

Every IT8951 display needs its own voltage. It is printed on the flat cable, for example `-1.48`. Write it into
settings.json, with or without the minus sign:

```json
"model": "9_in_7",
"vcom": 1.48
```

Without it the program uses 2.0 volts, as upstream does.

These displays can show 16 shades of grey. Inkycal uses three of them: white, black, and a dark grey for what is red
elsewhere.

## Without a display

`image_file` and `image_file_12_in_48` write the page into a picture instead: `display_image.png` in the folder where
the program was started, and the same picture again as `getbuffer_image.png`, as in upstream Inkycal.

For a quick look at a page of any display you do not need them:

```bash
inkycal --mode dry-run --settings settings.json
```

This draws the page of your settings.json into `preview.png` and leaves the display alone.
