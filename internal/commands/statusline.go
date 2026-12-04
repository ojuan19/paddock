package commands

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"

	"github.com/ojuan19/paddock/internal/ui"
)

// optNum is a number that tolerates absence and wrong types: a non-numeric
// value leaves OK false instead of failing the whole decode.
type optNum struct {
	V  float64
	OK bool
}

func (n *optNum) UnmarshalJSON(b []byte) error {
	var f float64
	if json.Unmarshal(b, &f) == nil {
		n.V, n.OK = f, true
	}
	return nil
}

// usageWindow is one rate-limit window as sent by Claude Code on stdin.
// Every field is a pointer because any of them may be absent.
type usageWindow struct {
	UsedPercentage optNum `json:"used_percentage"`
	ResetsAt       optNum `json:"resets_at"`
}

type usageSpend struct {
	UsedPercentage optNum `json:"used_percentage"`
	UsedUSD        optNum `json:"used_usd"`
	LimitUSD       optNum `json:"limit_usd"`
	ResetsAt       optNum `json:"resets_at"`
}

type usageInput struct {
	RateLimits *struct {
		FiveHour   *usageWindow `json:"five_hour"`
		SevenDay   *usageWindow `json:"seven_day"`
		SpendLimit *usageSpend  `json:"spend_limit"`
	} `json:"rate_limits"`
}

const (
	usageAmberAt = 70
	usageRedAt   = 90
	usageResetAt = 80
)

func NewStatuslineCmd() *cobra.Command {
	var profile, color string
	cmd := &cobra.Command{
		Use:    "statusline",
		Short:  "(internal) Statusline command for Claude Code",
		Hidden: true,
		// The statusline must never fail or write to stderr because of input.
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, args []string) error {
			ui.ForceColor()
			// Always drain stdin fully: not draining can leave Claude with a
			// SIGPIPE on close.
			data, _ := io.ReadAll(cmd.InOrStdin())
			name := lipgloss.NewStyle().Foreground(ui.ResolveColor(color)).Render(profile)
			line := "[" + name + "]"
			if os.Getenv("PADDOCK_STATUSLINE_USAGE") != "0" {
				var in usageInput
				// A wrong-typed field (UnmarshalTypeError) still leaves the other
				// fields decoded, so keep what we have. Syntax errors fall back.
				err := json.Unmarshal(data, &in)
				var typeErr *json.UnmarshalTypeError
				if err == nil || errors.As(err, &typeErr) {
					if u := formatUsage(in, time.Now()); u != "" {
						line += " " + u
					}
				}
			}
			fmt.Fprint(cmd.OutOrStdout(), line)
			return nil
		},
	}
	cmd.Flags().StringVar(&profile, "profile", "", "Profile name to display")
	cmd.Flags().StringVar(&color, "color", "", "Color of the profile")
	_ = cmd.MarkFlagRequired("profile")
	_ = cmd.MarkFlagRequired("color")
	return cmd
}

// formatUsage renders the usage segments (without the profile prefix), e.g.
// "5h 92% (1h20m) 7d 18% $12/$50". Returns "" when nothing is present.
func formatUsage(in usageInput, now time.Time) string {
	if in.RateLimits == nil {
		return ""
	}
	rl := in.RateLimits
	var segs []string
	if w := rl.FiveHour; w != nil && w.UsedPercentage.OK {
		segs = append(segs, usageSegment("5h", w.UsedPercentage.V, w.ResetsAt, now))
	}
	if w := rl.SevenDay; w != nil && w.UsedPercentage.OK {
		segs = append(segs, usageSegment("7d", w.UsedPercentage.V, w.ResetsAt, now))
	}
	if s := rl.SpendLimit; s != nil && s.UsedUSD.OK && s.LimitUSD.OK {
		pct := 0.0
		if s.UsedPercentage.OK {
			pct = s.UsedPercentage.V
		} else if s.LimitUSD.V > 0 {
			pct = s.UsedUSD.V / s.LimitUSD.V * 100
		}
		label := fmt.Sprintf("$%d/$%d", int(math.Round(s.UsedUSD.V)), int(math.Round(s.LimitUSD.V)))
		segs = append(segs, usageSegmentText(label, pct, s.ResetsAt, now))
	}
	return strings.Join(segs, " ")
}

func usageSegment(label string, pct float64, resetsAt optNum, now time.Time) string {
	pct = math.Round(pct)
	return usageSegmentText(fmt.Sprintf("%s %d%%", label, int(pct)), pct, resetsAt, now)
}

func usageSegmentText(text string, pct float64, resetsAt optNum, now time.Time) string {
	pct = math.Round(pct)
	if pct >= usageResetAt && resetsAt.OK {
		if d := untilReset(resetsAt.V, now); d > 0 {
			text += " (" + formatDuration(d) + ")"
		}
	}
	return lipgloss.NewStyle().Foreground(usageColor(pct)).Render(text)
}

func usageColor(pct float64) lipgloss.Color {
	switch {
	case pct >= usageRedAt:
		return ui.ResolveColor("red")
	case pct >= usageAmberAt:
		return ui.ResolveColor("amber")
	default:
		return ui.ResolveColor("gray")
	}
}

// untilReset converts a resets_at value (unix seconds, or milliseconds when
// above 1e12) into the time remaining. Returns 0 when already past.
func untilReset(resetsAt float64, now time.Time) time.Duration {
	if resetsAt > 1e12 {
		resetsAt /= 1000
	}
	d := time.Unix(int64(resetsAt), 0).Sub(now)
	if d < 0 {
		return 0
	}
	return d
}

// formatDuration renders "1h20m", "45m", or "2d3h". Rounds to the nearest minute.
func formatDuration(d time.Duration) string {
	mins := int(math.Round(d.Minutes()))
	if mins < 1 {
		return "<1m"
	}
	days, hours, m := mins/1440, (mins%1440)/60, mins%60
	switch {
	case days > 0:
		return fmt.Sprintf("%dd%dh", days, hours)
	case hours > 0:
		return fmt.Sprintf("%dh%dm", hours, m)
	default:
		return fmt.Sprintf("%dm", m)
	}
}
