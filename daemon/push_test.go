package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestRunPushPostsReport(t *testing.T) {
	var got []MachineReport
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/report" {
			t.Errorf("path = %s, want /report", r.URL.Path)
		}
		if gotAuth := r.Header.Get("Authorization"); gotAuth != "Bearer secret" {
			t.Errorf("auth = %q", gotAuth)
		}
		var rep MachineReport
		_ = json.NewDecoder(r.Body).Decode(&rep)
		got = append(got, rep)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	var pushes atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := &Pusher{
		HubURL:    srv.URL,
		Token:     "secret",
		MachineID: "ubuntu",
		Interval:  time.Millisecond,
		HTTP:      srv.Client(),
		Counts:    func() (int, int) { return 4, 2 },
		Now:       func() time.Time { return time.Unix(1000, 0) },
		Sleep: func(time.Duration) {
			if pushes.Add(1) >= 2 {
				cancel()
			}
		},
	}
	RunPush(ctx, p)

	if len(got) < 2 {
		t.Fatalf("posts = %d, want >=2", len(got))
	}
	if got[0].ID != "ubuntu" || got[0].CS != 4 || got[0].CW != 2 || got[0].Ts != 1000 {
		t.Fatalf("report = %+v", got[0])
	}
}

func TestRunPushBackoffOnFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	var intervals []time.Duration
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := &Pusher{
		HubURL:    srv.URL,
		MachineID: "ubuntu",
		Interval:  1 * time.Millisecond,
		HTTP:      srv.Client(),
		Backoff:   []time.Duration{1 * time.Millisecond, 2 * time.Millisecond, 4 * time.Millisecond},
		Counts:    func() (int, int) { return 0, 0 },
		Sleep: func(d time.Duration) {
			intervals = append(intervals, d)
			if len(intervals) >= 3 {
				cancel()
			}
		},
	}
	RunPush(ctx, p)

	if len(intervals) < 3 {
		t.Fatalf("slept %d times, want >=3", len(intervals))
	}
	if intervals[0] != 1*time.Millisecond || intervals[1] != 2*time.Millisecond || intervals[2] != 4*time.Millisecond {
		t.Fatalf("backoff schedule wrong: %v", intervals)
	}
}

func TestRunPushRecoversAfterFailure(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	var intervals []time.Duration
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := &Pusher{
		HubURL:    srv.URL,
		MachineID: "ubuntu",
		Interval:  7 * time.Millisecond,
		HTTP:      srv.Client(),
		Backoff:   []time.Duration{1 * time.Millisecond},
		Counts:    func() (int, int) { return 0, 0 },
		Sleep: func(d time.Duration) {
			intervals = append(intervals, d)
			if len(intervals) >= 2 {
				cancel()
			}
		},
	}
	RunPush(ctx, p)

	if len(intervals) < 2 {
		t.Fatalf("slept %d times, want >=2", len(intervals))
	}
	if intervals[0] != 1*time.Millisecond {
		t.Fatalf("first sleep = %s, want backoff", intervals[0])
	}
	if intervals[1] != 7*time.Millisecond {
		t.Fatalf("sleep after recovery = %s, want interval", intervals[1])
	}
}

func TestRunPushTrailingSlashHubURL(t *testing.T) {
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := &Pusher{
		HubURL:    srv.URL + "/",
		MachineID: "ubuntu",
		Interval:  time.Millisecond,
		HTTP:      srv.Client(),
		Counts:    func() (int, int) { return 0, 0 },
		Sleep:     func(time.Duration) { cancel() },
	}
	RunPush(ctx, p)
	if path != "/report" {
		t.Fatalf("path = %q, want /report", fmt.Sprint(path))
	}
}

func TestRunLocalReportStoresHubMachine(t *testing.T) {
	// The hub treats its own tmux as one more machine entry.
	f := NewFleet(time.Now)
	tw := NewTmuxWatcher()
	tw.sessions.Store(3)
	tw.waiting.Store(1)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		RunLocalReport(ctx, tw, f, "hub", time.Hour)
		close(done)
	}()

	// The first report happens before the first tick.
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if cs, cw := f.Sum(); cs == 3 && cw == 1 {
			if len(f.List()) != 1 || f.List()[0].ID != "hub" {
				t.Fatalf("fleet = %+v", f.List())
			}
			cancel()
			<-done
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("hub machine entry not reported")
}

func TestDefaultPushBackoffStaysWithinFleetTTL(t *testing.T) {
	// A step longer than fleetTTL would drop a live agent from the totals
	// after the hub returns from a restart.
	if len(DefaultPushBackoff) == 0 {
		t.Fatal("DefaultPushBackoff is empty")
	}
	for i, d := range DefaultPushBackoff {
		if d <= 0 || d >= fleetTTL {
			t.Fatalf("DefaultPushBackoff[%d] = %s, want 0 < d < %s", i, d, fleetTTL)
		}
	}
}
