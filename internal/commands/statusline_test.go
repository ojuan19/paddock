package commands

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ojuan19/paddock/internal/ui"
)

func parseUsage(t *testing.T, s string) usageInput {
	t.Helper()
	var in usageInput
	if err := json.Unmarshal([]byte(s), &in); err != nil {
		t.Fatal(err)
	}
	return in
}

// plain strips ANSI escape sequences.
func plain(s string) string {
	var b strings.Builder
	esc := false
	for _, r := range s {
		switch {
		case r == 0x1b:
			esc = true
		case esc && r == 'm':
			esc = false
		case !esc:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func TestFormatUsage(t *testing.T) {
	ui.ForceColor()
	now := time.Unix(1_700_000_000, 0)
	cases := []struct {
		name, json, want string
	}{
		{"empty", `{}`, ""},
		{"no windows", `{"rate_limits":{}}`, ""},
		{"both", `{"rate_limits":{"five_hour":{"used_percentage":42.4},"seven_day":{"used_percentage":18.6}}}`, "5h 42% 7d 19%"},
		{"only seven", `{"rate_limits":{"seven_day":{"used_percentage":5}}}`, "7d 5%"},
		{"reset shown", fmt.Sprintf(`{"rate_limits":{"five_hour":{"used_percentage":92.4,"resets_at":%d},"seven_day":{"used_percentage":18}}}`, now.Unix()+4800), "5h 92% (1h20m) 7d 18%"},
		{"reset hidden below 80", fmt.Sprintf(`{"rate_limits":{"five_hour":{"used_percentage":79,"resets_at":%d}}}`, now.Unix()+4800), "5h 79%"},
		{"reset past", fmt.Sprintf(`{"rate_limits":{"five_hour":{"used_percentage":95,"resets_at":%d}}}`, now.Unix()-10), "5h 95%"},
		{"reset millis", fmt.Sprintf(`{"rate_limits":{"five_hour":{"used_percentage":85,"resets_at":%d}}}`, (now.Unix()+1800)*1000), "5h 85% (30m)"},
		{"spend", `{"rate_limits":{"spend_limit":{"used_usd":12.4,"limit_usd":50}}}`, "$12/$50"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := plain(formatUsage(parseUsage(t, c.json), now))
			if got != c.want {
				t.Fatalf("got %q want %q", got, c.want)
			}
		})
	}
}

func TestUsageColor(t *testing.T) {
	if usageColor(69.9) != ui.ResolveColor("gray") ||
		usageColor(70) != ui.ResolveColor("amber") ||
		usageColor(89.9) != ui.ResolveColor("amber") ||
		usageColor(90) != ui.ResolveColor("red") {
		t.Fatal("color thresholds wrong")
	}
}

func TestFormatDuration(t *testing.T) {
	cases := map[time.Duration]string{
		20 * time.Second: "<1m",
		45 * time.Minute: "45m",
		80 * time.Minute: "1h20m",
		51 * time.Hour:   "2d3h",
	}
	for d, want := range cases {
		if got := formatDuration(d); got != want {
			t.Errorf("%v: got %q want %q", d, got, want)
		}
	}
}

func runStatusline(t *testing.T, stdin string, env string) string {
	t.Helper()
	t.Setenv("PADDOCK_STATUSLINE_USAGE", env)
	cmd := NewStatuslineCmd()
	var out, errb bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errb)
	cmd.SetIn(strings.NewReader(stdin))
	cmd.SetArgs([]string{"--profile", "x", "--color", "blue"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("statusline errored: %v", err)
	}
	if errb.Len() != 0 {
		t.Fatalf("stderr not empty: %q", errb.String())
	}
	return plain(out.String())
}

func TestStatuslineCmd(t *testing.T) {
	if got := runStatusline(t, "garbage", ""); got != "[x]" {
		t.Errorf("garbage: %q", got)
	}
	if got := runStatusline(t, "", ""); got != "[x]" {
		t.Errorf("empty: %q", got)
	}
	in := `{"rate_limits":{"five_hour":{"used_percentage":10}}}`
	if got := runStatusline(t, in, ""); got != "[x] 5h 10%" {
		t.Errorf("usage: %q", got)
	}
	if got := runStatusline(t, in, "0"); got != "[x]" {
		t.Errorf("opt-out: %q", got)
	}
}

func TestFormatUsageRoundsOnce(t *testing.T) {
	ui.ForceColor()
	now := time.Unix(1_700_000_000, 0)
	reset := now.Unix() + 3600
	// 89.6 rounds to 90: label 90%, red, reset shown.
	got := formatUsage(parseUsage(t, fmt.Sprintf(`{"rate_limits":{"five_hour":{"used_percentage":89.6,"resets_at":%d}}}`, reset)), now)
	if plain(got) != "5h 90% (1h0m)" {
		t.Errorf("89.6: %q", plain(got))
	}
	if !strings.Contains(got, "224;108;108") {
		t.Errorf("89.6 should be red: %q", got)
	}
	// 79.5 rounds to 80: label 80%, reset shown.
	got = formatUsage(parseUsage(t, fmt.Sprintf(`{"rate_limits":{"five_hour":{"used_percentage":79.5,"resets_at":%d}}}`, reset)), now)
	if plain(got) != "5h 80% (1h0m)" {
		t.Errorf("79.5: %q", plain(got))
	}
}

func TestStatuslineWrongTypedFieldKeepsOthers(t *testing.T) {
	in := `{"rate_limits":{"five_hour":{"used_percentage":"oops"},"seven_day":{"used_percentage":18}}}`
	if got := runStatusline(t, in, ""); got != "[x] 7d 18%" {
		t.Errorf("got %q", got)
	}
}
