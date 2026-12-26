package metrics

import (
	"context"
	"fmt"
	"log/slog"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"go.laravel.com/model"

	"app/models"
)

const notificationsMeterScope = "gitaway/notifications"

// RegisterUnreadGauge registers the gitaway.notifications.unread observable gauge.
// Implemented as part of PLAN-0007.
//
//nolint:ireturn // matches OTEL Registration interface
func RegisterUnreadGauge(
	provider metric.MeterProvider,
) (metric.Registration, error) {
	meter := provider.Meter(notificationsMeterScope)

	gauge, err := meter.Int64ObservableGauge(
		"gitaway.notifications.unread",
		metric.WithDescription("Total number of visible unread notifications."),
		metric.WithUnit("{notification}"),
	)
	if err != nil {
		return nil, fmt.Errorf("create unread gauge: %w", err)
	}

	reg, regErr := meter.RegisterCallback(func(ctx context.Context, observer metric.Observer) error {
		count, countErr := model.Query[models.Notification]().Scope(models.Visible).Count(ctx)
		if countErr != nil {
			slog.WarnContext(ctx, "failed to count visible notifications for unread gauge metric", "error", countErr)

			return nil
		}

		observer.ObserveInt64(gauge, int64(count))

		return nil
	}, gauge)
	if regErr != nil {
		return nil, fmt.Errorf("register unread gauge callback: %w", regErr)
	}

	return reg, nil
}

// Sync records OpenTelemetry metrics for sync notification outcomes.
// Implemented as part of PLAN-0007.
type Sync struct {
	counts metric.Int64Counter
}

// NewSync creates a new Sync metrics reporter.
// Implemented as part of PLAN-0007.
func NewSync(provider metric.MeterProvider) (Sync, error) {
	meter := provider.Meter(notificationsMeterScope)

	counts, err := meter.Int64Counter(
		"gitaway.sync.notifications.count",
		metric.WithDescription("Number of notifications processed by sync operations by outcome."),
		metric.WithUnit("{notification}"),
	)
	if err != nil {
		return Sync{}, fmt.Errorf("create sync notification counter: %w", err)
	}

	return Sync{
		counts: counts,
	}, nil
}

// Record records counts for each non-zero outcome in details.
// Implemented as part of PLAN-0007.
func (s Sync) Record(ctx context.Context, details models.NotificationSyncDetails) {
	recordOutcome(ctx, s.counts, "imported", len(details.Imported))
	recordOutcome(ctx, s.counts, "updated", len(details.Updated))
	recordOutcome(ctx, s.counts, "removed", len(details.Removed))
	recordOutcome(ctx, s.counts, "dismissed", len(details.Dismissed))
	recordOutcome(ctx, s.counts, "marked_done", len(details.MarkedDone))
}

func recordOutcome(ctx context.Context, counter metric.Int64Counter, outcome string, count int) {
	if count <= 0 {
		return
	}

	counter.Add(ctx, int64(count), metric.WithAttributes(attribute.String("outcome", outcome)))
}

// PullRequests records OpenTelemetry metrics for pull request actions performed
// from Gitaway.
type PullRequests struct {
	merged metric.Int64Counter
}

// NewPullRequests creates a PullRequests metrics reporter backed by provider.
func NewPullRequests(provider metric.MeterProvider) (PullRequests, error) {
	meter := provider.Meter(notificationsMeterScope)

	merged, err := meter.Int64Counter(
		"gitaway.pull_requests.merged",
		metric.WithDescription("Total number of pull requests merged from Gitaway."),
		metric.WithUnit("{pull_request}"),
	)
	if err != nil {
		return PullRequests{}, fmt.Errorf("create merged pull requests counter: %w", err)
	}

	return PullRequests{
		merged: merged,
	}, nil
}

// RecordMerged increments the merged pull requests counter by one.
func (p PullRequests) RecordMerged(ctx context.Context) {
	p.merged.Add(ctx, 1)
}
