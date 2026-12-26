# Troubleshooting

Find what you see on the panel, what it means and what to do about it.

To look at anything on the Pi you have to log in. A battery frame switches itself off after about a minute, so
[keep it on](battery.md#keep-the-pi-on) first.

## A tile shows a short text instead of its content

The other tiles still work. The text starts with the name of the module, for example
`Todoist: access denied – check the API key in settings.json`. On a narrow tile the end is cut off with `…`; the
beginning is enough to find it here. The [builder](builder.md) explains the same problem in more words.

The texts are in English or German, depending on the `language` of the tile.

### Something to fix in the settings

| On the panel | What it means | What to do |
|---|---|---|
| not set up yet – fill it in with the builder<br>*noch nicht eingerichtet – im Builder ausfüllen* | A setting is empty that this module needs, such as an address or a key | Click the tile in the builder and fill in the marked field |
| a setting has the wrong format – enter it again in the builder<br>*eine Einstellung hat das falsche Format – im Builder neu eingeben* | For example a word where a number belongs. Usually from editing `settings.json` by hand | Enter it again in the builder |
| tile too small – make it bigger in the builder<br>*Kachel zu klein – im Builder vergrößern* | The module does not fit into this tile | Make the tile bigger |
| inner margin larger than the tile – make it smaller in the builder<br>*Innenabstand größer als die Kachel – im Builder verkleinern* | The margins leave no room for the content | Make the margin smaller, or the tile bigger |
| invalid style – choose it again in the builder<br>*ungültiger Stil – im Builder neu wählen* | The tile's own look has a font, size or colour that does not exist | Choose the look of the tile again |
| this module no longer exists – remove the tile<br>*dieses Modul gibt es nicht mehr – Kachel entfernen* | This program has no module with that name. Upstream Inkycal has some that are [missing here](from-inkycal.md#what-is-missing) | Remove the tile. If you typed the name yourself, compare it with [modules.md](modules.md) |

### A wrong key or address

| On the panel | What it means | What to do |
|---|---|---|
| access denied – check the API key in settings.json<br>*Zugang abgelehnt – API-Schlüssel in settings.json prüfen* | The service does not accept the key, token or secret calendar address | Copy it again from the service, without spaces. If you made a new one there, the old one no longer works |
| the address shows a web page, not a calendar – use the iCal address<br>*Adresse liefert eine Webseite statt eines Kalenders – iCal-Adresse verwenden* | You entered the address from your browser. The panel needs the one that ends in `.ics` | The builder's help next to the address field says where to find it |
| address or file not found – check it in the builder<br>*Adresse oder Datei nicht gefunden – im Builder prüfen* | The service has nothing at this address, or the file is not on the Pi | Copy the whole address again, or check the path of the file |

### Mostly gone by itself

These come from the service or your network. You only see them if the tile has no older data to show instead.

| On the panel | What it means | What to do |
|---|---|---|
| no connection<br>*keine Verbindung* | The server could not be reached | If all tiles say so, check your Wi-Fi. If it is only one, check its address for a typing mistake |
| service not available right now – next try at the next update<br>*Dienst gerade nicht erreichbar – nächster Versuch beim nächsten Aufwachen* | The service is down, or it was asked too often | Wait. If it stays, update less often |
| service does not answer – next try at the next update<br>*Dienst antwortet nicht – nächster Versuch beim nächsten Aufwachen* | The answer took too long | Wait. If it stays, remove the tile, because it costs [battery](battery.md#make-the-battery-last-longer) |
| service sent data it cannot read – next try at the next update<br>*Dienst lieferte unlesbare Daten – nächster Versuch beim nächsten Aufwachen* | The answer is not what this tile expects. For example, it is not a news feed, or a Wi-Fi login page answered instead | Open the address in a browser and look |

### Everything else

| On the panel | What it means | What to do |
|---|---|---|
| error – see journalctl -u inkycal-go<br>*Fehler – Details mit journalctl -u inkycal-go* | A problem without its own text | Look for `module failed` in the [log](#useful-commands) |
| settings.json has no modules | The page is empty | Add tiles in the [builder](builder.md) |
| settings.json: no tile fits the grid – fix it with the builder | No tile has a valid place on the page | Open the page in the builder and place the tiles again |

## The bottom line says "im 2: X" or "im 2: cache"

This is the info line. The number counts the tiles by their `position` in `settings.json`.

| In the line | Meaning |
|---|---|
| `im 2: X` | The second tile failed. It shows a text from the tables above, or it is missing |
| `im 2: cache` | The second tile shows older data, or one of its calendars could not be loaded |
| `Battery: 80%` | The charge of the PiSugar. With `image_hash` it changes in steps of ten only, because every change means a redraw |
| `Low battery! (10%)` | Below 20 %. Charge it soon |

## A tile is missing

A tile without a place on the grid is left out, and so is one that lies on top of an earlier one. The log says which:
`cell [0 7 12 2] overlaps module 5`. Open the page in the builder; it does not let you save two tiles on the same
spot.

## No picture at all

First ask the program:

```bash
systemctl status inkycal-go
journalctl -u inkycal-go -b
```

If the service is unknown, the installer did not get to its end: [run it again](install.md#3-run-the-installer) and
read its last lines. If it restarts every 30 seconds, it stops with one of these messages:

| In the log | What to do |
|---|---|
| `no settings.json found` | Copy the file to the [boot partition](install.md#2-put-a-settingsjson-on-the-card) |
| `invalid character …`, `unexpected end of JSON input` | `settings.json` is damaged, often by a comma too many or too few after editing by hand. Fix it, or go back to `settings.json.bak`, the version before the last save in the builder |
| `model is missing`, `display model "…" not supported` | Enter the model as it is written in [displays.md](displays.md) |
| `update time "…": want HH:MM` | Write the time like `"06:00"` |
| `orientation must be 0 or 180` | These are the only two |
| `gpio …: … (is dtoverlay=spi0-0cs set?)` | The 12.48″ panel needs [one more line](displays.md#the-1248-and-the-it8951-displays-need-one-more-line) in `config.txt`. If it is there, another program uses the pins, see the next row |
| `gpio …: device or resource busy` | Another program uses the panel: an old Python Inkycal, or an `inkycal` you started by hand while the service was running |

If the program runs and says `cycle failed`, it could not talk to the panel:

| In the log | What to do |
|---|---|
| `open /dev/spidev0.0 (is SPI enabled?)` | Switch SPI on with `sudo raspi-config nonint do_spi 0` and restart the Pi |
| `panel stays busy, check wiring and power`, `part … stays busy`, `IT8951 HRDY stays low` | Switch the Pi off, then push the flat cable and the board firmly into place. Check that `model` is exactly your panel, including V1, V2 or V3 |

If the log shows `cycle done` with `refreshed=true` and no error, but the panel stays white or shows noise, `model` is
probably wrong. [Which one do I have?](displays.md#which-one-do-i-have)

## The picture is old

- **Nothing has changed.** If the new page is the same as the old one, the panel is not redrawn. The log says
  `image unchanged, skipping refresh`. To force a redraw, see `--mode clear` [below](#useful-commands).
- **The page has an old date.** The Pi has not updated since then. If you can log in, go on with
  [No picture at all](#no-picture-at-all): when `settings.json` is damaged, the old picture stays. In battery mode the
  Pi then also stays on until the battery is empty.
- **You cannot log in either.** See [The Pi never wakes up again](#the-pi-never-wakes-up-again).
- **It updates, but at the wrong time.** The update times follow the time zone of the Pi. Look at it with
  `timedatectl` and change it, for example, with `sudo timedatectl set-timezone Europe/Berlin`.

## I saved in the builder, but the panel shows the old page

A Pi that stays on (on a power supply, on USB power or with the maintenance file) reads `settings.json` only when the
program starts. Restart it after saving:

```bash
sudo systemctl restart inkycal-go
```

If you made the page on your computer, the file still has to get
[to the Pi](install.md#2-put-a-settingsjson-on-the-card).

## The Pi never wakes up again

1. **Charge it.** An empty battery is the most likely reason. Plug USB power into the PiSugar.
2. **Create the maintenance file** on the SD card, as described in [Keep the Pi on](battery.md#keep-the-pi-on), so that
   the Pi does not leave again.
3. **Start the Pi** with the button on the PiSugar and log in.
4. **Check the two PiSugar programs:**

   ```bash
   systemctl is-enabled pisugar-server pisugar-poweroff
   systemctl status pisugar-server
   ```

   Both must be `enabled`. Without `pisugar-poweroff` the PiSugar never cuts the power, and then its alarm cannot
   start the Pi. Running the [installer](install.md#3-run-the-installer) with `--pisugar` puts both back.
5. **Ask the PiSugar** for the charge, USB power, its clock and the next alarm:

   ```bash
   bash -c 'exec 3<>/dev/tcp/127.0.0.1/8423; printf "get %s\n" battery battery_power_plugged rtc_time rtc_alarm_time auto_power_on >&3; timeout 2 cat <&3'
   ```

   `rtc_time` should be the right time, and `rtc_alarm_time` the time of your next update; the alarm repeats every day,
   so its date does not matter. `auto_power_on` must be `false`: with this option of the PiSugar, `pisugar-server`
   refuses to set an alarm.
6. **Look for `setting wake-up alarm failed`** in the log. Then the Pi stayed on, to be safe, until the battery was
   empty.
7. **Check the model** if you have a PiSugar 2: [install.md](install.md#options) says how to change it.

If the Pi does not even start with the button, it is not the alarm. Look at the SD card in a computer. If you did the
boot tuning, read [how to undo it](../deploy/tuning/README.md#if-the-pi-does-not-come-back).

## The Pi switches off before I can log in

That is battery mode doing its job. During the redraw Wi-Fi is already off, so there are only a few seconds.
[Keep the Pi on](battery.md#keep-the-pi-on) with USB power or, without logging in, with a file on the SD card.

## Useful commands

**The log** of the program since the Pi was started; with `-f` it goes on as things happen:

```bash
journalctl -u inkycal-go -b
```

An update that worked ends with `cycle done`. `refreshed=true` means that the panel was redrawn.

<details>
<summary>The log of earlier updates on a battery frame</summary>

The current Raspberry Pi OS keeps logs only in memory, so they are gone when the Pi switches off. To keep them on the SD card
while you are looking for a problem:

```bash
sudo mkdir -p /etc/systemd/journald.conf.d
printf '[Journal]\nStorage=persistent\n' | sudo tee /etc/systemd/journald.conf.d/90-keep.conf
sudo systemctl restart systemd-journald
```

Afterwards `journalctl -u inkycal-go -b -1` shows the update before this one, `-b -2` the one before that. Delete the
file `90-keep.conf` when you are done; writing the log takes time and wears the card.

Without this you can still see when the frame was awake: every update leaves a line in
[`timings.csv`](battery.md#measure-your-own-frame).

</details>

**Draw the page without the panel.** This works next to the running service and on a Pi without a panel:

```bash
sudo inkycal --mode dry-run --out /tmp/preview.png
```

Then fetch the picture, on your computer:

```bash
scp pi@inkycal.local:/tmp/preview.png .
```

It lies on its side. Problems with tiles are printed in the terminal.

**Update the panel once, now.** The service has to be stopped first, because only one program can use the panel:

```bash
sudo systemctl stop inkycal-go
sudo inkycal --mode once
sudo systemctl start inkycal-go
```

**Clean the panel.** This runs one calibration, which takes minutes on a large colour panel and leaves it white.
Starting the service draws the page again:

```bash
sudo systemctl stop inkycal-go
sudo inkycal --mode clear
sudo systemctl start inkycal-go
```

**All options** of the program:

```bash
inkycal --help
```

## Asking for help

There is no support for this project and no list of issues, see [Status](../README.md#status). Please do not ask the
authors of the original Inkycal about it either: they did not write this program.

If you ask somebody else for help, or a coding agent, have this ready:

- the Raspberry Pi, the panel with its `model`, and the PiSugar if you have one
- the system: `grep PRETTY_NAME /etc/os-release` and `dpkg --print-architecture`
- which build you have. The program does not show a version, but this number identifies it:

  ```bash
  sha256sum /usr/local/bin/inkycal
  ```

- the log of one update:

  ```bash
  journalctl -u inkycal-go -b --no-pager > inkycal-log.txt
  ```

- what you expected and what you see, with a photo of the panel

> [!WARNING]
> Read everything before you pass it on. The log hides keys and secret addresses, but it still names servers, files and
> places. Photos and previews show your appointments.

Never post these. They hold keys, tokens or private data:

| Where | What is in it |
|---|---|
| `settings.json`, and its copies `settings.json.bak`, `settings.json.before-inkycal-go` and `settings.json.orig` | API keys, tokens and secret calendar addresses |
| `/var/lib/inkycal/http` | Everything the tiles have downloaded, for example your appointments and tasks |
| The folder `inkycal-builder` in `~/.cache` or `/root/.cache`, and the address the builder prints | The builder's token, and more downloaded data |
| `network-config` and the file ending in `-zugang.txt` of the [ready-made image](install.md#the-ready-made-image) | The Wi-Fi password and the password of the Pi |

If your settings matter for the problem, copy the file and replace every key, token and address in the copy by hand.
