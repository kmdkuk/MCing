package rcon

import (
	"errors"
	"io"
	"net"
	"os"
	"testing"
)

type readResult struct {
	resp string
	id   int
	err  error
}

func sequenceReader(t *testing.T, results []readResult) (func() (string, int, error), *int) {
	t.Helper()
	count := 0
	return func() (string, int, error) {
		if count >= len(results) {
			t.Fatalf("unexpected read #%d", count+1)
		}
		r := results[count]
		count++
		return r.resp, r.id, r.err
	}, &count
}

func TestStop(t *testing.T) {
	timeout := &net.OpError{Op: "read", Net: "tcp", Source: nil, Addr: nil, Err: os.ErrDeadlineExceeded}

	tests := []struct {
		name      string
		writeErr  error
		reads     []readResult
		wantErr   bool
		wantReads int
	}{
		{
			name:     "waits until the connection is closed",
			writeErr: nil,
			reads: []readResult{
				{resp: "Stopping the server", id: 1, err: nil},
				{resp: "", id: 0, err: timeout},
				{resp: "", id: 0, err: io.EOF},
			},
			wantErr:   false,
			wantReads: 3,
		},
		{
			name:     "connection closed before the response",
			writeErr: nil,
			reads: []readResult{
				{resp: "", id: 0, err: errors.New("connection reset by peer")},
			},
			wantErr:   false,
			wantReads: 1,
		},
		{
			name:      "write error",
			writeErr:  errors.New("broken pipe"),
			reads:     nil,
			wantErr:   true,
			wantReads: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: a console that returns the reads in order
			read, count := sequenceReader(t, tt.reads)
			mock := &MockConsole{
				WriteFunc: func(cmd string) (int, error) {
					if cmd != "stop" {
						t.Errorf("unexpected command: %s", cmd)
					}
					return 1, tt.writeErr
				},
				ReadFunc: read,
			}

			// When: Stop is called
			err := Stop(mock)

			// Then: it returns after the expected reads
			if (err != nil) != tt.wantErr {
				t.Errorf("Stop() error = %v, wantErr %v", err, tt.wantErr)
			}
			if *count != tt.wantReads {
				t.Errorf("Stop() read %d times, want %d", *count, tt.wantReads)
			}
		})
	}
}
