package commands

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ojuan19/paddock/internal/config"
	"github.com/ojuan19/paddock/internal/profile"
	"github.com/ojuan19/paddock/internal/ui"
)

const (
	desktopMarker   = "paddock.json"
	errDesktopOSMsg = "Claude Desktop profiles are macOS only for now"
)

// desktopMarkerData is written inside the launcher bundle so doctor can tell
// whether the launcher still points at the current profile dir.
type desktopMarkerData struct {
	Profile    string `json:"profile"`
	ProfileDir string `json:"profile_dir"`
	DataDir    string `json:"data_dir"`
}

// --- pure helpers ---

// desktopDataDir is the Electron user data dir for a profile. The default
// profile reuses Claude Desktop's own dir, so it keeps the existing sign-in
// and its launcher can run next to the other profiles.
func desktopDataDir(home, name, defaultProfile string) string {
	if name == defaultProfile {
		return filepath.Join(home, "Library", "Application Support", "Claude")
	}
	return filepath.Join(home, "Library", "Application Support", "Claude-"+name)
}

// defaultProfileName returns the configured default profile, or "" when the
// config cannot be read.
func defaultProfileName() string {
	cfg, err := config.Load()
	if err != nil {
		return ""
	}
	return cfg.DefaultProfile
}

func desktopLauncherPath(home, name string) string {
	return filepath.Join(home, "Applications", "Claude "+name+".app")
}

func desktopMarkerPath(launcher string) string {
	return filepath.Join(launcher, "Contents", "Resources", desktopMarker)
}

// appleScriptString renders s as an AppleScript string literal.
func appleScriptString(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}

// desktopLauncherScript builds the AppleScript the launcher runs. Every
// path goes through `quoted form of` so spaces and quotes survive the shell.
func desktopLauncherScript(profileDir, dataDir string) string {
	return `do shell script "/usr/bin/open -n -a Claude --env " & quoted form of ` +
		appleScriptString("CLAUDE_CONFIG_DIR="+profileDir) +
		` & " --args " & quoted form of ` +
		appleScriptString("--user-data-dir="+dataDir)
}

func marshalDesktopMarker(name, profileDir, dataDir string) ([]byte, error) {
	return json.MarshalIndent(desktopMarkerData{Profile: name, ProfileDir: profileDir, DataDir: dataDir}, "", "  ")
}

func readDesktopMarker(launcher string) (desktopMarkerData, error) {
	var m desktopMarkerData
	data, err := os.ReadFile(desktopMarkerPath(launcher))
	if err != nil {
		return m, err
	}
	err = json.Unmarshal(data, &m)
	return m, err
}

// findClaudeApp returns the Claude.app bundle under /Applications or
// ~/Applications (in that order), or "" when neither exists. Read-only use.
func findClaudeApp(home string) string {
	for _, p := range []string{"/Applications/Claude.app", filepath.Join(home, "Applications", "Claude.app")} {
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			return p
		}
	}
	return ""
}

// removeDesktopLauncher deletes a launcher bundle, but only if it carries a
// paddock marker. It never touches the data dir.
func removeDesktopLauncher(launcher string) error {
	if _, err := readDesktopMarker(launcher); err != nil {
		return fmt.Errorf("%s was not created by paddock; refusing to touch it", launcher)
	}
	return os.RemoveAll(launcher)
}

func launcherExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// iconFileName normalizes a CFBundleIconFile value to a file name with extension.
func iconFileName(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if filepath.Ext(v) == "" {
		v += ".icns"
	}
	return v
}

// --- command ---

func NewDesktopCmd() *cobra.Command {
	var remove, open bool
	cmd := &cobra.Command{
		Use:   "desktop [name]",
		Short: "Create a Claude Desktop launcher for a profile (macOS)",
		Long: "Create a small launcher app, \"Claude <name>.app\", in ~/Applications that opens " +
			"Claude Desktop with its own user data dir and CLAUDE_CONFIG_DIR set to the profile. " +
			"paddock does not copy or modify Claude.app. With no name, lists launchers.",
		Args:         cobra.MaximumNArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if runtime.GOOS != "darwin" {
				return errors.New(errDesktopOSMsg)
			}
			if len(args) == 0 {
				return runDesktopList(cmd)
			}
			if remove {
				return runDesktopRemove(cmd, args[0])
			}
			return runDesktopCreate(cmd, args[0], open)
		},
	}
	cmd.Flags().BoolVar(&remove, "remove", false, "Delete the launcher (the data dir is kept)")
	cmd.Flags().BoolVar(&open, "open", false, "Launch it right after creating")
	return cmd
}

