package metrics

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerExposesAppMetrics(t *testing.T) {
	m := New(nil)
	m.HTTPRequests.WithLabelValues("GET", "/v1/ping", "200").Inc()
	m.JobRuns.WithLabelValues("reconcile", "ok").Inc()
	m.RateLimitRedis.WithLabelValues("memory").Inc()
	m.Argon2Concurrent.Set(1)

	rr := httptest.NewRecorder()
	m.Handler().ServeHTTP(rr, httptest.NewRequest("GET", "/metrics", nil))
	if rr.Code != 200 {
		t.Fatalf("status = %d", rr.Code)
	}
	body, _ := io.ReadAll(rr.Result().Body)
	text := string(body)
	for _, want := range []string{
		`musicapp_http_requests_total{method="GET",route="/v1/ping",status="200"} 1`,
		`musicapp_job_runs_total{job="reconcile",result="ok"} 1`,
		`musicapp_rate_limit_fallbacks_total{reason="memory"} 1`,
		`musicapp_argon2_in_flight 1`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("falta %q en /metrics", want)
		}
	}
}
