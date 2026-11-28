package main

import (
	"testing"
	"time"
)

// fixedClock lets a test move time forward without sleeping.
type fixedClock struct{ t time.Time }

func (c *fixedClock) Now() time.Time          { return c.t }
func (c *fixedClock) Advance(d time.Duration) { c.t = c.t.Add(d) }

func TestFleetSameIDReplaces(t *testing.T) {
	// Spec: a second report from the same id replaces the first, so a
	// restarted agent cannot count twice. Correct behavior sums to 4, not 10.
	clock := &fixedClock{t: time.Unix(1000, 0)}
	f := NewFleet(clock.Now)

	f.Report(MachineReport{ID: "ubuntu", CS: 3, CW: 2})
	f.Report(MachineReport{ID: "ubuntu", CS: 1, CW: 1})

	cs, cw := f.Sum()
	if cs != 1 || cw != 1 {
		t.Fatalf("sum = %d,%d; want 1,1 (replace, not add)", cs, cw)
	}
	if got := len(f.List()); got != 1 {
		t.Fatalf("entries = %d, want 1", got)
	}
}

func TestFleetSumsAcrossMachines(t *testing.T) {
	// Spec: add cs and cw across machines because tmux panes belong to one
	// machine. Correct sum is 5,5.
	f := NewFleet(func() time.Time { return time.Unix(1000, 0) })
	f.Report(MachineReport{ID: "hub", CS: 2, CW: 1})
	f.Report(MachineReport{ID: "ubuntu", CS: 3, CW: 4})

	cs, cw := f.Sum()
	if cs != 5 || cw != 5 {
		t.Fatalf("sum = %d,%d; want 5,5", cs, cw)
	}
}

func TestFleetTTLExpiry(t *testing.T) {
	// Spec: last-seen TTL is 60 s. A machine that leaves stops counting.
	clock := &fixedClock{t: time.Unix(1000, 0)}
	f := NewFleet(clock.Now)
	if f.ttl != 60*time.Second {
		t.Fatalf("ttl = %s, want 60s", f.ttl)
	}

	f.Report(MachineReport{ID: "ubuntu", CS: 2, CW: 3})

	// 60 s later the entry is still live (TTL has not passed).
	clock.Advance(60 * time.Second)
	if cs, cw := f.Sum(); cs != 2 || cw != 3 {
		t.Fatalf("at 60s sum = %d,%d; want 2,3", cs, cw)
	}

	// Just past the TTL the entry drops out.
	clock.Advance(time.Second)
	if cs, cw := f.Sum(); cs != 0 || cw != 0 {
		t.Fatalf("after ttl sum = %d,%d; want 0,0", cs, cw)
	}
	if got := len(f.List()); got != 0 {
		t.Fatalf("entries after ttl = %d, want 0", got)
	}
}

func TestFleetReportRefreshesLastSeen(t *testing.T) {
	clock := &fixedClock{t: time.Unix(1000, 0)}
	f := NewFleet(clock.Now)
	f.Report(MachineReport{ID: "ubuntu", CS: 1, CW: 1})

	// A fresh report at 50 s keeps the machine alive past its original TTL.
	clock.Advance(50 * time.Second)
	f.Report(MachineReport{ID: "ubuntu", CS: 1, CW: 1})
	clock.Advance(50 * time.Second)

	if cs, _ := f.Sum(); cs != 1 {
		t.Fatalf("sum = %d, want 1 (report refreshed last-seen)", cs)
	}
}

func TestFleetListLastSeen(t *testing.T) {
	clock := &fixedClock{t: time.Unix(1000, 0)}
	f := NewFleet(clock.Now)
	f.Report(MachineReport{ID: "b", CS: 1, CW: 0})
	clock.Advance(10 * time.Second)
	f.Report(MachineReport{ID: "a", CS: 0, CW: 2})

	entries := f.List()
	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(entries))
	}
	// Ordered by id.
	if entries[0].ID != "a" || entries[1].ID != "b" {
		t.Fatalf("order = %s,%s; want a,b", entries[0].ID, entries[1].ID)
	}
	if entries[0].LastSeen != 1010 || entries[1].LastSeen != 1000 {
		t.Fatalf("last_seen = %d,%d; want 1010,1000", entries[0].LastSeen, entries[1].LastSeen)
	}
}

func TestFleetIgnoresEmptyID(t *testing.T) {
	f := NewFleet(func() time.Time { return time.Unix(1000, 0) })
	f.Report(MachineReport{ID: "", CS: 5, CW: 5})
	if cs, cw := f.Sum(); cs != 0 || cw != 0 {
		t.Fatalf("sum = %d,%d; want 0,0", cs, cw)
	}
}
