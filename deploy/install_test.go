package deploy

import (
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"inkycal/internal/testkit"
)

// install.sh embeds the systemd unit (it runs from a pipe and has no checkout);
// it must stay identical to deploy/inkycal-go.service.
func TestInstallerUnitMatchesServiceFile(t *testing.T) {
	script, err := os.ReadFile("install.sh")
	if err != nil {
		t.Fatal(err)
	}
	unit, err := os.ReadFile("inkycal-go.service")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, begins := strings.Cut(string(script), "cat > /etc/systemd/system/inkycal-go.service <<'EOF'\n")
	embedded, _, ends := strings.Cut(rest, "EOF\n")
	if !begins || !ends {
		t.Fatal("unit heredoc not found in install.sh")
	}
	if embedded != string(unit) {
		t.Errorf("install.sh unit differs from inkycal-go.service:\n%s\n---\n%s", embedded, unit)
	}
}

// --dev installs the rolling "dev-build" pre-release (tag dev-build, not dev: a tag named
// like the dev branch makes "git push origin dev" ambiguous); without it the latest stable release.
// GitHub never treats a pre-release as "latest", so stable users never get dev builds.
func TestInstallerChannels(t *testing.T) {
	script, err := os.ReadFile("install.sh")
	if err != nil {
		t.Fatal(err)
	}
	s := string(script)
	for _, want := range []string{
		"--dev) channel=dev ;;",
		`base="https://github.com/$REPO/releases/download/dev-build"`,
		`base="https://github.com/$REPO/releases/latest/download"`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("install.sh lacks %s", want)
		}
	}
	if out, err := exec.CommandContext(t.Context(), "sh", "-n", "install.sh").CombinedOutput(); err != nil {
		t.Errorf("syntax: %v %s", err, out)
	}
}

// install runs install.sh with a local binary; it returns the boot partition and what the
// script printed.
func install(t *testing.T, settings, configTxt string, stubs map[string]string, args ...string) (boot, out string) {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "inkycal")
	testkit.WriteFile(t, binary, "#!/bin/sh\n")
	boot, out, err := runInstaller(t, settings, configTxt, stubs, append([]string{"--binary", binary}, args...)...)
	if err != nil {
		t.Fatalf("install.sh: %v\n%s", err, out)
	}
	return boot, out
}

