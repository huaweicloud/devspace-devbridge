package cmd

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"huawei.com/devbridge/internal/netutil"
)

func pingResults(seq ...*netutil.PingResult) func(int32) *netutil.PingResult {
	return func(i int32) *netutil.PingResult {
		if int(i) < len(seq) {
			return seq[i]
		}
		return seq[len(seq)-1]
	}
}

func TestValidatePingURI(t *testing.T) {
	tests := []struct {
		uri     string
		wantErr bool
	}{
		{"http://127.0.0.1:8080", false},
		{"https://example.com/path", false},
		{"not a uri", true},
		{"example.com", true},
		{"://missing-scheme", true},
	}
	for _, tt := range tests {
		t.Run(tt.uri, func(t *testing.T) {
			err := validatePingURI(tt.uri)
			if tt.wantErr != (err != nil) {
				t.Fatalf("validatePingURI(%q) err = %v, wantErr = %v", tt.uri, err, tt.wantErr)
			}
		})
	}
}

func TestRunPingLoopContinuesAfterFailure(t *testing.T) {
	seq := []*netutil.PingResult{
		{StatusText: "tunnel disconnected", Err: errors.New("boom")},
		{StatusText: "tunnel disconnected", Err: errors.New("boom")},
		{StatusText: "200 OK"},
	}
	next := pingResults(seq...)

	var calls int32
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	out := &cancelWriter{cancel: cancel, cancelAt: 3}
	probe := func(context.Context, string) *netutil.PingResult {
		i := atomic.AddInt32(&calls, 1) - 1
		return next(i)
	}

	stats, err := runPingLoop(ctx, "http://example.com", probe, time.Millisecond, out)
	if err == nil {
		t.Fatal("a run that had failed probes must exit non-nil (exit code 1)")
	}
	if calls != 3 {
		t.Fatalf("expected 3 probes, got %d", calls)
	}
	if stats.total != 3 || stats.failures != 2 {
		t.Fatalf("stats = %+v, want total=3 failures=2", stats)
	}
	output := out.buf.String()
	if !strings.Contains(output, "tunnel disconnected") {
		t.Fatalf("missing error line in output: %q", output)
	}
	if !strings.Contains(output, "200 OK") {
		t.Fatalf("missing success line after recovery: %q", output)
	}
}

func TestRunPingLoopStopsOnContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var calls int32
	probe := func(context.Context, string) *netutil.PingResult {
		atomic.AddInt32(&calls, 1)
		return &netutil.PingResult{StatusText: "200 OK"}
	}

	var buf bytes.Buffer
	stats, err := runPingLoop(ctx, "http://example.com", probe, time.Millisecond, &buf)
	if err != nil {
		t.Fatalf("runPingLoop returned error: %v", err)
	}
	if calls != 0 {
		t.Fatalf("expected no probes after cancellation, got %d", calls)
	}
	if stats.total != 0 || stats.failures != 0 {
		t.Fatalf("stats = %+v, want zero", stats)
	}
}

func TestRunPingLoopExitsZeroAfterCancelWhenAllSucceeded(t *testing.T) {
	seq := []*netutil.PingResult{
		{StatusText: "200 OK"},
		{StatusText: "200 OK"},
	}
	next := pingResults(seq...)

	var calls int32
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	probe := func(context.Context, string) *netutil.PingResult {
		i := atomic.AddInt32(&calls, 1) - 1
		return next(i)
	}

	// Cancel the context after the second result line is written.
	out := &cancelWriter{cancel: cancel, cancelAt: 2}
	stats, err := runPingLoop(ctx, "http://example.com", probe, time.Millisecond, out)
	if err != nil {
		t.Fatalf("all-success run must exit nil, got: %v", err)
	}
	if calls != 2 {
		t.Fatalf("expected 2 probes, got %d", calls)
	}
	if stats.total != 2 || stats.failures != 0 {
		t.Fatalf("stats = %+v, want total=2 failures=0", stats)
	}
}

func TestRunPingLoopExitsOneAfterCancelWhenAnyFailed(t *testing.T) {
	seq := []*netutil.PingResult{
		{StatusText: "200 OK"},
		{StatusText: "tunnel disconnected", Err: errors.New("boom")},
	}
	next := pingResults(seq...)

	var calls int32
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	probe := func(context.Context, string) *netutil.PingResult {
		i := atomic.AddInt32(&calls, 1) - 1
		return next(i)
	}

	out := &cancelWriter{cancel: cancel, cancelAt: 2}
	stats, err := runPingLoop(ctx, "http://example.com", probe, time.Millisecond, out)
	if err == nil {
		t.Fatal("a run with any failed probe must exit non-nil (exit code 1)")
	}
	if calls != 2 {
		t.Fatalf("expected 2 probes, got %d", calls)
	}
	if stats.total != 2 || stats.failures != 1 {
		t.Fatalf("stats = %+v, want total=2 failures=1", stats)
	}
	if !strings.Contains(err.Error(), "failed") && !strings.Contains(err.Error(), "失败") {
		t.Fatalf("exit error should summarize failures, got: %v", err)
	}
}

type cancelWriter struct {
	buf      bytes.Buffer
	cancel   func()
	cancelAt int
	writes   int
}

func (w *cancelWriter) Write(p []byte) (int, error) {
	w.buf.Write(p)
	w.writes++
	if w.cancel != nil && w.writes >= w.cancelAt {
		w.cancel()
	}
	return len(p), nil
}
