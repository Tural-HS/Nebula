package engine

import (
	"context"
	"time"
)

// overdueBatch bounds one scan; a backlog is worked off over several ticks.
const (
	overdueBatch    = 500
	recurrenceBatch = 200 // rules per tick; each creates its due items
	formulaBatches  = 20  // formula recompute batches (of 500 items) per tick
)

// Tick runs the time-based scans (ADR-0009). The worker calls it every minute
// on every replica; the store makes each event idempotent, so concurrent runs
// are safe. Errors are logged and retried on the next tick.
func (e *Engine) Tick(ctx context.Context) {
	e.purgeBlobs(ctx)
	e.purgeDeletions(ctx)
	// Monthly closes last, on their own budget: one close can take seconds
	// and must neither starve the digests nor be cut by the scans' 30 s.
	defer e.closeMonths(ctx)
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for range 10 { // up to 10 batches per tick, then let jobs run
		n, err := e.Store.EmitOverdue(ctx, overdueBatch)
		if err != nil {
			if ctx.Err() == nil {
				e.Logger.Error("overdue scan", "error", err)
			}
			return
		}
		if n > 0 {
			e.Logger.Info("items became overdue", "count", n)
		}
		if n < overdueBatch {
			break
		}
	}
	// Late past the grace (ADR-0120), after the overdue scan of this tick.
	for range 10 {
		n, err := e.Store.EmitLate(ctx, overdueBatch)
		if err != nil {
			if ctx.Err() == nil {
				e.Logger.Error("late scan", "error", err)
			}
			return
		}
		if n > 0 {
			e.Logger.Info("items became late past the grace", "count", n)
		}
		if n < overdueBatch {
			break
		}
	}
	// Member request deadlines (ADR-0126): "near" and "overdue" to the recipient.
	if n, err := e.Store.EmitMemberRequestDeadlines(ctx, overdueBatch); err != nil {
		if ctx.Err() == nil {
			e.Logger.Error("member request deadlines", "error", err)
		}
	} else if n > 0 {
		e.Logger.Info("member request deadline notices", "count", n)
	}
	// Recurring items first: a new item due today should be in today's digest.
	if n, err := e.Store.EmitRecurrences(ctx, recurrenceBatch); err != nil {
		if ctx.Err() == nil {
			e.Logger.Error("recurring items", "error", err)
		}
	} else if n > 0 {
		e.Logger.Info("recurring items created", "count", n)
	}
	// Next periods ahead of the current one's end (ADR-0143).
	if n, err := e.Store.AdvancePeriods(ctx); err != nil {
		if ctx.Err() == nil {
			e.Logger.Error("period advance", "error", err)
		}
	} else if n > 0 {
		e.Logger.Info("next periods started", "count", n)
	}
	e.recomputeFormulas(ctx)
	// Approval deadlines (ADR-0034): one approval.overdue per request.
	if n, err := e.Store.EmitApprovalOverdue(ctx, overdueBatch); err != nil {
		if ctx.Err() == nil {
			e.Logger.Error("approval deadlines", "error", err)
		}
	} else if n > 0 {
		e.Logger.Info("approval requests became overdue", "count", n)
	}
	e.slaTick(ctx)
	// Yearly date reminders (ADR-0054), e.g. customers' birthdays.
	if n, err := e.Store.EmitDateReminders(ctx); err != nil {
		if ctx.Err() == nil {
			e.Logger.Error("date reminders", "error", err)
		}
	} else if n > 0 {
		e.Logger.Info("date reminders emitted", "count", n)
	}
	// Renewals marked Done get their next period's item (ADR-0073), before
	// the reminders, so a renewal is not announced again.
	if n, err := e.Store.RenewDoneItems(ctx); err != nil {
		if ctx.Err() == nil {
			e.Logger.Error("renewals", "error", err)
		}
	} else if n > 0 {
		e.Logger.Info("items renewed", "count", n)
	}
	// Dates announced ahead of time (ADR-0069), e.g. KASKO end dates.
	if n, err := e.Store.EmitDateDueReminders(ctx); err != nil {
		if ctx.Err() == nil {
			e.Logger.Error("date due reminders", "error", err)
		}
	} else if n > 0 {
		e.Logger.Info("date due reminders emitted", "count", n)
	}
	// Unticked boolean fields, every day until ticked (ADR-0133).
	if n, err := e.Store.EmitFlagReminders(ctx); err != nil {
		if ctx.Err() == nil {
			e.Logger.Error("flag reminders", "error", err)
		}
	} else if n > 0 {
		e.Logger.Info("flag reminders emitted", "count", n)
	}
	// One combined notification mail a day (ADR-0081).
	if n, err := e.Store.FlushMailDigests(ctx); err != nil {
		if ctx.Err() == nil {
			e.Logger.Error("mail digest", "error", err)
		}
	} else if n > 0 {
		e.Logger.Info("daily notification mail queued", "workspaces", n)
	}
	// Payment due dates of monthly cycles (ADR-0055): fills missing due
	// dates and rolls paid late items. Before the digest, so it lists them.
	if n, err := e.Store.EmitCycleDueDates(ctx, time.Now()); err != nil {
		if ctx.Err() == nil {
			e.Logger.Error("cycle due dates", "error", err)
		}
	} else if n > 0 {
		e.Logger.Info("cycle due dates set", "count", n)
	}
	n, err := e.Store.EmitOverdueDigests(ctx)
	if err != nil {
		if ctx.Err() == nil {
			e.Logger.Error("overdue digests", "error", err)
		}
		return
	}
	if n > 0 {
		e.Logger.Info("overdue digests emitted", "count", n)
	}
}

