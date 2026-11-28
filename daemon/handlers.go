package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync/atomic"
	"time"
)

type Metrics struct {
	probe atomic.Uint64
	fail  atomic.Uint64
}

func NewMetrics() *Metrics   { return &Metrics{} }
func (m *Metrics) IncProbe() { m.probe.Add(1) }
func (m *Metrics) IncFail()  { m.fail.Add(1) }

type Handler struct {
	state   *State
	metrics *Metrics
	fleet   *Fleet
	now     func() time.Time
	mux     *http.ServeMux
}

func NewHandler(s *State, m *Metrics, f *Fleet, now func() time.Time, token string) *Handler {
	if now == nil {
		now = time.Now
	}
	h := &Handler{state: s, metrics: m, fleet: f, now: now, mux: http.NewServeMux()}

	protected := http.NewServeMux()
	protected.HandleFunc("/usage", h.usage)
	protected.HandleFunc("/metrics", h.prom)
	protected.HandleFunc("/fleet", h.fleetList)
	protected.HandleFunc("/report", h.report(token))

	h.mux.Handle("/usage", AuthMiddleware(token, protected))
	h.mux.Handle("/metrics", AuthMiddleware(token, protected))
	h.mux.Handle("/fleet", AuthMiddleware(token, protected))
	h.mux.Handle("/report", AuthMiddleware(token, protected))
	h.mux.HandleFunc("/healthz", h.healthz)
	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) { h.mux.ServeHTTP(w, r) }

func (h *Handler) usage(w http.ResponseWriter, r *http.Request) {
	u, _ := h.state.Load()
	// The account-level figures come from the hub probe alone. Only the tmux
	// counts are summed across machines, so s, sr, w, wr and st stay exact.
	u.CS, u.CW = h.fleet.Sum()
	body, _ := json.Marshal(u)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(body)
}

// report accepts one machine's tmux counts. It refuses when no token is set:
// an open write endpoint on the LAN lets anyone fake the waiting state.
func (h *Handler) report(token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if token == "" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":"report requires a token"}`))
			return
		}
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var rep MachineReport
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPushBody))
		if err := dec.Decode(&rep); err != nil || rep.ID == "" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid report"}`))
			return
		}
		h.fleet.Report(rep)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}
}

func (h *Handler) fleetList(w http.ResponseWriter, r *http.Request) {
	body, _ := json.Marshal(h.fleet.List())
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(body)
}

func (h *Handler) healthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain")
	_, _ = w.Write([]byte("ok"))
}

func (h *Handler) prom(w http.ResponseWriter, r *http.Request) {
	u, _ := h.state.Load()
	age := 0
	if u != nil && u.Ts > 0 {
		age = int(h.now().Unix() - u.Ts)
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	fmt.Fprintf(w, "# HELP ohmyclawd_probe_total Total probe attempts since start\n")
	fmt.Fprintf(w, "# TYPE ohmyclawd_probe_total counter\n")
	fmt.Fprintf(w, "ohmyclawd_probe_total %d\n", h.metrics.probe.Load())
	fmt.Fprintf(w, "# HELP ohmyclawd_probe_fail_total Probe failures since start\n")
	fmt.Fprintf(w, "# TYPE ohmyclawd_probe_fail_total counter\n")
	fmt.Fprintf(w, "ohmyclawd_probe_fail_total %d\n", h.metrics.fail.Load())
	fmt.Fprintf(w, "# HELP ohmyclawd_probe_last_age_seconds Seconds since last probe attempt\n")
	fmt.Fprintf(w, "# TYPE ohmyclawd_probe_last_age_seconds gauge\n")
	fmt.Fprintf(w, "ohmyclawd_probe_last_age_seconds %d\n", age)
}
