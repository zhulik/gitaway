package workflows

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel" // PLAN-0007

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/workflow"

	"app/actions"
	"app/github"
	"app/jobs"
	"app/metrics" // PLAN-0007
	"app/models"
	"app/services"
)

const (
	fullSyncEvery = 30 * time.Minute
	syncTimeout   = 50 * time.Second
)

// SyncNotifications pulls unread GitHub notifications into PostgreSQL as a
// durable workflow. Refactored from jobs.SyncNotifications as part of PLAN-0006.
type SyncNotifications struct {
	Refresh bool `json:"refresh"`
}

// WorkflowName returns the stable workflow name stored with each run.
func (SyncNotifications) WorkflowName() string {
	return "notifications.sync"
}

// WorkflowOptions routes notification sync advances to the workflows queue.
func (SyncNotifications) WorkflowOptions() workflow.Options {
	return workflow.Options{
		Queue: "workflows",
	}
}

type syncState struct {
	Details       models.NotificationSyncDetails `json:"details"`
	RecordID      int64                          `json:"recordId"`
	Full          bool                           `json:"full"`
	ScheduledFull bool                           `json:"scheduledFull"`
	Skipped       bool                           `json:"skipped"`
	Swept         bool                           `json:"swept"`
	Changed       bool                           `json:"changed"`
	Dismissed     bool                           `json:"dismissed"`
	Triaged       bool                           `json:"triaged"`
}

// Handle runs the notification sync across cohesive single-try steps.
// Refactored as part of PLAN-0006.
func (s SyncNotifications) Handle(run *workflow.Run) error {
	state, err := s.stepStart(run)
	if err != nil {
		return err
	}

	if state.Skipped {
		return nil
	}

	syncErr := s.runBody(run, &state)
	if syncErr != nil {
		_ = s.runMarkDoneAndFinish(run, &state, syncErr)

		return syncErr
	}

	err = s.stepMarkDone(run, &state)
	if err != nil {
		_ = s.runFinish(run, &state, err)

		return err
	}

	return s.runFinish(run, &state, nil)
}

func (s SyncNotifications) runBody(run *workflow.Run, state *syncState) error {
	err := s.runSyncStep(run, state, "pull", pullNotifications)
	if err != nil {
		return err
	}

	s.stepViewer(run)

	err = s.runSyncStep(run, state, "triage", triageNotifications)
	if err != nil {
		return err
	}

	if state.ScheduledFull || state.Details.Worked() || state.Triaged {
		return s.runSyncStep(run, state, "cleanup", runCleanup)
	}

	return nil
}

func (s SyncNotifications) stepStart(run *workflow.Run) (syncState, error) {
	state, err := run.Step("start", func(ctx context.Context) (syncState, error) {
		record, err := jobs.StartSync(ctx, s.Refresh)
		if err != nil {
			return syncState{}, fmt.Errorf("start sync: %w", err)
		}

		state := syncState{
			RecordID: record.ID,
			Full:     record.Full,
			Details:  models.EmptySyncDetails(),
		}

		if !s.Refresh {
			skip, skipErr := jobs.RecentSyncFinished(ctx)
			if skipErr != nil {
				return state, fmt.Errorf("check recent sync: %w", skipErr)
			}

			if skip {
				state.Skipped = true
				_ = jobs.DiscardSync(ctx, record)

				return state, nil
			}
		}

		full, scheduledFull, err := s.shouldSweep(ctx)
		if err != nil {
			return state, err
		}

		state.ScheduledFull = scheduledFull

		if full && !record.Full {
			record.Full = true
			state.Full = true
			_ = jobs.SaveSync(ctx, record)
		}

		return state, nil
	}, syncStepOptions()...)
	if err != nil {
		return syncState{}, fmt.Errorf("start step: %w", err)
	}

	return state, nil
}

func (SyncNotifications) stepViewer(run *workflow.Run) {
	_ = run.Do("viewer", func(ctx context.Context) error {
		_, err := actions.Viewer(ctx)
		if err != nil {
			slog.WarnContext(ctx, "Looking up the GitHub user failed", "error", err)
		}

		return nil
	}, syncStepOptions()...)
}

func (s SyncNotifications) stepMarkDone(run *workflow.Run, state *syncState) error {
	return s.runSyncStep(run, state, "mark_done", markDismissedDone)
}

func (s SyncNotifications) runMarkDoneAndFinish(run *workflow.Run, state *syncState, originalErr error) error {
	_ = s.stepMarkDone(run, state)

	return s.runFinish(run, state, originalErr)
}

func (SyncNotifications) runFinish(run *workflow.Run, state *syncState, originalErr error) error {
	recordID := state.RecordID
	current := *state

	err := run.Do("finish", func(ctx context.Context) error {
		record, err := model.Find[models.NotificationSync](ctx, recordID)
		if err != nil {
			return fmt.Errorf("load notification sync %d: %w", recordID, err)
		}

		syncMetrics, err := metrics.NewSync(otel.GetMeterProvider()) // PLAN-0007
		if err != nil {
			slog.WarnContext(ctx, "failed to create sync metrics", "error", err) // PLAN-0007
		} else {
			syncMetrics.Record(ctx, current.Details) // PLAN-0007
		}

		if originalErr != nil {
			_ = jobs.FinishSync(ctx, &record, models.SyncFailed, jobs.ShortError(originalErr))

			return nil //nolint:nilerr // originalErr is returned by Handle after recording the failure
		}

		_ = announce(ctx, current)

		if !current.Changed && !current.Details.Worked() && !current.Full {
			_ = jobs.DiscardSync(ctx, &record)

			return nil
		}

		_ = jobs.FinishSync(ctx, &record, models.SyncSucceeded, "")

		return nil
	}, syncStepOptions()...)
	if err != nil {
		return fmt.Errorf("finish step: %w", err)
	}

	return nil
}

func (SyncNotifications) runSyncStep(
	run *workflow.Run,
	state *syncState,
	name string,
	work func(ctx context.Context, gh *github.Client, state *syncState) error,
) error {
	recordID := state.RecordID
	current := *state

	next, err := run.Step(name, func(ctx context.Context) (syncState, error) {
		record, err := model.Find[models.NotificationSync](ctx, recordID)
		if err != nil {
			return current, fmt.Errorf("load notification sync %d: %w", recordID, err)
		}

		updated := current

		workErr := work(ctx, services.From(ctx).GitHub, &updated)
		if updated.Swept {
			updated.Full = true
		}

		if updated.Changed || updated.Swept {
			_ = persistProgress(ctx, &record, updated)
		}

		return updated, workErr
	}, syncStepOptions()...)
	if err != nil {
		return fmt.Errorf("%s step: %w", name, err)
	}

	*state = next

	return nil
}

func (s SyncNotifications) shouldSweep(ctx context.Context) (bool, bool, error) {
	if s.Refresh {
		return true, false, nil
	}

	last, err := jobs.LastFullSync(ctx)
	if db.IsNotFound(err) {
		return true, true, nil
	}

	if err != nil {
		return false, false, fmt.Errorf("load last full sync: %w", err)
	}

	at := last.StartedAt
	if last.FinishedAt != nil {
		at = *last.FinishedAt
	}

	if !date.Now(ctx).Before(at.Add(fullSyncEvery)) {
		return true, true, nil
	}

	return false, false, nil
}

func syncStepOptions() []workflow.StepOption {
	return []workflow.StepOption{
		workflow.Tries(1),
		workflow.Timeout(syncTimeout),
	}
}
