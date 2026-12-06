package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"sync/atomic"
	"testing"
	"time"
)

type fakeProber struct {
	calls   int
	results []struct {
		u   *Usage
		err error
	}
}

func (f *fakeProber) Run() (*Usage, error) {
	r := f.results[f.calls%len(f.results)]
	f.calls++
	return r.u, r.err
}

func TestLoopBackoffSchedule(t *testing.T) {
	fp := &fakeProber{results: []struct {
		u   *Usage
		err error
	}{
		{nil, errors.New("transient")},
		{nil, errors.New("transient")},
		{&Usage{S: 1, OK: true}, nil},
	}}
	intervals := []time.Duration{}
	var sleeps atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cfg := LoopConfig{
		Base:        1 * time.Millisecond,
		RateLimited: 5 * time.Millisecond,
		Backoff:     []time.Duration{1 * time.Millisecond, 2 * time.Millisecond, 4 * time.Millisecond},
		Sleep: func(d time.Duration) {
			intervals = append(intervals, d)
			// Cancel after we have observed all three iterations
			// (err -> Backoff[0], err -> Backoff[1], success -> Base).
			if sleeps.Add(1) >= 3 {
				cancel()
			}
		},
	}
	st := NewState()
	m := NewMetrics()
	RunLoop(ctx, fp, st, m, cfg)

	if fp.calls < 3 {
		t.Fatalf("calls = %d, want >=3", fp.calls)
	}
	if intervals[0] != 1*time.Millisecond || intervals[1] != 2*time.Millisecond {
		t.Fatalf("backoff schedule wrong: %v", intervals)
	}
	if intervals[2] != 1*time.Millisecond {
		t.Fatalf("Base sleep after success wrong: %v", intervals[2])
	}
	if u, _ := st.Load(); u.S != 1 || !u.OK {
		t.Fatalf("state not updated on success: %+v", u)
	}
	if m.probe.Load() < 3 || m.fail.Load() < 2 {
		t.Fatalf("metrics not updated: probe=%d fail=%d", m.probe.Load(), m.fail.Load())
	}
}

func TestLoopAuthRetryReloadsCreds(t *testing.T) {
	// First call returns 401 wrapped, second returns success.
	fp := &fakeProber{results: []struct {
		u   *Usage
		err error
	}{
		{nil, fmt.Errorf("status 401: %w", errAuth)},
		{&Usage{S: 7, OK: true}, nil},
	}}
	reloaded := atomic.Int32{}
	var sleeps atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cfg := LoopConfig{
		Base:        1 * time.Millisecond,
		RateLimited: 5 * time.Millisecond,
		Backoff:     []time.Duration{1 * time.Millisecond, 2 * time.Millisecond},
		ReloadCreds: func() (*Creds, error) {
			reloaded.Add(1)
			return &Creds{AccessToken: "refreshed-token"}, nil
		},
		Sleep: func(d time.Duration) {
			if sleeps.Add(1) >= 2 {
				cancel()
			}
		},
	}
	st := NewState()
	m := NewMetrics()
	RunLoop(ctx, fp, st, m, cfg)

	if reloaded.Load() < 1 {
		t.Fatalf("ReloadCreds not called on 401: %d", reloaded.Load())
	}
	if u, _ := st.Load(); u.S != 7 || !u.OK {
		t.Fatalf("post-retry state not stored: %+v", u)
	}
}

// TestLoopAuthRetryPicksUpRotatedEnvToken exercises the 401 reload path with
// the env-token source: the reload re-reads CLAUDE_CODE_OAUTH_TOKEN. A real
// daemon has a fixed process environment, so a rotated token needs a restart.
func TestLoopAuthRetryPicksUpRotatedEnvToken(t *testing.T) {
	t.Setenv(OAuthTokenEnv, "stale-token")

	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		if r.Header.Get("Authorization") != "Bearer fresh-token" {
			// Simulate the operator rotating the token between probes.
			_ = os.Setenv(OAuthTokenEnv, "fresh-token")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"type":"authentication_error"}}`))
			return
		}
		w.Header().Set(hdrS, "0.81")
		w.Header().Set(hdrW, "0.42")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"msg_x"}`))
	}))
	defer srv.Close()

	prober := &Prober{URL: srv.URL, Token: "stale-token", HTTP: srv.Client()}
	var sleeps atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cfg := LoopConfig{
		Base:        1 * time.Millisecond,
		RateLimited: 5 * time.Millisecond,
		Backoff:     []time.Duration{1 * time.Millisecond, 2 * time.Millisecond},
		ReloadCreds: func() (*Creds, error) {
			c, _, err := LoadProbeCreds(func() (*Creds, error) {
				t.Error("credentials file read despite env token")
				return nil, errors.New("should not be called")
			})
			return c, err
		},
		Sleep: func(d time.Duration) {
			if sleeps.Add(1) >= 1 {
				cancel()
			}
		},
	}
	st := NewState()
	m := NewMetrics()
	RunLoop(ctx, prober, st, m, cfg)

	if prober.Token != "fresh-token" {
		t.Fatalf("prober token not reloaded: %q", prober.Token)
	}
	if attempts.Load() < 2 {
		t.Fatalf("attempts = %d, want stale then fresh", attempts.Load())
	}
	if u, _ := st.Load(); u.S != 81 || u.W != 42 || !u.OK {
		t.Fatalf("post-reload usage not stored: %+v", u)
	}
}

// TestErrorLoggerDedupes checks a persistent error logs once and a recovery logs once.
func TestErrorLoggerDedupes(t *testing.T) {
	var lines []string
	note, clear := errorLogger(func(f string, a ...any) { lines = append(lines, fmt.Sprintf(f, a...)) })
	e := errors.New("status 401: anthropic auth error")
	note(e)
	note(e)
	clear()
	clear()
	note(e)
	want := []string{"probe failed: status 401: anthropic auth error", "probe recovered", "probe failed: status 401: anthropic auth error"}
	if !reflect.DeepEqual(lines, want) {
		t.Fatalf("lines = %q, want %q", lines, want)
	}
}
