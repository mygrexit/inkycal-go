//go:build linux

package sysinfo

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// NTPSynced reports the kernel's clock-synchronised flag (what timedatectl shows as "System clock synchronized").
func NTPSynced() bool {
	var tx unix.Timex
	if _, err := unix.Adjtimex(&tx); err != nil {
		return false
	}
	return tx.Status&unix.STA_UNSYNC == 0
}

// PowerOff asks systemd to power off (the PiSugar alarm must be set before).
func PowerOff() error { return run("systemctl", "poweroff") }

// SetLink brings an interface up or down. Unlike rfkill this is not restored at
// the next boot, so a radio switched off before power-off comes back by itself.
func SetLink(name string, up bool) error {
	state := "down"
	if up {
		state = "up"
	}
	return run("ip", "link", "set", "dev", name, state)
}

// run runs a system command. It takes no context: these commands switch the device off or
// keep it reachable and have to finish even while the service is being stopped.
func run(name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", strings.Join(cmd.Args, " "), err, bytes.TrimSpace(out))
	}
	return nil
}