// cycleBudget bounds the monthly closes of one tick (ADR-0051); a close is
// at most store.maxCycleItems edits, about 15 s.
const cycleBudget = 2 * time.Minute

// closeMonths runs the due monthly closes (ADR-0051). A project that fails
// is recorded on its cycle and the others still run.
func (e *Engine) closeMonths(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, cycleBudget)
	defer cancel()
	n, err := e.Store.EmitCycles(ctx)
	if err != nil && parent.Err() == nil {
		e.Logger.Error("monthly close", "error", err)
	}
	if n > 0 {
		e.Logger.Info("months closed", "count", n)
	}
}

// recomputeFormulas refreshes stored formula values (ADR-0030): first the
// daily pass of formulas that use today(), then up to formulaBatches
// batches of pending passes, so one large workspace cannot starve the tick.
func (e *Engine) recomputeFormulas(ctx context.Context) {
	if n, err := e.Store.ScheduleVolatileFormulas(ctx); err != nil {
		if ctx.Err() == nil {
			e.Logger.Error("schedule formula recompute", "error", err)
		}
		return
	} else if n > 0 {
		e.Logger.Info("daily formula recompute scheduled", "workspaces", n)
	}
	for range formulaBatches {
		n, err := e.Store.RecomputeFormulas(ctx)
		if err != nil {
			if ctx.Err() == nil {
				e.Logger.Error("formula recompute", "error", err)
			}
			return
		}
		if n == 0 {
			return
		}
	}
}

// slaTick recomputes stale SLA dues, then emits the at-risk and breach
// reminders (ADR-0045).
func (e *Engine) slaTick(ctx context.Context) {
	for range 5 {
		n, err := e.Store.RecomputeSLA(ctx, overdueBatch)
		if err != nil {
			if ctx.Err() == nil {
				e.Logger.Error("sla recompute", "error", err)
			}
			return
		}
		if n < overdueBatch {
			break
		}
	}
	if n, err := e.Store.EmitSLA(ctx, overdueBatch); err != nil {
		if ctx.Err() == nil {
			e.Logger.Error("sla reminders", "error", err)
		}
	} else if n > 0 {
		e.Logger.Info("sla reminders emitted", "count", n)
	}
}
