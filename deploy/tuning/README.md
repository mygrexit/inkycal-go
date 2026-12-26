# Boot tuning for battery frames

Scripts that shorten the start of Raspberry Pi OS, so that a battery frame is awake for a shorter time.

> [!WARNING]
> These scripts change how the Pi starts and connects to Wi-Fi. If something goes wrong, the Pi can become unreachable
> and you need its SD card, a computer and some patience. **After several good restarts with stages 2 to 4, one ordinary
> restart did not come back** (13 October 2026): the Pi was not on the network, and the cause is still unknown, because
> the log was not kept on the card. Make a copy of the SD card first.

They were written for one device, a Raspberry Pi Zero 2 W with Raspberry Pi OS Trixie (64-bit), and have run only there.
The [installer](../../docs/install.md) and the [ready-made image](../../docs/install.md#the-ready-made-image) do not use
them, and they should not until the open question above is answered.

## The stages

| Stage | What it changes |
|---|---|
| 2 | No Bluetooth, no graphics driver, no splash screen, fewer kernel messages, swap in memory only. Five services and five maintenance timers are switched off, among them the daily look for package updates |
| 3 | Wi-Fi through `wpa_supplicant` and `systemd-networkd` instead of NetworkManager. IPv4 only, with the router and 1.1.1.1 as name servers. The system waits 20 seconds at most for the network |
| 4 | No swap generator, and a start without the initramfs. The start is tried once before it becomes permanent |

There is no stage 1. Go through them in order: stage 4 builds on the swap setting of stage 2. Each stage has a script to
apply it and one to undo it. What each of them saved is in [the measurements](../../docs/battery.md#what-boot-tuning-brought);
together it was about 20 seconds.

### Before stage 3

- It needs a Wi-Fi with a password that NetworkManager already knows, on `wlan0`. If there are several, it takes the first.
- The Wi-Fi country is set to `DE`. Change `country=DE` in `stage3-apply.sh` if you live elsewhere.

## The safety net: netguard

`netguard` undoes a stage by itself if you cannot reach the Pi any more. You arm it with the script that undoes the
stage. After the next start it waits five minutes. If you have not logged in and confirmed by then, it runs that script
and restarts the Pi.

While it is armed it also keeps the [maintenance file](../../docs/battery.md#keep-the-pi-on) in place, because a frame in
battery mode would switch itself off before the five minutes are over. It removes the file again when you confirm or when
it has undone the stage, but only if it created the file itself.

It cannot help if the Pi does not start at all.

## How to do it

Copy the scripts from your computer to the Pi, and log in:

```bash
scp -r deploy/tuning pi@inkycal.local:
ssh pi@inkycal.local
```

Install netguard once:

```bash
cd tuning
sudo install -m0755 netguard /usr/local/sbin/
sudo install -m0644 netguard.service /etc/systemd/system/
sudo systemctl enable netguard
sudo mkdir -p /var/lib/netguard/scripts
sudo install -m0600 stage*.sh /var/lib/netguard/scripts/
```

Then one stage at a time. This is stage 2; stage 3 works the same way with its own two scripts:

```bash
sudo netguard arm /var/lib/netguard/scripts/stage2-revert.sh 300
sudo sh /var/lib/netguard/scripts/stage2-apply.sh
sudo systemctl reboot
```

Log in again within five minutes, check that everything works, and confirm:

```bash
sudo netguard ok
```

If you do nothing, the Pi restarts by itself and is as it was before.

> [!NOTE]
> In battery mode the Pi switches itself off soon after `netguard ok`, because the maintenance file is gone then. Create
> the file yourself before you begin if you want to go on.

### Stage 4

The first script only prepares a trial start:

```bash
sudo netguard arm /var/lib/netguard/scripts/stage4-revert.sh 300
sudo sh /var/lib/netguard/scripts/stage4-apply.sh
sudo systemctl reboot --reboot-argument="0 tryboot"
```

The trial counts for one start only. If the kernel does not get going, it restarts after 10 seconds and the Pi uses the
normal `config.txt` again. If the trial worked, confirm it and make it permanent:

```bash
sudo netguard ok
sudo sh /var/lib/netguard/scripts/stage4-commit.sh
sudo systemctl reboot
```

## Undoing it

Undo the stages in reverse order, then restart. For all three:

```bash
cd /var/lib/netguard/scripts
sudo sh stage4-revert.sh
sudo sh stage3-revert.sh
sudo sh stage2-revert.sh
sudo systemctl reboot
```

`stage2-revert.sh` puts back `config.txt` as it was before stage 2. If you have run the installer since then, run it
again.

## If the Pi does not come back

Wait at least ten minutes first: netguard may still be at work. Then switch the Pi off, put its SD card into a computer
and open the drive called `bootfs`.

- After stage 4: in `config.txt`, change `auto_initramfs=0` back to `auto_initramfs=1`.
- After stage 2: in `config.txt`, remove the `#` before `dtoverlay=vc4-kms-v3d`, and remove the lines
  `dtoverlay=disable-bt` and `disable_splash=1`.
- After stage 3, Wi-Fi is the most likely problem. Its settings are on the other partition, which Windows and macOS do not
  show. Undo stage 2 as above, so that a screen works, connect one and a keyboard, log in and run `stage3-revert.sh`. Or
  go back to your copy of the card.

If you find out what happened, that is the open question of this page.