func desktopProfile(name string) (*config.Config, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("loading config: %w", err)
	}
	if _, ok := cfg.Profiles[name]; !ok {
		msg := ui.Error(fmt.Sprintf("No profile named %q", name))
		if s := ui.SuggestProfile(name, profileNames(cfg)); s != "" {
			msg += "\n" + s
		}
		return nil, errors.New(msg)
	}
	return cfg, nil
}

func runDesktopList(cmd *cobra.Command) error {
	out := cmd.OutOrStdout()
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	if len(cfg.Profiles) == 0 {
		fmt.Fprintln(out, ui.Muted("No profiles yet. Run '")+ui.Bold("paddock add <name>")+ui.Muted("'."))
		return nil
	}
	var with, without []string
	for _, n := range profileNames(cfg) {
		p := desktopLauncherPath(home, n)
		if launcherExists(p) {
			with = append(with, fmt.Sprintf("%s  %s", ui.ProfileName(cfg.Profiles[n].Color, n), ui.Path(p)))
		} else {
			without = append(without, ui.ProfileName(cfg.Profiles[n].Color, n))
		}
	}
	fmt.Fprintln(out, "With a Desktop launcher:")
	if len(with) == 0 {
		fmt.Fprintln(out, "  "+ui.Muted("(none)"))
	}
	for _, l := range with {
		fmt.Fprintln(out, "  "+l)
	}
	if len(without) > 0 {
		fmt.Fprintln(out, "Without (run `paddock desktop <name>`):")
		for _, l := range without {
			fmt.Fprintln(out, "  "+l)
		}
	}
	return nil
}

