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
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/database/factories"
	"app/metrics"
	"app/models"
	"app/tests"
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

func TestMetricsSyncNotificationsCounts(t *testing.T) {
	t.Parallel()

	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))

	syncMetrics, err := metrics.NewSync(provider)
	if err != nil {
		t.Fatalf("metrics.NewSync: %v", err)
	}

	ctx := context.Background()
	syncMetrics.Record(ctx, models.NotificationSyncDetails{
		Imported:   []string{"1", "2", "3", "4", "5"},
		Updated:    []string{},
		Removed:    []string{"6", "7"},
		Dismissed:  []string{"8", "9", "10"},
		MarkedDone: []string{"11"},
	})

	var collected metricdata.ResourceMetrics

	err = reader.Collect(ctx, &collected)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}

	found := false

	for _, scope := range collected.ScopeMetrics {
		for _, metricItem := range scope.Metrics {
			if metricItem.Name != "gitaway.sync.notifications.count" {
				continue
			}

			found = true
			counts := parseSyncMetricCounts(t, metricItem)

			if counts["imported"] != 5 {
				t.Errorf("imported = %d, want 5", counts["imported"])
			}

			if _, ok := counts["updated"]; ok {
				t.Errorf("expected updated outcome to be skipped, got %d", counts["updated"])
			}

			if counts["removed"] != 2 {
				t.Errorf("removed = %d, want 2", counts["removed"])
			}

			if counts["dismissed"] != 3 {
				t.Errorf("dismissed = %d, want 3", counts["dismissed"])
			}

			if counts["marked_done"] != 1 {
				t.Errorf("marked_done = %d, want 1", counts["marked_done"])
			}
		}
	}

	if !found {
		t.Fatal("missing gitaway.sync.notifications.count metric")
	}
}

func parseSyncMetricCounts(t *testing.T, metricItem metricdata.Metrics) map[string]int64 {
	t.Helper()

	sum, ok := metricItem.Data.(metricdata.Sum[int64])
	if !ok {
		t.Fatalf("unexpected data type: %#v", metricItem.Data)
	}

	counts := make(map[string]int64)

	for _, dataPoint := range sum.DataPoints {
		val, ok := dataPoint.Attributes.Value(attribute.Key("outcome"))
		if !ok {
			t.Fatal("missing outcome attribute")
		}

		counts[val.AsString()] = dataPoint.Value
	}

	return counts
}

//nolint:paralleltest // interacts with test database
func TestMetricsRegisterUnreadGauge(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))

	unreadGauge, err := metrics.RegisterUnreadGauge(provider)
	if err != nil {
		t.Fatalf("RegisterUnreadGauge: %v", err)
	}

	// Clean up existing notifications
	_, _ = model.Query[models.Notification]().Delete(ctx)

	// Create 1 visible (not dismissed, triaged) via factory
	client.Create(factories.Notification, func(n *models.Notification) {
		n.ID = "vis-1"
		n.DismissedAt = nil
		now := time.Now()
		n.TriagedAt = &now
	})

	// Create 1 dismissed (should be ignored by models.Visible)
	client.Create(factories.Notification, func(n *models.Notification) {
		n.ID = "dis-1"
		now := time.Now()
		n.DismissedAt = &now
		n.TriagedAt = &now
	})

	// Create 1 untriaged (should be ignored by models.Visible)
	client.Create(factories.Notification, func(n *models.Notification) {
		n.ID = "unt-1"
		n.DismissedAt = nil
		n.TriagedAt = nil
	})

	err = unreadGauge.Refresh(ctx)
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}

	var collected metricdata.ResourceMetrics

	// Collect with context.Background() to match OpenTelemetry's PeriodicReader,
	// which does not carry the Laravel application context.
	err = reader.Collect(context.Background(), &collected)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}

	found := false

	for _, scope := range collected.ScopeMetrics {
		for _, metricItem := range scope.Metrics {
			if metricItem.Name != "gitaway.notifications.unread" {
				continue
			}

			found = true

			gauge, ok := metricItem.Data.(metricdata.Gauge[int64])
			if !ok || len(gauge.DataPoints) != 1 {
				t.Fatalf("unexpected gauge data: %#v", metricItem.Data)
			}

			if got := gauge.DataPoints[0].Value; got != 1 {
				t.Errorf("unread count = %d, want 1", got)
			}
		}
	}

	if !found {
		t.Fatal("missing gitaway.notifications.unread metric")
	}
}

func TestMetricsPullRequestsMerged(t *testing.T) {
	t.Parallel()

	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))

	prMetrics, err := metrics.NewPullRequests(provider)
	if err != nil {
		t.Fatalf("metrics.NewPullRequests: %v", err)
	}

	ctx := context.Background()
	prMetrics.RecordMerged(ctx)
	prMetrics.RecordMerged(ctx)

	var collected metricdata.ResourceMetrics

	err = reader.Collect(ctx, &collected)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}

	found := false

	for _, scope := range collected.ScopeMetrics {
		for _, metricItem := range scope.Metrics {
			if metricItem.Name != "gitaway.pull_requests.merged" {
				continue
			}

			found = true

			sum, ok := metricItem.Data.(metricdata.Sum[int64])
			if !ok || len(sum.DataPoints) != 1 {
				t.Fatalf("unexpected counter data: %#v", metricItem.Data)
			}

			if got := sum.DataPoints[0].Value; got != 2 {
				t.Errorf("merged count = %d, want 2", got)
			}
		}
	}

	if !found {
		t.Fatal("missing gitaway.pull_requests.merged metric")
	}
}
