package deploy

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"inkycal/internal/testkit"
)

// Stage 3 takes the Wi-Fi password from NetworkManager, which has it as it was typed or
// already as a 64-digit key. wpa_passphrase must not turn that key into another one: the Pi
// would be unreachable after the restart.
func TestStage3KeepsTheWiFiKey(t *testing.T) {
	key := strings.Repeat("0123456789abcdef", 4)
	typed := strings.Repeat("fedcba9876543210", 4) // what the stub makes of a password
	for _, tc := range []struct{ name, psk, want string }{
		{"password", "my password", typed},
		{"64-digit key", key, key},
		{"64-digit key in capitals", strings.ToUpper(key), strings.ToUpper(key)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conf := stage3(t, "[connection]\ntype=wifi\n[wifi]\nssid=My Wi-Fi\n[wifi-security]\npsk="+tc.psk+"\n", typed)
			for _, want := range []string{`ssid="My Wi-Fi"`, "psk=" + tc.want + "\n", "country=DE"} {
				if !strings.Contains(conf, want) {
					t.Errorf("wpa_supplicant-wlan0.conf lacks %q:\n%s", want, conf)
				}
			}
			if strings.Contains(conf, "my password") {
				t.Errorf("the password stays readable:\n%s", conf)
			}
		})
	}
}

// stage3 runs stage3-apply.sh below a temporary root with a NetworkManager profile and
// returns the wpa_supplicant config it writes. Commands that would touch the system are stubs.
func stage3(t *testing.T, profile, typedKey string) string {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{"etc/NetworkManager/system-connections", "etc/wpa_supplicant", "stubs"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	testkit.WriteFile(t, filepath.Join(root, "etc/NetworkManager/system-connections/home.nmconnection"), profile)
	testkit.WriteFile(t, filepath.Join(root, "etc/hosts"), "127.0.0.1\tlocalhost\n")
	for name, code := range map[string]string{
		"wpa_passphrase": `read -r pass; printf 'network={\n\tssid="%s"\n\t#psk="%s"\n\tpsk=` + typedKey + `\n}\n' "$1" "$pass"`,
		"ip":             "echo default via 192.168.0.1 dev wlan0",
		"hostname":       "echo inkycal",
		"systemctl":      "",
	} {
		if err := os.WriteFile(filepath.Join(root, "stubs", name), []byte("#!/bin/sh\n"+code+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	script, err := os.ReadFile("tuning/stage3-apply.sh")
	if err != nil {
		t.Fatal(err)
	}
	moved := strings.NewReplacer("/etc/", root+"/etc/", "/run/NetworkManager/", root+"/run/NetworkManager/", "/var/lib/", root+"/var/lib/").Replace(string(script))
	cmd := exec.CommandContext(t.Context(), "sh", "-s")
	cmd.Stdin = strings.NewReader(moved)
	cmd.Env = append(os.Environ(), "PATH="+filepath.Join(root, "stubs")+":"+os.Getenv("PATH"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("stage3-apply.sh: %v\n%s", err, out)
	}
	conf, err := os.ReadFile(filepath.Join(root, "etc/wpa_supplicant/wpa_supplicant-wlan0.conf"))
	if err != nil {
		t.Fatal(err)
	}
	return string(conf)
}
