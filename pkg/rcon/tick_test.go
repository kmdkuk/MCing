package rcon

import (
	"errors"
	"math"
	"slices"
	"testing"
)

const (
	vanillaUnknownTPS  = "Unknown or incomplete command. See below for errortps<--[HERE]"
	oldUnknownTPS      = "Unknown or incomplete command, see below for errortps<--[HERE]"
	oldUnknownTick     = "Unknown or incomplete command, see below for errortick query<--[HERE]"
	tickQueryRunning   = "The game is running normally"
	tickQueryLagging   = "The game is running, but can't keep up with the target tick rate"
	tickQueryFrozen    = "The game is frozen"
	tickQuerySprinting = "The game is sprinting"
	percentiles        = "Percentiles: P50: 0.9ms P95: 2.7ms P99: 6.7ms. Sample: 100"
)

// tickQuery returns the output of `tick query` with the average time per tick.
func tickQuery(state, target, average string) string {
	return state + "Target tick rate: " + target + " per second.\n" +
		"Average time per tick: " + average + "ms (Target: 50.0ms)" + percentiles
}

// sprintingTickQuery returns the output of `tick query` while the game is sprinting.
func sprintingTickQuery(average string) string {
	return tickQuerySprinting + "Target tick rate: 20.0 per second (ignored, reference only).\n" +
		"Average time per tick: " + average + "ms" + percentiles
}

func TestTickRate(t *testing.T) {
	tests := []struct {
		name string
		tps  string
		// query is the output of `tick query`. It is not sent if it is empty.
		query   string
		want    float64
		wantErr error
	}{
		{name: "tps of Paper", tps: "§6TPS from last 1m, 5m, 15m: §c7.4§r, §c7.4§r, §c7.4\n§r", want: 7.4},
		{name: "tps over 20 with a mark", tps: "§6TPS from last 1m, 5m, 15m: §a*20.0, §a*20.0, §a*20.0", want: 20},
		{name: "tps over 20", tps: "TPS from last 1m, 5m, 15m: 20.02, 20.0, 20.0", want: 20.02},
		{name: "tps with one value", tps: "TPS from last 1m, 5m, 15m: 19.5", want: 19.5},
		{
			name:  "tps with decimal commas",
			tps:   "TPS from last 1m, 5m, 15m: 19,5, 20,0, 20,0",
			query: tickQuery(tickQueryRunning, "20.0", "100.0"),
			want:  10,
		},
		{
			name:    "tps in an unknown number format",
			tps:     "TPS from last 1m, 5m, 15m: 19.5.1, 20.0, 20.0",
			query:   oldUnknownTick,
			wantErr: ErrTickRateUnsupported,
		},
		{
			name:  "running",
			tps:   vanillaUnknownTPS,
			query: tickQuery(tickQueryRunning, "20.0", "1.1"),
			want:  20,
		},
		{
			name:  "lagging",
			tps:   vanillaUnknownTPS,
			query: tickQuery(tickQueryLagging, "20.0", "51.3"),
			want:  1000 / 51.3,
		},
		{name: "slow ticks", tps: vanillaUnknownTPS, query: tickQuery(tickQueryLagging, "20.0", "100.0"), want: 10},
		{name: "high target", tps: vanillaUnknownTPS, query: tickQuery(tickQueryRunning, "100.0", "0.4"), want: 100},
		{name: "frozen", tps: vanillaUnknownTPS, query: tickQuery(tickQueryFrozen, "20.0", "0.7"), want: 20},
		{name: "no time per tick", tps: vanillaUnknownTPS, query: tickQuery(tickQueryRunning, "20.0", "0.0"), want: 20},
		{name: "sprinting", tps: vanillaUnknownTPS, query: sprintingTickQuery("2.8"), want: 1000 / 2.8},
		{
			name:  "format codes in tick query",
			tps:   vanillaUnknownTPS,
			query: "§aThe game is running normally§rTarget tick rate: §e20.0§r per second.\nAverage time per tick: §c100.0§rms",
			want:  10,
		},
		{
			name:    "sprinting without time per tick",
			tps:     vanillaUnknownTPS,
			query:   sprintingTickQuery("0.0"),
			wantErr: ErrTickRateUnsupported,
		},
		{
			name:    "target of 0",
			tps:     vanillaUnknownTPS,
			query:   tickQuery(tickQueryRunning, "0.0", "1.1"),
			wantErr: ErrTickRateUnsupported,
		},
		{name: "unknown commands", tps: oldUnknownTPS, query: oldUnknownTick, wantErr: ErrTickRateUnsupported},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: a server that answers the commands as the case says
			var commands []string
			mock := &MockConsole{
				WriteFunc: func(cmd string) (int, error) {
					commands = append(commands, cmd)
					return 1, nil
				},
				ReadFunc: func() (string, int, error) {
					if commands[len(commands)-1] == "tps" {
						return tt.tps, 1, nil
					}
					return tt.query, 1, nil
				},
			}

			// When: the tick rate is requested
			got, err := TickRate(mock)

			// Then: the value is returned, and `tick query` is sent only if `tps` has none
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("TickRate() error = %v, want %v", err, tt.wantErr)
			}
			if math.Abs(got-tt.want) > 1e-9 {
				t.Errorf("TickRate() = %v, want %v", got, tt.want)
			}
			wantCommands := []string{"tps"}
			if tt.query != "" {
				wantCommands = append(wantCommands, "tick query")
			}
			if !slices.Equal(commands, wantCommands) {
				t.Errorf("commands = %q, want %q", commands, wantCommands)
			}
		})
	}
}

func TestTickRateError(t *testing.T) {
	errWrite := errors.New("write error")
	errRead := errors.New("read error")
	tests := []struct {
		name      string
		writeErrs []error
		reads     []readResult
		wantErr   error
	}{
		{name: "writing tps fails", writeErrs: []error{errWrite}, wantErr: errWrite},
		{
			name:      "writing tick query fails",
			writeErrs: []error{nil, errWrite},
			reads:     []readResult{{resp: vanillaUnknownTPS, id: 1, err: nil}},
			wantErr:   errWrite,
		},
		{name: "reading fails", reads: []readResult{{resp: "", id: 0, err: errRead}}, wantErr: errRead},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: a connection that fails as the case says
			conn := newFakeConn(tt.writeErrs, tt.reads)

			// When: the tick rate is requested
			_, err := TickRate(conn)

			// Then: the error is returned as is, not as an unsupported server
			if !errors.Is(err, tt.wantErr) || errors.Is(err, ErrTickRateUnsupported) {
				t.Errorf("TickRate() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}