// runInstaller runs install.sh on a fake Pi with a PiSugar: the script's paths are moved below
// a temporary root and every command that would touch the system is a stub (name → shell
// code). It returns the boot partition, what the script printed and how it ended.
func runInstaller(t *testing.T, settings, configTxt string, stubs map[string]string, args ...string) (boot, out string, err error) {
	t.Helper()
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("install.sh needs python3")
	}
	root := t.TempDir()
	boot = filepath.Join(root, "boot/firmware")
	stubDir := filepath.Join(root, "stubs")
	for _, dir := range []string{boot, stubDir, filepath.Join(root, "etc/systemd/system"), filepath.Join(root, "usr/local/bin")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	testkit.WriteFile(t, filepath.Join(boot, "settings.json"), settings)
	testkit.WriteFile(t, filepath.Join(boot, "config.txt"), configTxt)

	all := map[string]string{
		"id":        "echo 0",
		"dpkg":      `[ "$1" != --print-architecture ] || echo arm64`,
		"i2cdetect": `echo "50: -- -- -- -- -- -- -- 57 -- -- -- -- -- -- -- --"`,
		"curl":      `while [ $# -gt 0 ]; do [ "$1" != -o ] || : > "$2"; shift; done`,
		"crontab":   "exit 1",
		"systemctl": "", "modprobe": "", "debconf-set-selections": "cat > /dev/null", "sha256sum": "", "sleep": "",
	}
	maps.Copy(all, stubs)
	for name, code := range all {
		if err := os.WriteFile(filepath.Join(stubDir, name), []byte("#!/bin/sh\n"+code+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	script, err := os.ReadFile("install.sh")
	if err != nil {
		t.Fatal(err)
	}
	moved := strings.NewReplacer("BOOT=/boot", "BOOT="+root+"/boot", " /boot/", " "+root+"/boot/",
		"/etc/systemd", root+"/etc/systemd", "/usr/local/bin", root+"/usr/local/bin", "/tmp/", root+"/").Replace(string(script))
	cmd := exec.CommandContext(t.Context(), "sh", append([]string{"-s", "--"}, args...)...)
	cmd.Stdin = strings.NewReader(moved)
	cmd.Env = append(os.Environ(), "PATH="+stubDir+":"+os.Getenv("PATH"))
	b, err := cmd.CombinedOutput()
	return boot, string(b), err
}

// Without a stable release GitHub answers 404 for its files. curl says no more than that, so
// the installer names the way out; any other failed download is not blamed on it. Either way
// it ends before it changes anything.
func TestInstallerSaysThatThereIsNoStableRelease(t *testing.T) {
	const settings = `{"model":"epd_7_in_5_v2_colour","modules":[]}`
	const missing = `printf 404; echo "curl: (22) The requested URL returned error: 404" >&2; exit 22`
	const offline = `printf 000; echo "curl: (6) Could not resolve host: github.com" >&2; exit 6`
	const hint = "ERROR: there is no stable release to download"
	for _, tc := range []struct {
		name, curl string
		args       []string
		want       bool
	}{
		{"no stable release", missing, nil, true},
		{"offline", offline, nil, false},
		{"no development build", missing, []string{"--dev"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			boot, out, err := runInstaller(t, settings, "", map[string]string{"curl": tc.curl}, tc.args...)
			if err == nil {
				t.Errorf("went on without a binary:\n%s", out)
			}
			line := ""
			for l := range strings.Lines(out) {
				if strings.HasPrefix(l, hint) {
					line = l
				}
			}
			if got := strings.Contains(line, "--dev"); got != tc.want {
				t.Errorf("says that --dev is the way out: %v, want %v\n%s", got, tc.want, out)
			}
			for name, want := range map[string]string{"settings.json": settings, "config.txt": ""} {
				if got, err := os.ReadFile(filepath.Join(boot, name)); err != nil || string(got) != want {
					t.Errorf("%s became %q (%v)", name, got, err)
				}
			}
		})
	}
}

// Battery mode is the owner's choice: the installer, also run for an update, sets it only
// when settings.json says nothing or an option asks for it.
func TestInstallerKeepsBatteryMode(t *testing.T) {
	broken := map[string]string{"dpkg": `[ "$1" = --print-architecture ] && echo arm64 || exit 2`}
	const (
		unset = `{"model":"epd_7_in_5_v2_colour","modules":[]}`
		on    = `{"model":"epd_7_in_5_v2_colour","use_pi_sugar":true,"shutdown_after_run":true,"modules":[]}`
		awake = `{"model":"epd_7_in_5_v2_colour","use_pi_sugar":true,"shutdown_after_run":false,"modules":[]}`
		off   = `{"model":"epd_7_in_5_v2_colour","use_pi_sugar":false,"shutdown_after_run":false,"modules":[]}`
	)
	for _, tc := range []struct {
		name, settings    string
		stubs             map[string]string
		args              []string
		piSugar, shutdown bool
	}{
		{"new, PiSugar found", unset, nil, nil, true, true},
		{"new, no PiSugar", unset, map[string]string{"i2cdetect": ""}, nil, false, false},
		{"new, packages fail", unset, broken, nil, false, false},
		{"update", on, nil, nil, true, true},
		{"update, packages fail", on, broken, nil, true, true},
		{"update, packages fail with --pisugar", on, broken, []string{"--pisugar"}, true, true},
		{"update, PiSugar not found", on, map[string]string{"i2cdetect": ""}, nil, true, true},
		{"update, stays awake", awake, nil, nil, true, false},
		{"update, off", off, nil, nil, false, false},
		{"--pisugar", awake, nil, []string{"--pisugar"}, true, true},
		{"--no-pisugar", on, nil, []string{"--no-pisugar"}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			boot, out := install(t, tc.settings, "dtparam=spi=on\n", tc.stubs, tc.args...)
			data, err := os.ReadFile(filepath.Join(boot, "settings.json"))
			if err != nil {
				t.Fatal(err)
			}
			var got struct {
				PiSugar  *bool `json:"use_pi_sugar"`
				Shutdown *bool `json:"shutdown_after_run"`
			}
			if err := json.Unmarshal(data, &got); err != nil || got.PiSugar == nil || got.Shutdown == nil {
				t.Fatalf("%v in %s", err, data)
			}
			if *got.PiSugar != tc.piSugar || *got.Shutdown != tc.shutdown {
				t.Errorf("use_pi_sugar %v, shutdown_after_run %v, want %v and %v\n%s", *got.PiSugar, *got.Shutdown, tc.piSugar, tc.shutdown, out)
			}
			// a Pi that will power off must be held back until the owner has checked it
			_, err = os.Stat(filepath.Join(boot, "inkycal-maintenance"))
			if held := err == nil; held != tc.shutdown {
				t.Errorf("maintenance file: %v, want %v", held, tc.shutdown)
			}
		})
	}
}

// config.txt edited on a PC may end without a newline; each added line is still its own.
func TestInstallerAddsWholeConfigLines(t *testing.T) {
	const settings = `{"model":"epd_12_in_48_colour_V2","modules":[]}`
	const added = "dtparam=spi=on\ndtoverlay=spi0-0cs\ndtparam=i2c_arm=on\n"
	for before, want := range map[string]string{
		"[all]\narm_boost=1":                 "[all]\narm_boost=1\n" + added,
		"[all]\narm_boost=1\n":               "[all]\narm_boost=1\n" + added,
		"":                                   added,
		"dtparam=spi=on\ndtoverlay=spi0-0cs": "dtparam=spi=on\ndtoverlay=spi0-0cs\ndtparam=i2c_arm=on\n",
		added:                                added,
	} {
		boot, out := install(t, settings, before, nil)
		if got, err := os.ReadFile(filepath.Join(boot, "config.txt")); err != nil || string(got) != want {
			t.Errorf("config.txt %q became %q (%v), want %q\n%s", before, got, err, want, out)
		}
	}
}
