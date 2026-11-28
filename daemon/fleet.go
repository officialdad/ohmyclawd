package main

import (
	"sort"
	"sync"
	"time"
)

// fleetTTL is how long a machine stays live after its last report. A machine
// that leaves the LAN stops reporting and drops out with no action.
const fleetTTL = 60 * time.Second

// MachineReport is what an agent pushes to the hub and what the hub stores
// per machine. Only tmux counts travel between machines: the Anthropic
// rate-limit figures are per account and live on the hub probe alone.
type MachineReport struct {
	ID string `json:"id"`
	CS int    `json:"cs"`
	CW int    `json:"cw"`
	Ts int64  `json:"ts"`
}

// FleetEntry is one live machine as served on GET /fleet.
type FleetEntry struct {
	ID       string `json:"id"`
	CS       int    `json:"cs"`
	CW       int    `json:"cw"`
	LastSeen int64  `json:"last_seen"`
}

type fleetMachine struct {
	report   MachineReport
	lastSeen time.Time
}

// Fleet keeps the per-machine map keyed by machine id. A second report from
// the same id replaces the first, so a restarted agent cannot count twice.
type Fleet struct {
	mu       sync.Mutex
	machines map[string]*fleetMachine
	now      func() time.Time
	ttl      time.Duration
}

func NewFleet(now func() time.Time) *Fleet {
	if now == nil {
		now = time.Now
	}
	return &Fleet{machines: make(map[string]*fleetMachine), now: now, ttl: fleetTTL}
}

// Report stores or replaces the entry for r.ID and resets its last-seen time.
func (f *Fleet) Report(r MachineReport) {
	if r.ID == "" {
		return
	}
	f.mu.Lock()
	f.machines[r.ID] = &fleetMachine{report: r, lastSeen: f.now()}
	f.mu.Unlock()
}

// Sum adds cs and cw over live machines. Expired entries are pruned as they
// are seen. The Anthropic fields s, sr, w, wr and st are never accepted here,
// so they cannot be summed by accident.
func (f *Fleet) Sum() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now()
	cs, cw := 0, 0
	for id, m := range f.machines {
		if now.Sub(m.lastSeen) > f.ttl {
			delete(f.machines, id)
			continue
		}
		cs += m.report.CS
		cw += m.report.CW
	}
	return cs, cw
}

// List returns live machines with their last-seen unix time, ordered by id.
func (f *Fleet) List() []FleetEntry {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now()
	out := make([]FleetEntry, 0, len(f.machines))
	for id, m := range f.machines {
		if now.Sub(m.lastSeen) > f.ttl {
			delete(f.machines, id)
			continue
		}
		out = append(out, FleetEntry{
			ID:       id,
			CS:       m.report.CS,
			CW:       m.report.CW,
			LastSeen: m.lastSeen.Unix(),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
