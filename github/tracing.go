package github

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"go.laravel.com/tracing"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
)

// tracingTransport records each outgoing request as a span of the request's
// trace and sends a traceparent header, like go.laravel.com/httpclient does.
type tracingTransport struct {
	next http.RoundTripper
}

func (t tracingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx, span := tracing.Start(req.Context(), req.Method,
		attribute.String("http.request.method", req.Method),
		attribute.String("url.full", redactedURL(req.URL)),
		attribute.String("server.address", req.URL.Hostname()),
	)
	defer span.End()

	req = req.Clone(ctx)
	propagation.TraceContext{}.Inject(ctx, propagation.HeaderCarrier(req.Header))

	res, err := t.next.RoundTrip(req)
	if err != nil {
		span.SetStatus(codes.Error, "request failed")

		return nil, fmt.Errorf("github: %s %s: %w", req.Method, redactedURL(req.URL), err)
	}

	span.SetAttributes(attribute.Int("http.response.status_code", res.StatusCode))

	if res.StatusCode >= http.StatusBadRequest {
		span.SetStatus(codes.Error, "HTTP "+strconv.Itoa(res.StatusCode))
	}

	return res, nil
}

func redactedURL(u *url.URL) string {
	redacted := *u
	redacted.User, redacted.Fragment, redacted.RawFragment = nil, "", ""

	params := strings.Split(redacted.RawQuery, "&")
	for i, param := range params {
		if name, _, ok := strings.Cut(param, "="); ok {
			params[i] = name + "=REDACTED"
		}
	}

	redacted.RawQuery = strings.Join(params, "&")

	return redacted.String()
}
