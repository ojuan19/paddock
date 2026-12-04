package commands

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ojuan19/paddock/internal/config"
	"github.com/ojuan19/paddock/internal/profile"
)

func TestDesktopPaths(t *testing.T) {
	home := "/Users/a b"
	if got, want := desktopDataDir(home, "work", "personal"), "/Users/a b/Library/Application Support/Claude-work"; got != want {
		t.Errorf("data dir %q want %q", got, want)
	}
	if got, want := desktopDataDir(home, "personal", "personal"), "/Users/a b/Library/Application Support/Claude"; got != want {
		t.Errorf("default profile data dir %q want %q", got, want)
	}
	if got, want := desktopLauncherPath(home, "work"), "/Users/a b/Applications/Claude work.app"; got != want {
		t.Errorf("launcher %q want %q", got, want)
	}
	if got := desktopMarkerPath("/x/Claude w.app"); got != filepath.Join("/x/Claude w.app", "Contents", "Resources", "paddock.json") {
		t.Errorf("marker path %q", got)
	}
}

func TestDesktopLauncherScript(t *testing.T) {
	s := desktopLauncherScript("/Users/a b/.paddock/profiles/work", `/Users/a b/Library/Application Support/Claude-work`)
	for _, want := range []string{
		"do shell script",
		"/usr/bin/open -n -a Claude --env ",
		`quoted form of "CLAUDE_CONFIG_DIR=/Users/a b/.paddock/profiles/work"`,
		`" --args "`,
		`quoted form of "--user-data-dir=/Users/a b/Library/Application Support/Claude-work"`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("script missing %q:\n%s", want, s)
		}
	}
	if strings.Index(s, "--env") > strings.Index(s, "--args") {
		t.Error("--env must come before --args")
	}
}

func TestAppleScriptStringEscapes(t *testing.T) {
	if got := appleScriptString(`a"b\c`); got != `"a\"b\\c"` {
		t.Errorf("got %s", got)
	}
}

func TestIconFileName(t *testing.T) {
	cases := map[string]string{"electron\n": "electron.icns", "app.icns": "app.icns", " ": ""}
	for in, want := range cases {
		if got := iconFileName(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}

func TestDesktopMarkerRoundTrip(t *testing.T) {
	data, err := marshalDesktopMarker("work", "/p", "/d")
	if err != nil {
		t.Fatal(err)
	}
	var m desktopMarkerData
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if m.Profile != "work" || m.ProfileDir != "/p" || m.DataDir != "/d" {
		t.Errorf("got %+v", m)
	}
}

// fakeLauncher creates a launcher bundle dir; marker may be nil for a non-paddock app.
func fakeLauncher(t *testing.T, home, name string, marker *desktopMarkerData) string {
	t.Helper()
	path := desktopLauncherPath(home, name)
	if err := os.MkdirAll(filepath.Join(path, "Contents", "Resources"), 0o755); err != nil {
		t.Fatal(err)
	}
	if marker != nil {
		data, _ := json.Marshal(marker)
		if err := os.WriteFile(desktopMarkerPath(path), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func goodMarker(t *testing.T, home, name string) *desktopMarkerData {
	t.Helper()
	dir, err := profile.Dir(name)
	if err != nil {
		t.Fatal(err)
	}
	return &desktopMarkerData{Profile: name, ProfileDir: dir, DataDir: desktopDataDir(home, name, defaultProfileName())}
}

func TestDesktopChecks(t *testing.T) {
	home := seedForRename(t, "ok", "stale", "nomarker")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	fakeLauncher(t, home, "ok", goodMarker(t, home, "ok"))
	bad := goodMarker(t, home, "stale")
	bad.ProfileDir = "/old/place"
	fakeLauncher(t, home, "stale", bad)
	fakeLauncher(t, home, "nomarker", nil)
	orphan := fakeLauncher(t, home, "gone", &desktopMarkerData{Profile: "gone", ProfileDir: "/x", DataDir: "/y"})
	fakeLauncher(t, home, "foreign-unregistered", nil) // no marker, no profile: silent

	rs := desktopChecksFor(cfg, home)
	by := map[string]checkResult{}
	for _, r := range rs {
		by[plain(r.line)] = r
	}
	find := func(sub string) checkResult {
		t.Helper()
		for k, r := range by {
			if strings.Contains(k, sub) {
				return r
			}
		}
		t.Fatalf("no result containing %q in %v", sub, by)
		return checkResult{}
	}
	if r := find("ok: launcher ok"); r.status != statusOK {
		t.Errorf("ok: %+v", r)
	}
	if r := find("stale: launcher is stale"); r.status != statusWarn || !r.fixable {
		t.Errorf("stale should be a fixable warn: %+v", r)
	}
	if r := find("nomarker"); r.status != statusWarn || r.fixable || !strings.Contains(plain(r.line), "not created by paddock") {
		t.Errorf("nomarker should be non-fixable warn: %+v", r)
	}
	r := find("orphan launcher")
	if r.status != statusWarn || !r.fixable {
		t.Fatalf("orphan: %+v", r)
	}
	if len(rs) != 4 {
		t.Errorf("expected 4 results (foreign app silent), got %d", len(rs))
	}
	if err := r.fix(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Error("orphan launcher should be removed")
	}
}

func TestDesktopChecksNoLaunchers(t *testing.T) {
	home := seedForRename(t, "a")
	cfg, _ := config.Load()
	if rs := desktopChecksFor(cfg, home); len(rs) != 0 {
		t.Errorf("expected nothing, got %d", len(rs))
	}
}

func TestDesktopRemoveRefusesNonPaddockApp(t *testing.T) {
	home := seedForRename(t, "work")
	path := fakeLauncher(t, home, "work", nil)
	cmd := NewDesktopCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"work", "--remove"})
	if runtime.GOOS != "darwin" {
		t.Skip("macOS only")
	}
	err := cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "not created by paddock") {
		t.Fatalf("expected refusal, got %v", err)
	}
	if _, serr := os.Stat(path); serr != nil {
		t.Error("app must still exist")
	}
}

func TestDesktopRemoveKeepsDataDir(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS only")
	}
	home := seedForRename(t, "work")
	path := fakeLauncher(t, home, "work", goodMarker(t, home, "work"))
	data := desktopDataDir(home, "work", defaultProfileName())
	if err := os.MkdirAll(data, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := NewDesktopCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"work", "--remove"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("launcher should be gone")
	}
	if _, err := os.Stat(data); err != nil {
		t.Error("data dir must be kept")
	}
}

func TestBuildDesktopLauncherRefusesNonPaddockApp(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS only")
	}
	home := seedForRename(t, "work")
	path := fakeLauncher(t, home, "work", nil)
	_, err := buildDesktopLauncher("work", func(string) {})
	if err == nil || !strings.Contains(err.Error(), "not created by paddock") {
		t.Fatalf("expected refusal, got %v", err)
	}
	if _, serr := os.Stat(path); serr != nil {
		t.Error("existing app must be intact")
	}
	if _, serr := os.Stat(filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".paddock-tmp.app")); serr == nil {
		t.Error("no temp bundle should be left")
	}
}
