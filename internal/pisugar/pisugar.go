// Package pisugar talks to pisugar-server's TCP interface (default 127.0.0.1:8423).
package pisugar

import (
	"bufio"
	"cmp"
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

type Client struct {
	Addr    string
	Timeout time.Duration // per command, including waiting for the server to come up after boot
}

func New(addr string) *Client { return &Client{Addr: addr, Timeout: 5 * time.Second} }

// exec sends one command and returns the value of the "<key>: <value>" reply line.
func (c *Client) exec(ctx context.Context, cmd string) (string, error) {
	fields := strings.Fields(cmd)
	key := fields[0]
	if key == "get" && len(fields) > 1 {
		key = fields[1]
	}
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	conn, err := c.dial(ctx)
	if err != nil {
		return "", fmt.Errorf("pisugar: %w", err)
	}
	hangUp := func() { _ = conn.Close() } // the reply is all that counts
	defer hangUp()
	defer context.AfterFunc(ctx, hangUp)() // ends a read that waits for a reply
	if _, err := conn.Write([]byte(cmd + "\n")); err != nil {
		return "", fmt.Errorf("pisugar %q: %w", cmd, cmp.Or(ctx.Err(), err))
	}
	sc := bufio.NewScanner(conn)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if v, ok := strings.CutPrefix(line, key+":"); ok {
			return strings.TrimSpace(v), nil
		}
	}
	if err := cmp.Or(ctx.Err(), sc.Err()); err != nil {
		return "", fmt.Errorf("pisugar %q: %w", cmd, err)
	}
	return "", fmt.Errorf("pisugar %q: no reply", cmd)
}

// dial connects to the server, which may still be starting after a boot.
func (c *Client) dial(ctx context.Context) (net.Conn, error) {
	d := net.Dialer{Timeout: time.Second}
	for {
		conn, err := d.DialContext(ctx, "tcp", c.Addr)
		if err == nil {
			return conn, nil
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("%w (%w)", err, ctx.Err())
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func (c *Client) action(ctx context.Context, cmd string) error {
	v, err := c.exec(ctx, cmd)
	if err != nil {
		return err
	}
	if v != "done" {
		return fmt.Errorf("pisugar %q: %s", cmd, v)
	}
	return nil
}

// Battery returns the charge level in percent.
func (c *Client) Battery(ctx context.Context) (float64, error) {
	v, err := c.exec(ctx, "get battery")
	if err != nil {
		return 0, err
	}
	return strconv.ParseFloat(v, 64)
}

// PowerPlugged reports whether USB power is connected (PiSugar 3).
func (c *Client) PowerPlugged(ctx context.Context) (bool, error) {
	v, err := c.exec(ctx, "get battery_power_plugged")
	if err != nil {
		return false, err
	}
	return strconv.ParseBool(v)
}

// RTCToPi sets the system clock from the PiSugar RTC.
func (c *Client) RTCToPi(ctx context.Context) error { return c.action(ctx, "rtc_rtc2pi") }

// PiToRTC writes the (NTP-synchronised) system clock into the RTC.
func (c *Client) PiToRTC(ctx context.Context) error { return c.action(ctx, "rtc_pi2rtc") }

// SetAlarm programs the wake-up; repeat is a weekday bitmask (127 = every day).
func (c *Client) SetAlarm(ctx context.Context, t time.Time, repeat int) error {
	return c.action(ctx, fmt.Sprintf("rtc_alarm_set %s %d", t.Truncate(time.Second).Format(time.RFC3339), repeat))
}
