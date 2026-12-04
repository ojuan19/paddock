package commands

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ojuan19/paddock/internal/config"
)

func TestListJSON(t *testing.T) {
	home := seedForRename(t, "zeta", "alpha")
	links, err := config.LoadLinks()
	if err != nil {
		t.Fatal(err)
	}
	links.Links["/b/dir"] = "alpha"
	links.Links["/a/dir"] = "alpha"
	if err := links.Save(); err != nil {
		t.Fatal(err)
	}

	cmd := NewListCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--json"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "\x1b") {
		t.Error("json output contains ANSI codes")
	}
	var got []listEntry
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out.String())
	}
	if len(got) != 2 || got[0].Name != "alpha" || got[1].Name != "zeta" {
		t.Fatalf("not sorted by name: %+v", got)
	}
	if got[0].Default || !got[1].Default {
		t.Errorf("default flag wrong: %+v", got)
	}
	if want := filepath.Join(home, ".paddock", "profiles", "alpha"); got[0].ConfigDir != want {
		t.Errorf("config_dir %q want %q", got[0].ConfigDir, want)
	}
	if len(got[0].Links) != 2 || got[0].Links[0] != "/a/dir" || got[0].Links[1] != "/b/dir" {
		t.Errorf("links not sorted: %v", got[0].Links)
	}
	if got[1].Links == nil || len(got[1].Links) != 0 {
		t.Errorf("empty links should be []: %#v", got[1].Links)
	}
}

func chdirTemp(t *testing.T) {
	t.Helper()
	old, _ := os.Getwd()
	dir := t.TempDir()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
}

func runWhichJSON(t *testing.T, extra ...string) (map[string]any, error) {
	t.Helper()
	cmd := NewWhichCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(append([]string{"--json"}, extra...))
	if err := cmd.Execute(); err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(out.Bytes(), &m); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out.String())
	}
	return m, nil
}

func TestWhichJSONDefault(t *testing.T) {
	home := seedForRename(t, "alpha")
	t.Setenv("PADDOCK_PROFILE", "")
	chdirTemp(t)
	m, err := runWhichJSON(t, "--quiet")
	if err != nil {
		t.Fatal(err)
	}
	if m["profile"] != "alpha" || m["rule"] != "default" {
		t.Errorf("got %v", m)
	}
	if want := filepath.Join(home, ".paddock", "profiles", "alpha"); m["config_dir"] != want {
		t.Errorf("config_dir %v want %v", m["config_dir"], want)
	}
}

func TestWhichJSONEnv(t *testing.T) {
	seedForRename(t, "alpha", "beta")
	t.Setenv("PADDOCK_PROFILE", "beta")
	chdirTemp(t)
	m, err := runWhichJSON(t)
	if err != nil {
		t.Fatal(err)
	}
	if m["profile"] != "beta" || m["rule"] != "env" {
		t.Errorf("got %v", m)
	}
}

func TestWhichJSONNone(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PADDOCK_PROFILE", "")
	chdirTemp(t)
	m, err := runWhichJSON(t)
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := m["profile"]; !ok || v != nil {
		t.Errorf("profile should be null: %v", m)
	}
	if m["rule"] != "none" || m["source"] != "" || m["config_dir"] != "" {
		t.Errorf("got %v", m)
	}
}

func TestWhichJSONResolverErrorStillFails(t *testing.T) {
	seedForRename(t, "alpha")
	t.Setenv("PADDOCK_PROFILE", "ghost")
	chdirTemp(t)
	_, err := runWhichJSON(t)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestWhichJSONEnvSource(t *testing.T) {
	seedForRename(t, "alpha", "beta")
	t.Setenv("PADDOCK_PROFILE", "beta")
	chdirTemp(t)
	m, err := runWhichJSON(t)
	if err != nil {
		t.Fatal(err)
	}
	if m["source"] != "$PADDOCK_PROFILE" {
		t.Errorf("source %v", m["source"])
	}
}

func TestWhichJSONDotfile(t *testing.T) {
	seedForRename(t, "alpha", "beta")
	t.Setenv("PADDOCK_PROFILE", "")
	chdirTemp(t)
	cwd, _ := os.Getwd()
	if err := os.WriteFile(filepath.Join(cwd, ".paddock"), []byte("beta\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := runWhichJSON(t)
	if err != nil {
		t.Fatal(err)
	}
	if m["profile"] != "beta" || m["rule"] != "dotfile" || m["source"] == "" {
		t.Errorf("got %v", m)
	}
}

func TestWhichJSONLinks(t *testing.T) {
	seedForRename(t, "alpha", "beta")
	t.Setenv("PADDOCK_PROFILE", "")
	chdirTemp(t)
	cwd, _ := os.Getwd()
	links, err := config.LoadLinks()
	if err != nil {
		t.Fatal(err)
	}
	links.Links[cwd] = "beta"
	if err := links.Save(); err != nil {
		t.Fatal(err)
	}
	m, err := runWhichJSON(t)
	if err != nil {
		t.Fatal(err)
	}
	if m["profile"] != "beta" || m["rule"] != "links" || m["source"] == "" {
		t.Errorf("got %v", m)
	}
}
