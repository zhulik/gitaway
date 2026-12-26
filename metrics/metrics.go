package metrics

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"strings"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/runtime"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"

	"go.laravel.com/config"
)

const defaultExportInterval = 60 * time.Second

// ErrDisabled is returned by Start when OTLP metric export is not configured.
var ErrDisabled = errors.New("metrics export is disabled")

// Config holds the resolved OpenTelemetry metrics settings read from OTEL_* env vars.
type Config struct {
	Endpoint           string
	Headers            map[string]string
	ServiceName        string
	ResourceAttributes map[string]string
	Interval           time.Duration
}

// Enabled reports whether OTLP metric export is configured.
func (c Config) Enabled() bool {
	return c.Endpoint != ""
}

// Load reads OpenTelemetry metrics configuration from env, mirroring go.laravel.com's tracing env vars.
func Load(env *config.Env) Config {
	headers := make(map[string]string)
	maps.Copy(headers, parseKeyValues(env.String("OTEL_EXPORTER_OTLP_HEADERS", "")))
	maps.Copy(headers, parseKeyValues(env.String("OTEL_EXPORTER_OTLP_METRICS_HEADERS", "")))

	interval := defaultExportInterval
	if ms := env.Int("OTEL_METRIC_EXPORT_INTERVAL", 0); ms > 0 {
		interval = time.Duration(ms) * time.Millisecond
	}

	return Config{
		Endpoint:           resolveEndpoint(env),
		Headers:            headers,
		ServiceName:        env.String("OTEL_SERVICE_NAME", ""),
		ResourceAttributes: parseKeyValues(env.String("OTEL_RESOURCE_ATTRIBUTES", "")),
		Interval:           interval,
	}
}

// Start initializes the OTLP metric exporter, sets the global MeterProvider, and starts Go runtime metrics.
// It returns ErrDisabled when cfg.Enabled() is false.
func Start(ctx context.Context, cfg Config, fallbackServiceName string) (*sdkmetric.MeterProvider, error) {
	if !cfg.Enabled() {
		return nil, ErrDisabled
	}

	opts := []otlpmetrichttp.Option{
		otlpmetrichttp.WithEndpointURL(cfg.Endpoint),
	}
	if len(cfg.Headers) > 0 {
		opts = append(opts, otlpmetrichttp.WithHeaders(cfg.Headers))
	}

	exporter, err := otlpmetrichttp.New(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("create otlp metric exporter: %w", err)
	}

	interval := cfg.Interval
	if interval <= 0 {
		interval = defaultExportInterval
	}

	provider := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(exporter, sdkmetric.WithInterval(interval))),
		sdkmetric.WithResource(buildResource(cfg, fallbackServiceName)),
	)

	err = runtime.Start(runtime.WithMeterProvider(provider))
	if err != nil {
		_ = provider.Shutdown(ctx)

		return nil, fmt.Errorf("start runtime metrics: %w", err)
	}

	otel.SetMeterProvider(provider)

	return provider, nil
}

func resolveEndpoint(env *config.Env) string {
	if env.Bool("OTEL_SDK_DISABLED", false) || strings.EqualFold(env.String("OTEL_METRICS_EXPORTER", "otlp"), "none") {
		return ""
	}

	if endpoint := strings.TrimSpace(env.String("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", "")); endpoint != "" {
		return endpoint
	}

	if base := strings.TrimSpace(env.String("OTEL_EXPORTER_OTLP_ENDPOINT", "")); base != "" {
		return strings.TrimRight(base, "/") + "/v1/metrics"
	}

	return ""
}

func buildResource(cfg Config, fallbackServiceName string) *resource.Resource {
	attrs := make([]attribute.KeyValue, 0, len(cfg.ResourceAttributes)+1)
	for key, val := range cfg.ResourceAttributes {
		attrs = append(attrs, attribute.String(key, val))
	}

	name := cmp.Or(cfg.ServiceName, cfg.ResourceAttributes["service.name"], fallbackServiceName)
	custom := resource.NewSchemaless(append(attrs, attribute.String("service.name", name))...)

	merged, err := resource.Merge(resource.Default(), custom)
	if err != nil {
		return custom
	}

	return merged
}

func parseKeyValues(raw string) map[string]string {
	out := make(map[string]string)

	for pair := range strings.SplitSeq(raw, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}

		key, val, ok := strings.Cut(pair, "=")
		if !ok {
			continue
		}

		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)

		unescaped, err := url.PathUnescape(val)
		if err == nil {
			val = unescaped
		}

		if key != "" {
			out[key] = val
		}
	}

	return out
}
