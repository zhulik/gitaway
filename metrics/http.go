package metrics

import (
	"cmp"
	"fmt"
	"net/http"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"go.laravel.com/web"
)

const meterScope = "gitaway/http"

var durationBuckets = []float64{
	0.005, 0.01, 0.025, 0.05, 0.075, 0.1, 0.25, 0.5, 0.75, 1, 2.5, 5, 7.5, 10,
}

// HTTP records standard OpenTelemetry HTTP server metrics for every routed request.
type HTTP struct {
	requests metric.Int64Counter
	duration metric.Float64Histogram
	active   metric.Int64UpDownCounter
}

// NewHTTP creates an HTTP metrics middleware backed by provider.
func NewHTTP(provider metric.MeterProvider) (HTTP, error) {
	meter := provider.Meter(meterScope)

	requests, err := meter.Int64Counter(
		"http.server.request.count",
		metric.WithDescription("Total number of HTTP requests handled."),
		metric.WithUnit("{request}"),
	)
	if err != nil {
		return HTTP{}, fmt.Errorf("create request counter: %w", err)
	}

	duration, err := meter.Float64Histogram(
		"http.server.request.duration",
		metric.WithDescription("Duration of HTTP server requests."),
		metric.WithUnit("s"),
		metric.WithExplicitBucketBoundaries(durationBuckets...),
	)
	if err != nil {
		return HTTP{}, fmt.Errorf("create request duration histogram: %w", err)
	}

	active, err := meter.Int64UpDownCounter(
		"http.server.active_requests",
		metric.WithDescription("Number of active HTTP server requests."),
		metric.WithUnit("{request}"),
	)
	if err != nil {
		return HTTP{}, fmt.Errorf("create active requests counter: %w", err)
	}

	return HTTP{
		requests: requests,
		duration: duration,
		active:   active,
	}, nil
}

// Handle measures request count, latency, and active requests for next.
func (mw HTTP) Handle(req *web.Request, next web.Next) *web.Response {
	start := time.Now()
	methodAttr := attribute.String("http.request.method", req.Method)

	mw.active.Add(req, 1, metric.WithAttributes(methodAttr))
	defer mw.active.Add(req, -1, metric.WithAttributes(methodAttr))

	res := next(req)
	status := http.StatusInternalServerError

	if res != nil {
		status = cmp.Or(res.Status, http.StatusOK)
	}

	opt := metric.WithAttributes(
		methodAttr,
		attribute.String("http.route", routeLabel(req)),
		attribute.Int("http.response.status_code", status),
	)

	mw.requests.Add(req, 1, opt)
	mw.duration.Record(req, time.Since(start).Seconds(), opt)

	return res
}

func routeLabel(req *web.Request) string {
	if uri := req.Route().URI; uri != "" {
		return uri
	}

	return "unmatched"
}
