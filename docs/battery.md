# Battery mode

How a frame with a PiSugar sleeps, wakes and draws, how to keep it on while you work on it, and how long each step
takes.

The Raspberry Pi is off almost all the time. A picture on e-paper stays without power, so the Pi only has to wake
when it is time for a new one. **Every second it is awake costs battery**, and most of this page is about those
seconds.

## What happens when it wakes

```mermaid
flowchart LR
    A["The PiSugar's<br/>alarm switches<br/>the Pi on"] --> B["Wi-Fi connects,<br/>all tiles load<br/>at once"]
    B --> C["The next alarm<br/>is set"]
    C --> D["The panel redraws<br/>if the page<br/>is new"]
    D --> E{"Kept on?"}
    E -- no --> F["The Pi shuts down,<br/>the PiSugar cuts<br/>the power"]
    E -- yes --> G["The Pi waits for<br/>the next update"]
    F -.-> A
    G -.-> B
```

- **The panel** needs a moment to get ready. It does so while Wi-Fi connects.
- **The clock.** A Pi Zero has no clock that runs while it is off. The program takes the time from the PiSugar, and
  sets the PiSugar's clock right when the Pi has got the time from the internet.
- **Slow services.** Loading data takes one minute at most for all tiles together. A tile that is not ready by then
  shows its last data or a [hint](troubleshooting.md#a-tile-shows-a-short-text-instead-of-its-content).
- **The same page.** If the new page looks exactly like the one on the panel, the panel is not redrawn. That saves
  most of the wake time. It needs `image_hash`; the installer adds it if your
  settings do not have it.
- **Wi-Fi** goes off while the panel redraws, if the Pi switches off afterwards.

## What you need

| Part | Why |
|---|---|
| A PiSugar | It is the battery and the alarm clock. Used so far: the PiSugar 3. The PiSugar 2 is untested |
| `pisugar-server` | The PiSugar's own program. inkycal-go asks it for the time, the charge and USB power, and sets the alarm through it |
| `pisugar-poweroff` | Tells the PiSugar to cut the power 3 seconds after a shutdown |

`pisugar-poweroff` looks optional, but battery mode does not work without it. A Raspberry Pi that has shut down still draws
power. Only when the PiSugar really cuts the power can its alarm switch the Pi on again.

The [installer](install.md#3-run-the-installer) sets up all of this with `--pisugar`.

## The settings

These keys of `settings.json` decide how long the battery lasts:

```json
"use_pi_sugar": true,
"shutdown_after_run": true,
"update_times": ["06:00", "12:00"],
"image_hash": true,
"calibration_hours": []
```

The first two together are battery mode; the installer sets them with `--pisugar`. The other three say when to wake,
not to draw the same page twice, and not to [calibrate](#calibration). [settings.md](settings.md#updates) describes
them all.

You can choose the times in the [builder](builder.md#when-it-updates), which also shows roughly how long your battery
lasts. That is calculated; battery life has not been measured.

## Keep the Pi on

A battery frame is awake for about a minute, too short to work on it. Two things keep it on:

- **USB power.** Plug a cable into the PiSugar. The cable does not start the Pi; it stays on from its next update.
  To start it right away, use the button on the PiSugar.
- **The maintenance file.** Create an empty file named `inkycal-maintenance` on the boot partition. If the Pi is off,
  put the SD card in any computer and create the file on the drive called `bootfs`. `inkycal-maintenance.txt` works
  too. If you are logged in:

  ```bash
  sudo touch /boot/firmware/inkycal-maintenance
  ```

While the Pi is kept on, it goes on updating the panel at the same times, Wi-Fi stays on, and you can log in or run
the builder. It looks once a minute whether it is still kept on:

- Delete the maintenance file (`sudo rm /boot/firmware/inkycal-maintenance`) or unplug USB power, and the Pi sets its
  alarm and **switches off within about a minute**. If the next update is less than 90 seconds away, it does that one
  first.
- If you plug in USB power while the panel is redrawing, the Pi notices that at the end and stays on. During the
  redraw Wi-Fi is off, so you cannot log in at that moment.

The Pi also stays on when the alarm could not be set, because it would never wake up again, and when you stop the
service (`sudo systemctl stop inkycal-go`).

> [!NOTE]
> A PiSugar 2 cannot always tell whether USB power is connected. Use the maintenance file with it.

## Without Wi-Fi

The program waits 30 seconds at most for the network. Then every tile shows the last data it has loaded, up to
14 days old. The next update tries again. If the [info line](settings.md) is on, `im 2: cache` there means that the
second tile shows older data.

## Calibration

Calibration cleans the panel before an update: it turns black, then its colour, then white, several times. This
removes traces of old pictures. Settings from the web generator ask for it in the hours of 0, 12 and 18 o'clock.

It is expensive. On the 12.48″ colour panel of this project three rounds take 7 to 8 minutes, and a normal update
about one. This program always redraws the whole panel, which leaves few traces, and the device it was made for runs
without calibration (`"calibration_hours": []`). If you do see traces, clean the panel once
[by hand](troubleshooting.md#useful-commands).

## Make the battery last longer

1. **Update less often.** This counts more than anything else.
2. **Switch calibration off** (see above).
3. **Leave `image_hash` on.** With several updates a day, some of them find nothing new.
4. **Remove tiles that never load.** A service that does not answer can keep the Pi awake for a full minute, every
   time.
5. **Give the frame good Wi-Fi.** A slow connection is waiting time.
6. **Shorten the system start.** A standard Raspberry Pi OS starts many things that a picture frame does not need.
   [Boot tuning](../deploy/tuning/README.md) saved about 20 seconds per wake, but read its warnings first.

---

## Measurements

Everything here was measured in October 2026 on one device: a Raspberry Pi Zero 2 W with a PiSugar 3 and a Waveshare
12.48″ black/white/red V2 panel on Wi-Fi. The Go values are from 13 October 2026, on Raspberry Pi OS Trixie (64-bit).

> [!NOTE]
> The program was changed after these measurements: the panel now gets ready while Wi-Fi connects, and Wi-Fi is
> switched off while the panel redraws. How much that saves has not been measured on the device.

### One wake

With [boot tuning](../deploy/tuning/README.md), in daily use:

| Step | Time |
|---|---|
| Program started | 10.3 s |
| System completely started | 10.6 s |
| Update finished, page unchanged, no redraw | 12.9 s after switching on |
| Update finished, page redrawn | ≈ 13 s + 51 s for the panel |
| Shutdown until the power is cut | ≈ 5 s |
| **Awake per update** | **≈ 18 s without, ≈ 70 s with a redraw** |

Most of what is left is the panel itself. Software cannot make it redraw faster.

### Compared with the Python setup before it

The owner of the device used the original [Inkycal](https://github.com/aceinnolab/Inkycal) before. These values come
from the logs of its old SD card, from the update on 12 October 2026 at 12:00.

| Step | Python, before | Go, after |
|---|---|---|
| System start | 11.4 s (Wi-Fi after 18.6 s) | 10.6 s |
| `sleep 60` in the cron line | 60 s | – |
| Python start and imports | ≈ 14 s | – |
| Loading data (weather, two calendars, Todoist) | 21 s | 1.7 s |
| Panel redraw | 61 s | 51 s |
| Shutdown, with its waiting times | ≈ 20 s | ≈ 5 s |
| **Awake per update** | **≈ 178 s** | **≈ 70 s** |

Read this comparison with care:

- 60 seconds of the old time were a `sleep 60` in the owner's own cron line, not Inkycal. Without it the old setup
  would have needed about 118 seconds.
- It was a customised setup, some months old, on another system (Raspberry Pi OS Bullseye, 32-bit). Newer versions of
  Inkycal may be faster and have not been measured.
- The Go side includes boot tuning that has nothing to do with the program.
- The steps come from different logs and do not add up exactly to the totals.

### What boot tuning brought

Seconds after switching on until the system was ready and until Wi-Fi had an address:

| State | System ready | Wi-Fi connected |
|---|---|---|
| Standard system | 29.4 s | 30.8 s |
| Stage 2: fewer services, no Bluetooth, no graphics | 23.7 s | 24.8 s |
| Stage 3: `systemd-networkd` and `wpa_supplicant` instead of NetworkManager | 12.6 s | 13.4 s |
| Stage 4: no initramfs, no swap generator | 9.5 s | 10.3 s (once 14.8 s, when the address had to be asked for twice) |

<details>
<summary>More measurements: the first version, and one full cycle from off to on</summary>

**First version of the Go program, standard system**

| Step | Time |
|---|---|
| Kernel | 4.96 s |
| Services, until the system was ready | 24.8 s |
| Wi-Fi connected | 30.8 s after switching on |
| … of which NetworkManager waited for netplan, which reloaded systemd three times | 13.6 s |
| Tiles | 1.7 s |
| Drawing the page | 0.26 s |
| Panel redraw | 51 s |
| **Switched on until the picture is ready** | **≈ 85 s**, plus shutdown |

**Off, alarm, on again (07:07)**

| Step | Time |
|---|---|
| Shutdown until the file systems are closed | 1.3 s |
| `pisugar-poweroff` (countdown 3 s) until the power is off | ≈ 3 s + 1.8 s |
| Alarm at 07:11:21 until SSH answers | 17 s (firmware, then 9.7 s of system start) |
| Wi-Fi and address, counted from the kernel start | 10.6 s |

</details>

### Measure your own frame

Every update adds a line to `/var/lib/inkycal/timings.csv`:

```bash
tail /var/lib/inkycal/timings.csv
```

The file has no header. All times are in seconds:

| Column | Meaning |
|---|---|
| 1 | Date and time of the update |
| 2 | How long the Pi had been on when the update began. After a wake this is the system start |
| 3 | Waiting for Wi-Fi, loading data and drawing the tiles |
| 4 | Turning the page into the panel's black and colour dots |
| 5 | The panel, including setting the next alarm |
| 6 | The whole update, without the system start |
| 7 | `true` if the panel was redrawn, `false` if the page was the same |
