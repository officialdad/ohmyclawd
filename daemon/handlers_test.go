package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTestHandler(t *testing.T) (*Handler, *State, *Metrics) {
	t.Helper()
	s := NewState()
	m := NewMetrics()
	f := NewFleet(func() time.Time { return time.Unix(1747353660, 0) })
	return NewHandler(s, m, f, func() time.Time { return time.Unix(1747353660, 0) }, ""), s, m
}

func TestUsageHandler200(t *testing.T) {
	h, s, _ := newTestHandler(t)
	s.Store(&Usage{S: 50, W: 25, ST: "allowed", OK: true, Ts: 100})

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/usage", nil))
	if rr.Code != 200 {
		t.Fatalf("status = %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), `"s":50`) {
		t.Fatalf("body = %s", rr.Body.String())
	}
}

func TestHealthzHandler(t *testing.T) {
	h, _, _ := newTestHandler(t)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rr.Code != 200 || rr.Body.String() != "ok" {
		t.Fatalf("body=%q code=%d", rr.Body.String(), rr.Code)
	}
}

func TestUsageHandler_BlockedWithoutToken(t *testing.T) {
	s := NewState()
	m := NewMetrics()
	f := NewFleet(time.Now)
	h := NewHandler(s, m, f, time.Now, "mysecret")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/usage", nil))
	if rr.Code != 401 {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
}

func TestHealthz_PassesThroughWithToken(t *testing.T) {
	s := NewState()
	m := NewMetrics()
	f := NewFleet(time.Now)
	h := NewHandler(s, m, f, time.Now, "mysecret")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rr.Code != 200 {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestMetricsHandler(t *testing.T) {
	h, s, m := newTestHandler(t)
	s.Store(&Usage{Ts: 1747353600}) // 60 s ago given fixed Now
	m.IncProbe()
	m.IncFail()

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rr.Code != 200 {
		t.Fatalf("code = %d", rr.Code)
	}
	body := rr.Body.String()
	for _, want := range []string{
		"ohmyclawd_probe_total 1",
		"ohmyclawd_probe_fail_total 1",
		"ohmyclawd_probe_last_age_seconds 60",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in:\n%s", want, body)
		}
	}
}

func TestReportRefusedWithoutToken(t *testing.T) {
	s := NewState()
	m := NewMetrics()
	f := NewFleet(time.Now)
	h := NewHandler(s, m, f, time.Now, "")

	req := httptest.NewRequest(http.MethodPost, "/report", strings.NewReader(`{"id":"a","cs":1,"cw":1,"ts":1}`))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when no token is set, got %d", rr.Code)
	}
}

func TestReportRequiresToken(t *testing.T) {
	s := NewState()
	m := NewMetrics()
	f := NewFleet(time.Now)
	h := NewHandler(s, m, f, time.Now, "secret")

	// Correct token.
	req := httptest.NewRequest(http.MethodPost, "/report", strings.NewReader(`{"id":"a","cs":2,"cw":3,"ts":1}`))
	req.Header.Set("Authorization", "Bearer secret")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != 200 {
		t.Fatalf("status = %d, body = %s", rr.Code, rr.Body.String())
	}

	// Wrong token is refused before the handler runs.
	req = httptest.NewRequest(http.MethodPost, "/report", strings.NewReader(`{"id":"b","cs":9,"cw":9,"ts":1}`))
	req.Header.Set("Authorization", "Bearer wrong")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != 401 {
		t.Fatalf("expected 401 for wrong token, got %d", rr.Code)
	}
}

func TestReportRejectsBadBody(t *testing.T) {
	h := NewHandler(NewState(), NewMetrics(), NewFleet(time.Now), time.Now, "secret")
	req := httptest.NewRequest(http.MethodPost, "/report", strings.NewReader(`not json`))
	req.Header.Set("Authorization", "Bearer secret")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rr.Code)
	}
}

func TestFleetEndpointListsMachines(t *testing.T) {
	f := NewFleet(func() time.Time { return time.Unix(1000, 0) })
	f.Report(MachineReport{ID: "ubuntu", CS: 1, CW: 2})
	h := NewHandler(NewState(), NewMetrics(), f, time.Now, "secret")

	req := httptest.NewRequest(http.MethodGet, "/fleet", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != 200 {
		t.Fatalf("status = %d", rr.Code)
	}
	body := rr.Body.String()
	if !strings.Contains(body, `"id":"ubuntu"`) || !strings.Contains(body, `"last_seen":1000`) {
		t.Fatalf("body = %s", body)
	}
}

func TestUsageSumsFleetTmuxCounts(t *testing.T) {
	f := NewFleet(func() time.Time { return time.Unix(1000, 0) })
	f.Report(MachineReport{ID: "hub", CS: 2, CW: 1})
	f.Report(MachineReport{ID: "ubuntu", CS: 3, CW: 4})

	s := NewState()
	// Account figures come from the hub probe. With no probe yet they are 0,
	// and the fleet must not contribute to them.
	h := NewHandler(s, NewMetrics(), f, time.Now, "")

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/usage", nil))
	body := rr.Body.String()
	for _, want := range []string{`"cs":5`, `"cw":5`, `"s":0`, `"w":0`} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in %s", want, body)
		}
	}
}

func TestUsageKeepsProbeFieldsNotSummed(t *testing.T) {
	f := NewFleet(func() time.Time { return time.Unix(1000, 0) })
	f.Report(MachineReport{ID: "ubuntu", CS: 2, CW: 2})

	s := NewState()
	s.Store(&Usage{S: 17, SR: 21, W: 3, WR: 9161, ST: "allowed", OK: true, Ts: 1000})
	h := NewHandler(s, NewMetrics(), f, time.Now, "")

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/usage", nil))
	body := rr.Body.String()
	// Probe figures pass through unchanged, never summed with fleet reports.
	for _, want := range []string{`"s":17`, `"sr":21`, `"w":3`, `"wr":9161`, `"st":"allowed"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in %s", want, body)
		}
	}
	if !strings.Contains(body, `"cs":2`) || !strings.Contains(body, `"cw":2`) {
		t.Fatalf("fleet counts missing: %s", body)
	}
}
