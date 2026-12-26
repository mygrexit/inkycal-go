package pisugar

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeServer answers like pisugar-server; it records received commands.
type fakeServer struct {
	ln      net.Listener
	replies map[string]string // command prefix → reply lines
	mu      sync.Mutex
	got     []string
}

// listen opens a port that the test's end closes.
func listen(t *testing.T) net.Listener {
	t.Helper()
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() }) // a test may have closed it
	return ln
}

func startFake(t *testing.T, replies map[string]string) *fakeServer {
	ln := listen(t)
	s := &fakeServer{ln: ln, replies: replies}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer func() { _ = conn.Close() }() // the client may be gone
				line, _ := bufio.NewReader(conn).ReadString('\n')
				line = strings.TrimSpace(line)
				s.mu.Lock()
				s.got = append(s.got, line)
				s.mu.Unlock()
				best := ""
				for prefix := range s.replies { // longest matching prefix wins
					if strings.HasPrefix(line, prefix) && len(prefix) > len(best) {
						best = prefix
					}
				}
				if _, err := io.WriteString(conn, s.replies[best]); err != nil {
					t.Error(err)
				}
			}(conn)
		}
	}()
	return s
}

func client(s *fakeServer) *Client {
	c := New(s.ln.Addr().String())
	c.Timeout = time.Second
	return c
}

func TestBatteryAndPlugged(t *testing.T) {
	s := startFake(t, map[string]string{
		"get battery_power_plugged": "battery_power_plugged: true\n",
		"get battery":               "single\nbattery: 87.5\n", // unrelated event line first
	})
	c := client(s)
	if v, err := c.Battery(t.Context()); err != nil || v != 87.5 {
		t.Fatalf("battery %v %v", v, err)
	}
	if v, err := c.PowerPlugged(t.Context()); err != nil || !v {
		t.Fatalf("plugged %v %v", v, err)
	}
}

func TestSetAlarmFormat(t *testing.T) {
	s := startFake(t, map[string]string{"rtc_alarm_set": "rtc_alarm_set: done\n"})
	loc := time.FixedZone("CEST", 2*3600)
	if err := client(s).SetAlarm(t.Context(), time.Date(2026, 10, 10, 14, 30, 0, 123, loc), 127); err != nil {
		t.Fatal(err)
	}
	if s.got[0] != "rtc_alarm_set 2026-10-10T14:30:00+02:00 127" {
		t.Errorf("sent %q", s.got[0])
	}
}

func TestActionFailure(t *testing.T) {
	s := startFake(t, map[string]string{"rtc_pi2rtc": "rtc_pi2rtc: failed\n"})
	if err := client(s).PiToRTC(t.Context()); err == nil {
		t.Fatal("expected error")
	}
}

// Neither a server that does not come up nor one that never answers holds up a stop of the
// service, and both end after the client's timeout.
func TestGivesUp(t *testing.T) {
	ln := listen(t) // accepts, says nothing
	for name, addr := range map[string]string{"silent server": ln.Addr().String(), "no server": "127.0.0.1:1"} {
		c := &Client{Addr: addr, Timeout: 50 * time.Millisecond}
		if _, err := c.Battery(t.Context()); err == nil {
			t.Errorf("%s: no error", name)
		}
		c.Timeout = time.Hour
		ctx, cancel := context.WithCancel(t.Context())
		time.AfterFunc(20*time.Millisecond, cancel)
		if _, err := c.Battery(ctx); !errors.Is(err, context.Canceled) {
			t.Errorf("%s: stopped with %v", name, err)
		}
	}
}

func TestServerDown(t *testing.T) {
	ln := listen(t)
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	c := New(ln.Addr().String())
	c.Timeout = 300 * time.Millisecond
	if _, err := c.Battery(t.Context()); err == nil {
		t.Fatal("expected error")
	}
}

// The clock commands of pisugar-server: at boot, before any network, the system clock
// comes from the RTC; after an NTP sync it goes back. A wrong word means a wrong clock
// and a wrong wake-up.
func TestClockSyncCommands(t *testing.T) {
	s := startFake(t, map[string]string{"rtc_rtc2pi": "rtc_rtc2pi: done\n", "rtc_pi2rtc": "rtc_pi2rtc: done\n"})
	c := client(s)
	if err := c.RTCToPi(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := c.PiToRTC(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(s.got) != 2 || s.got[0] != "rtc_rtc2pi" || s.got[1] != "rtc_pi2rtc" {
		t.Errorf("sent %q", s.got)
	}
}
