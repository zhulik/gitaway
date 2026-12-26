package feature_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"go.laravel.com/config"
	"go.laravel.com/web"

	"app/metrics"
)

func TestMetricsLoadResolvesOTELEnvVars(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		vars     map[string]string
		wantEnd  string
		wantHdr  string
		wantIntv time.Duration
	}{
		{
			name:    "shared endpoint appends v1/metrics",
			vars:    map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://collector:4318/"},
			wantEnd: "http://collector:4318/v1/metrics",
		},
		{
			name: "metrics endpoint overrides shared endpoint",
			vars: map[string]string{
				"OTEL_EXPORTER_OTLP_ENDPOINT":         "http://collector:4318",
				"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT": "http://metrics:4318/v1/metrics",
			},
			wantEnd: "http://metrics:4318/v1/metrics",
		},
		{
			name: "disabled SDK turns metrics off",
			vars: map[string]string{
				"OTEL_EXPORTER_OTLP_ENDPOINT": "http://collector:4318",
				"OTEL_SDK_DISABLED":           "true",
			},
			wantEnd: "",
		},
		{
			name: "exporter none turns metrics off",
			vars: map[string]string{
				"OTEL_EXPORTER_OTLP_ENDPOINT": "http://collector:4318",
				"OTEL_METRICS_EXPORTER":       "none",
			},
			wantEnd: "",
		},
		{
			name: "headers merge and interval parses",
			vars: map[string]string{
				"OTEL_EXPORTER_OTLP_ENDPOINT":        "http://collector:4318",
				"OTEL_EXPORTER_OTLP_HEADERS":         "x-api-key=shared",
				"OTEL_EXPORTER_OTLP_METRICS_HEADERS": "x-api-key=metrics%20key",
				"OTEL_METRIC_EXPORT_INTERVAL":        "15000",
			},
			wantEnd:  "http://collector:4318/v1/metrics",
			wantHdr:  "metrics key",
			wantIntv: 15 * time.Second,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			env := (&config.Env{}).With(testCase.vars)
			got := metrics.Load(env)

			if got.Endpoint != testCase.wantEnd {
				t.Errorf("Endpoint = %q, want %q", got.Endpoint, testCase.wantEnd)
			}

			if testCase.wantHdr != "" && got.Headers["x-api-key"] != testCase.wantHdr {
				t.Errorf("x-api-key = %q, want %q", got.Headers["x-api-key"], testCase.wantHdr)
			}

			if testCase.wantIntv != 0 && got.Interval != testCase.wantIntv {
				t.Errorf("Interval = %v, want %v", got.Interval, testCase.wantIntv)
			}
		})
	}
}

func TestMetricsStartPushesToOTLPCollector(t *testing.T) {
	t.Parallel()

	var received atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/metrics" && r.Header.Get("X-Api-Key") == "test-key" {
			received.Add(1)
		}

		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	ctx := context.Background()

	provider, err := metrics.Start(ctx, metrics.Config{
		Endpoint: srv.URL + "/v1/metrics",
		Headers:  map[string]string{"x-api-key": "test-key"},
		Interval: time.Hour,
	}, "gitaway-test")
	if err != nil {
		t.Fatalf("metrics.Start: %v", err)
	}

	defer func() { _ = provider.Shutdown(ctx) }()

	err = provider.ForceFlush(ctx)
	if err != nil {
		t.Fatalf("ForceFlush: %v", err)
	}

	if received.Load() == 0 {
		t.Fatal("expected OTLP collector to receive at least one /v1/metrics push")
	}
}

func TestMetricsHTTPRecordsCountDurationAndActive(t *testing.T) {
	t.Parallel()

	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))

	middleware, err := metrics.NewHTTP(provider)
	if err != nil {
		t.Fatalf("metrics.NewHTTP: %v", err)
	}

	httpReq := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/repositories/acme/app", nil)
	req := web.NewRequest(httpReq)
	res := middleware.Handle(req, func(inner *web.Request) *web.Response {
		inner.SetRoute(web.Route{URI: "/repositories/{owner}/{repo}"})

		return web.Abort(http.StatusNotFound)
	})

	if res.Status != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", res.Status, http.StatusNotFound)
	}

	var collected metricdata.ResourceMetrics

	err = reader.Collect(context.Background(), &collected)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}

	seen := make(map[string]bool)

	for _, scope := range collected.ScopeMetrics {
		for _, metric := range scope.Metrics {
			seen[metric.Name] = true

			if metric.Name == "http.server.request.count" {
				sum, ok := metric.Data.(metricdata.Sum[int64])
				if !ok || len(sum.DataPoints) != 1 {
					t.Fatalf("unexpected request count data: %#v", metric.Data)
				}

				attrs := sum.DataPoints[0].Attributes
				assertAttr(t, attrs, "http.request.method", http.MethodGet)
				assertAttr(t, attrs, "http.route", "/repositories/{owner}/{repo}")
				assertIntAttr(t, attrs, "http.response.status_code", http.StatusNotFound)
			}
		}
	}

	for _, name := range []string{
		"http.server.request.count",
		"http.server.request.duration",
		"http.server.active_requests",
	} {
		if !seen[name] {
			t.Errorf("missing metric %q in collected output", name)
		}
	}
}

func assertAttr(t *testing.T, attrs attribute.Set, key, want string) {
	t.Helper()

	val, ok := attrs.Value(attribute.Key(key))
	if !ok || val.AsString() != want {
		t.Errorf("attr %q = %v, want %q", key, val, want)
	}
}

func assertIntAttr(t *testing.T, attrs attribute.Set, key string, want int64) {
	t.Helper()

	val, ok := attrs.Value(attribute.Key(key))
	if !ok || val.AsInt64() != want {
		t.Errorf("attr %q = %v, want %d", key, val, want)
	}
}