func runDesktopRemove(cmd *cobra.Command, name string) error {
	out := cmd.OutOrStdout()
	if err := profile.ValidateName(name); err != nil {
		return fmt.Errorf("invalid profile name %q: %w", name, err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	launcher := desktopLauncherPath(home, name)
	dataDir := desktopDataDir(home, name, defaultProfileName())
	if !launcherExists(launcher) {
		fmt.Fprintln(out, ui.Muted("No launcher for "+name+" at "+launcher))
		return nil
	}
	if err := removeDesktopLauncher(launcher); err != nil {
		return err
	}
	fmt.Fprintln(out, ui.Success("Removed ")+ui.Path(launcher))
	fmt.Fprintln(out, ui.Muted("  data dir kept (login and sessions): "+dataDir))
	return nil
}

func runDesktopCreate(cmd *cobra.Command, name string, open bool) error {
	out := cmd.OutOrStdout()
	cfg, err := desktopProfile(name)
	if err != nil {
		return err
	}
	launcher, err := buildDesktopLauncher(name, func(msg string) {
		fmt.Fprintln(cmd.ErrOrStderr(), ui.Warn(msg))
	})
	if err != nil {
		return err
	}
	p := cfg.Profiles[name]
	fmt.Fprintln(out, ui.Success("Created launcher for ")+ui.ProfileName(p.Color, name))
	fmt.Fprintln(out, "  "+ui.Path(launcher))
	if name == cfg.DefaultProfile {
		fmt.Fprintln(out, ui.Muted("  Default profile: reuses your existing Claude Desktop sign-in."))
		fmt.Fprintln(out, ui.Muted("  Open Claude from this launcher instead of Claude.app; Claude.app only focuses a window that is already open."))
	} else {
		fmt.Fprintln(out, ui.Muted("  Open it from Finder, Spotlight or Launchpad. The first launch needs a sign-in in that window."))
		fmt.Fprintln(out, ui.Warn("Before that first sign-in, quit every other Claude window (Cmd+Q), or the login lands in the wrong one."))
	}
	fmt.Fprintln(out, ui.Muted("  Pin the launcher (not the running Claude window) to the Dock."))
	if open {
		if err := exec.Command("/usr/bin/open", launcher).Run(); err != nil {
			return fmt.Errorf("opening launcher: %w", err)
		}
	}
	return nil
}

// buildDesktopLauncher (re)creates the launcher app for a profile and returns
// its path. The new bundle is built next to the final path and swapped in only
// when complete, so a failure leaves any existing launcher intact. warn
// receives non-fatal problems (icon copy).
func buildDesktopLauncher(name string, warn func(string)) (string, error) {
	if runtime.GOOS != "darwin" {
		return "", errors.New(errDesktopOSMsg)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	profileDir, err := profile.Dir(name)
	if err != nil {
		return "", err
	}
	dataDir := desktopDataDir(home, name, defaultProfileName())
	launcher := desktopLauncherPath(home, name)
	// Hidden siblings: osacompile needs a .app suffix to emit a bundle, and the
	// leading dot keeps them out of the "Claude *.app" doctor glob.
	tmp := filepath.Join(filepath.Dir(launcher), "."+filepath.Base(launcher)+".paddock-tmp.app")
	old := filepath.Join(filepath.Dir(launcher), "."+filepath.Base(launcher)+".paddock-old.app")

	exists := launcherExists(launcher)
	if exists {
		if _, err := readDesktopMarker(launcher); err != nil {
			return "", fmt.Errorf("%s exists but was not created by paddock; move it away and retry", launcher)
		}
	}
	claudeApp := findClaudeApp(home)
	if claudeApp == "" {
		return "", errors.New("Claude Desktop not found in /Applications or ~/Applications. Install it from https://claude.ai/download and retry.")
	}
	if err := os.MkdirAll(filepath.Dir(launcher), 0o755); err != nil {
		return "", fmt.Errorf("creating ~/Applications: %w", err)
	}
	_ = os.RemoveAll(tmp)
	_ = os.RemoveAll(old)

	fail := func(err error) (string, error) {
		_ = os.RemoveAll(tmp)
		return "", err
	}

	script := desktopLauncherScript(profileDir, dataDir)
	if msg, err := exec.Command("/usr/bin/osacompile", "-o", tmp, "-e", script).CombinedOutput(); err != nil {
		return fail(fmt.Errorf("osacompile failed: %v: %s", err, strings.TrimSpace(string(msg))))
	}
	if err := applyClaudeIcon(claudeApp, tmp); err != nil {
		warn("could not fully copy Claude's icon (launcher may use the default icon): " + err.Error())
	}
	marker, err := marshalDesktopMarker(name, profileDir, dataDir)
	if err != nil {
		return fail(err)
	}
	if err := os.WriteFile(desktopMarkerPath(tmp), marker, 0o644); err != nil {
		return fail(fmt.Errorf("writing launcher marker: %w", err))
	}
	// Best-effort re-seal after editing resources; failure is harmless.
	_ = exec.Command("/usr/bin/codesign", "--force", "--deep", "-s", "-", tmp).Run()

	// Swap in, keeping the old launcher recoverable until the rename succeeds.
	if exists {
		if err := os.Rename(launcher, old); err != nil {
			return fail(fmt.Errorf("replacing existing launcher: %w", err))
		}
	}
	if err := os.Rename(tmp, launcher); err != nil {
		if exists {
			_ = os.Rename(old, launcher)
		}
		return fail(fmt.Errorf("installing launcher: %w", err))
	}
	_ = os.RemoveAll(old)
	_ = exec.Command("/usr/bin/touch", launcher).Run()
	return launcher, nil
}

func plistPrint(plist, key string) string {
	raw, err := exec.Command("/usr/libexec/PlistBuddy", "-c", "Print :"+key, plist).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

// applyClaudeIcon makes the launcher look like Claude. Modern macOS prefers the
// asset catalog (Assets.car + CFBundleIconName) over the .icns, so both are
// handled. Only the launcher is ever modified; Claude.app is read-only here.
func applyClaudeIcon(claudeApp, launcher string) error {
	var errs []string
	res := filepath.Join(claudeApp, "Contents", "Resources")
	claudePlist := filepath.Join(claudeApp, "Contents", "Info.plist")
	launcherRes := filepath.Join(launcher, "Contents", "Resources")
	launcherPlist := filepath.Join(launcher, "Contents", "Info.plist")

	if icon := iconFileName(plistPrint(claudePlist, "CFBundleIconFile")); icon == "" {
		errs = append(errs, "Claude has no CFBundleIconFile")
	} else if err := copyFileSimple(filepath.Join(res, icon), filepath.Join(launcherRes, "applet.icns")); err != nil {
		errs = append(errs, "icns: "+err.Error())
	}

	iconName := plistPrint(claudePlist, "CFBundleIconName")
	carSrc := filepath.Join(res, "Assets.car")
	carDst := filepath.Join(launcherRes, "Assets.car")
	useCatalog := false
	if iconName != "" {
		if _, err := os.Stat(carSrc); err == nil {
			if err := copyFileSimple(carSrc, carDst); err != nil {
				errs = append(errs, "Assets.car: "+err.Error())
			} else if exec.Command("/usr/libexec/PlistBuddy", "-c", "Set :CFBundleIconName "+iconName, launcherPlist).Run() == nil ||
				exec.Command("/usr/libexec/PlistBuddy", "-c", "Add :CFBundleIconName string "+iconName, launcherPlist).Run() == nil {
				useCatalog = true
			} else {
				errs = append(errs, "could not set CFBundleIconName")
			}
		}
	}
	if !useCatalog {
		// Drop the launcher's own catalog so the icns takes effect.
		_ = os.Remove(carDst)
		_ = exec.Command("/usr/libexec/PlistBuddy", "-c", "Delete :CFBundleIconName", launcherPlist).Run()
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

func copyFileSimple(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
