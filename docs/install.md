# Install inkycal-go

From an empty SD card to a picture on your panel, and everything about updating and removing it later.

You need a Raspberry Pi with Wi-Fi, an SD card, a [supported e-paper panel](displays.md) and, if the frame
should run on battery, a PiSugar.

> [!IMPORTANT]
> This program has run on exactly one device: a Raspberry Pi Zero 2 W with a PiSugar 3 and a Waveshare
> 12.48″ black/white/red V2 panel, on Raspberry Pi OS Lite (Trixie, 64-bit). Other Pis, other panels, the
> PiSugar 2 and 32-bit systems are supported in the code, but nobody has tried them. How the other panels were
> checked is in [displays.md](displays.md).

## 1. Write the SD card

Use [Raspberry Pi Imager](https://www.raspberrypi.com/software/) and choose **Raspberry Pi OS Lite (64-bit)**.
In the Imager's customisation, set:

- a host name, for example `inkycal`
- a user name and password
- your Wi-Fi (a Pi Zero 2 W only sees 2.4 GHz networks)
- your time zone; the update times you choose later follow it
- SSH: on

## 2. Put a settings.json on the card

`settings.json` says which panel you have and what is on the page. Take the first of these that fits:

- **You have [made a page in the builder](builder.md) on your computer.** Use the `settings.json` it saved.
- **You come from [Inkycal](from-inkycal.md)** or its [web generator](https://inkycal.aceinnolab.com/ui). Use the
  file you have; it works as it is.
- **Neither.** Write a tiny file in a text editor and design the page later, on the Pi itself. Replace the model with
  yours from [displays.md](displays.md):

  ```json
  {
      "model": "epd_12_in_48_colour_V2",
      "modules": []
  }
  ```

Take the card out, put it back in, and copy the file to the drive called `bootfs`. On Windows, check that it is not
named `settings.json.txt`.

## 3. Run the installer

Put the card in the Pi, switch it on and give it a few minutes for its first start. Then log in from your
computer, with your own user and host name:

```bash
ssh pi@inkycal.local
```

**Frame on a power supply:**

```bash
curl -fsSL https://raw.githubusercontent.com/mygrexit/inkycal-go/main/deploy/install.sh | sudo sh
```

**Frame on battery, with a PiSugar:**

```bash
curl -fsSL https://raw.githubusercontent.com/mygrexit/inkycal-go/main/deploy/install.sh | sudo sh -s -- --pisugar
```

> [!NOTE]
> Does it stop with `there is no stable release to download` or with a 404 error? Then no stable version has been
> published yet (this was so in December 2026). Install the [development build](#the-development-build) instead.

The installer prints a line starting with `==` for each step. On a fresh system it ends with
`Rebooting in 5 s to enable SPI...`, and your SSH connection closes. After the restart the panel draws its first
page. A large colour panel takes [almost a minute](battery.md#measurements) for that, and it flickers while it does.

## 4. Check the picture

You should see your page. With the tiny file from step 2 the panel says `settings.json has no modules`, and that
means it works. Log in again and look at the program:

```bash
systemctl status inkycal-go
```

It should say `active (running)`. The last lines should contain `cycle done` and `sleeping until next update`. If
the panel stays empty, see [No picture at all](troubleshooting.md#no-picture-at-all).

## 5. Change the page

You can design the page on the Pi, from the browser of your computer or phone:

```bash
sudo inkycal --mode builder --listen 0.0.0.0:8080
```

Open the address it prints. [builder.md](builder.md) shows the rest. After saving, stop the builder with `Ctrl+C`
and restart the service. It reads `settings.json` only when it starts:

```bash
sudo systemctl restart inkycal-go
```

## 6. Go live on battery

Without a PiSugar you are done: the Pi stays on and updates the panel by itself.

With a PiSugar the installer has switched on battery mode, but it holds it back with a file, so that the Pi does
not switch itself off while you are still setting it up. When the page looks right, unplug USB power and delete
that file:

```bash
sudo rm /boot/firmware/inkycal-maintenance
```

Within about a minute the Pi switches itself off. From then on it wakes at your update times, draws the page and
switches off again. [battery.md](battery.md) explains what happens in between and
[how to get back in](battery.md#keep-the-pi-on).

---

## What the installer changes

It first checks `settings.json` and downloads the program. If anything is wrong up to there, it stops and your Pi
is as it was. Then it changes this:

| Where | What |
|---|---|
| `/usr/local/bin/inkycal` | The program, compared with the checksum of the release |
| `/etc/systemd/system/inkycal-go.service` | The service. It starts with the Pi, and again 30 seconds after a crash |
| `config.txt` on the boot partition | Adds `dtparam=spi=on` if it is missing. For the 12.48″ and the IT8951 panels also `dtoverlay=spi0-0cs`, with a PiSugar `dtparam=i2c_arm=on` |
| `settings.json` | Your values stay. Adds `image_hash`, `use_pi_sugar` and `shutdown_after_run` if they are missing. The file as it was before the first installation is kept as `settings.json.before-inkycal-go` |
| An old Python Inkycal | Its services (every one with "inky" in the name) are stopped and disabled, not deleted. If the crontab of the user `pi` starts Inkycal, the installer tells you to remove that line |
| `pisugar-server`, `pisugar-poweroff` | Installed only with a PiSugar, see [battery.md](battery.md#what-you-need) |
| `inkycal-maintenance` on the boot partition | Only in battery mode: keeps the Pi on until you delete it |

It also draws a test picture to `/tmp/inkycal-preview.png`. The program keeps its own data (the last page, cached
downloads, times) in `/var/lib/inkycal`.

The boot partition is `/boot/firmware`, on older systems `/boot`. If there is a `settings.json` in both, `/boot` wins,
for the installer and for [the program](settings.md#where-the-file-is).

### Options

They go after `sudo sh -s --`:

| Option | Meaning |
|---|---|
| `--pisugar` | Install the PiSugar software and switch battery mode on |
| `--no-pisugar` | Leave the PiSugar alone and switch battery mode off |
| `--dev` | Install the [development build](#the-development-build) |
| `--binary PATH` | Install a program file you built yourself instead of downloading one |

Without the first two, the installer looks for a PiSugar itself and leaves battery mode as `settings.json` has it.
On a fresh Raspberry Pi OS it cannot find one, because the connection to it (I2C) is still off. So name it the
first time.

<details>
<summary>You have a PiSugar 2</summary>

On a fresh system the installer cannot ask the PiSugar which model it is and sets it up as a PiSugar 3. Choose
your model afterwards, in both packages:

```bash
sudo dpkg-reconfigure pisugar-server
sudo dpkg-reconfigure pisugar-poweroff
sudo systemctl restart pisugar-server
```

</details>

## Updating

Keep a battery frame on first: plug USB power into the PiSugar and wait for its next update, or use the
[maintenance file](battery.md#keep-the-pi-on). Then run the installer again:

```bash
curl -fsSL https://raw.githubusercontent.com/mygrexit/inkycal-go/main/deploy/install.sh | sudo sh
```

You do not need `--pisugar` again; battery mode stays as it is. In battery mode the installer puts the
maintenance file back. Delete it as in [step 6](#6-go-live-on-battery) when you have checked the panel.

## The development build

The development build is made from the `dev` branch after every change. It has the newest features and is the
least tested:

```bash
curl -fsSL https://raw.githubusercontent.com/mygrexit/inkycal-go/dev/deploy/install.sh | sudo sh -s -- --dev
```

With a PiSugar, add `--pisugar` at the end the first time. To go back to the stable release, run the normal
command from [Updating](#updating). Your settings stay in both directions.

## Removing it

Stop the service and delete the program and its data:

```bash
sudo systemctl disable --now inkycal-go
sudo rm /etc/systemd/system/inkycal-go.service /usr/local/bin/inkycal
sudo rm -r /var/lib/inkycal
sudo systemctl daemon-reload
```

If you installed the PiSugar software only for this:

```bash
sudo dpkg --purge pisugar-server pisugar-poweroff
```

On the boot partition you can delete `inkycal-maintenance` and the lines added to `config.txt`. The picture stays
on the panel until something else draws on it.

<details>
<summary>Going back to the Python Inkycal</summary>

The installer only disabled it. Find its service, put your old settings back and start it:

```bash
systemctl list-unit-files | grep -i inky
cd /boot/firmware && sudo cp settings.json.before-inkycal-go settings.json
sudo systemctl enable --now NAME.service
```

</details>

## Installing by hand

This is for people who build the program themselves. You need [Go](https://go.dev/dl/), `make` and SSH access to
the Pi.

Find out which build your Pi needs:

```bash
dpkg --print-architecture
```

`arm64` needs `arm64`. `armhf` needs `armv7`, or `armv6` on a Pi Zero (without the 2) and a Pi 1.

The simplest way is to build the program and let the installer do the rest:

```bash
make build-arm64
scp dist/inkycal-arm64 deploy/install.sh pi@inkycal.local:/tmp/
ssh -t pi@inkycal.local sudo sh /tmp/install.sh --binary /tmp/inkycal-arm64
```

Later, `make deploy` copies a new build and the service file to the Pi. It neither starts nor restarts the
service, and it needs `sudo` without a password on the Pi:

```bash
make deploy PI=pi@inkycal.local ARCH=arm64
ssh -t pi@inkycal.local sudo systemctl restart inkycal-go
```

<details>
<summary>Without the installer</summary>

1. Stop an old Python Inkycal. Both programs would use the same pins.
2. Switch SPI on:

   ```bash
   sudo raspi-config nonint do_spi 0
   ```

3. For the 12.48″ and the IT8951 panels, add
   [one more line](displays.md#the-1248-and-the-it8951-displays-need-one-more-line) to `config.txt`.
4. Run `make deploy` as above.
5. For battery mode, install `pisugar-server` and `pisugar-poweroff` from the
   [PiSugar releases](https://github.com/PiSugar/pisugar-power-manager-rs/releases) and set the keys listed in
   [battery.md](battery.md#the-settings).
6. Create the maintenance file, so that the Pi does not switch off yet, and start:

   ```bash
   sudo touch /boot/firmware/inkycal-maintenance
   sudo systemctl enable inkycal-go
   sudo reboot
   ```

</details>

## The ready-made image

[`deploy/image/build-image.sh`](../deploy/image/build-image.sh) builds an SD card image with the program and the
PiSugar software on it. The Pi sets itself up on its first start, without a login. It is made for a 64-bit Pi with
a PiSugar and always switches battery mode on. An earlier version of the image has run on the device named at the
top of this page.

You need a Debian or Ubuntu computer with Go, `make`, `curl`, `xz`, `openssl`, `sfdisk` and `debugfs`, and an SSH
key (`~/.ssh/id_*.pub`, or a file named in `SSH_KEYS`). The image accepts logins with that key only. Root rights
are not needed.

```bash
WIFI_SSID='My Wi-Fi' WIFI_PASSWORD='my password' deploy/image/build-image.sh
```

The result is in `build/out/`: the image, its checksum and a text file ending in `-zugang.txt` with the password
of the user `pi` (for a connected keyboard; SSH does not take it).

1. Write the image to the card, for example with Raspberry Pi Imager and "Use custom".
2. Copy your `settings.json` to the `bootfs` drive **before the first start**. If you left out the Wi-Fi above,
   fill it in now in the file `network-config` on the same drive.
3. The first start recognises a PiSugar 3 and a PiSugar 2 with four LEDs. For the others, create a file
   `pisugar-model.txt` on the drive that contains `PiSugar 2 (2-LEDs)` or `PiSugar 2 Pro`.
4. Start the Pi and log in with `ssh pi@inkycal.local`. The log of the first start is
   `/var/log/inkycal-firstboot.log`.
5. The maintenance file is already on the card. Go on with [step 6](#6-go-live-on-battery).

The host name `inkycal`, the time zone Europe/Berlin and the Wi-Fi country DE are fixed in
[`user-data.tmpl`](../deploy/image/user-data.tmpl) and [`network-config`](../deploy/image/network-config) next to the
script. Change them there before you build.
