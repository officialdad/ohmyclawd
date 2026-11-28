package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
)

const maxPushBody = 1 << 16

// DefaultPushBackoff stays below fleetTTL so a live agent that missed pushes
// during a hub restart reappears in the totals within one TTL of the hub return.
var DefaultPushBackoff = []time.Duration{10 * time.Second, 20 * time.Second, 30 * time.Second}

// Pusher is the agent side: it reads its own tmux counts and posts them to
// the hub every interval, backing off on failure within the fleet TTL.
type Pusher struct {
	HubURL    string
	Token     string
	MachineID string
	Interval  time.Duration
	HTTP      *http.Client
	Backoff   []time.Duration
	Sleep     func(time.Duration) // injectable for tests; nil -> time.Sleep
	Counts    func() (int, int)
	Now       func() time.Time
}

// RunPush posts one report per interval until ctx is cancelled. A failed post
// advances through Backoff and holds at its last step.
func RunPush(ctx context.Context, p *Pusher) {
	if p.Sleep == nil {
		p.Sleep = time.Sleep
	}
	if p.Now == nil {
		p.Now = time.Now
	}
	endpoint := strings.TrimRight(p.HubURL, "/") + "/report"
	idx := -1 // -1 means "use Interval"
	for ctx.Err() == nil {
		cs, cw := p.Counts()
		body, _ := json.Marshal(MachineReport{ID: p.MachineID, CS: cs, CW: cw, Ts: p.Now().Unix()})
		if err := p.post(endpoint, body); err != nil {
			log.Printf("push to %s failed: %v", endpoint, err)
			if len(p.Backoff) == 0 {
				p.Sleep(p.Interval)
				continue
			}
			idx++
			if idx >= len(p.Backoff) {
				idx = len(p.Backoff) - 1
			}
			p.Sleep(p.Backoff[idx])
			continue
		}
		idx = -1
		p.Sleep(p.Interval)
	}
}

func (p *Pusher) post(endpoint string, body []byte) error {
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if p.Token != "" {
		req.Header.Set("Authorization", "Bearer "+p.Token)
	}
	resp, err := p.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}

// RunLocalReport keeps the hub's own tmux counts in the fleet map as one more
// machine entry, so /usage sums every machine with the same code path.
func RunLocalReport(ctx context.Context, tw *TmuxWatcher, f *Fleet, id string, interval time.Duration) {
	report := func() {
		f.Report(MachineReport{ID: id, CS: tw.Sessions(), CW: tw.Waiting(), Ts: time.Now().Unix()})
	}
	report()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			report()
		}
	}
}
