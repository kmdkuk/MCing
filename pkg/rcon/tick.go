package rcon

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
)

// ErrTickRateUnsupported is returned when the server answers neither `tps` nor `tick query` with a tick rate.
var ErrTickRateUnsupported = errors.New("the server does not report the tick rate")

var (
	// tpsPattern matches the 1-minute value in the output of `tps` of Spigot and Paper, for example
	// "TPS from last 1m, 5m, 15m: 7.4, 7.4, 7.4". Older versions mark a value over 20 with "*".
	// The end of the number is checked, so that a value in another format is not cut off to a wrong one.
	tpsPattern = regexp.MustCompile(`TPS from last 1m, 5m, 15m:\s*\*?(\d+(?:\.\d+)?)(?:,\s|\s|$)`)
	// tickQueryPattern matches the target tick rate and the average time per tick in the output of
	// `tick query` of vanilla 1.20.3 and later. The optional group tells that the game is sprinting.
	// RCON joins separate messages without a newline, so the pattern must not be anchored to lines.
	tickQueryPattern = regexp.MustCompile(
		`Target tick rate:\s*(\d+(?:\.\d+)?)\s+per second(\s*\(ignored, reference only\))?\.?\s+` +
			`Average time per tick:\s*(\d+(?:\.\d+)?)ms`,
	)
)

// millisecondsPerSecond converts the time per tick into a tick rate.
const millisecondsPerSecond = 1000

// TickRate returns the number of ticks per second of the server.
// It is the 1-minute value of `tps` if the server answers it.
// Otherwise it is converted from the average time per tick of `tick query`.
func TickRate(remoteConsole Console) (float64, error) {
	tps, err := exec(remoteConsole, "tps")
	if err != nil {
		return 0, err
	}
	if rate, ok := parseTPS(tps); ok {
		return rate, nil
	}
	query, err := exec(remoteConsole, "tick", "query")
	if err != nil {
		return 0, err
	}
	if rate, ok := parseTickQuery(query); ok {
		return rate, nil
	}
	return 0, fmt.Errorf("%w: output of tps: %q, of tick query: %q", ErrTickRateUnsupported, tps, query)
}

func parseTPS(out string) (float64, bool) {
	m := tpsPattern.FindStringSubmatch(formatCodePattern.ReplaceAllString(out, ""))
	if m == nil {
		return 0, false
	}
	return parseFinite(m[1])
}

func parseTickQuery(out string) (float64, bool) {
	m := tickQueryPattern.FindStringSubmatch(formatCodePattern.ReplaceAllString(out, ""))
	if m == nil {
		return 0, false
	}
	target, ok := parseFinite(m[1])
	if !ok || target == 0 {
		return 0, false
	}
	average, ok := parseFinite(m[3])
	if !ok {
		return 0, false
	}
	sprinting := m[2] != ""
	if average == 0 {
		// The average is too short to be shown. A sprinting server has no target to report instead.
		if sprinting {
			return 0, false
		}
		return target, true
	}
	rate := millisecondsPerSecond / average
	if !sprinting {
		rate = min(target, rate)
	}
	return rate, !math.IsInf(rate, 0)
}

// parseFinite parses a finite number.
func parseFinite(s string) (float64, bool) {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsInf(v, 0) || math.IsNaN(v) {
		return 0, false
	}
	return v, true
}
