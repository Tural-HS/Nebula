package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Tural-HS/Nebula/internal/worktime"
)

// Request score (ADR-0128): "Ümumi bal" = weighted on-time share, first
// responses within the norm and quality (resolves not reopened). The weights
// and norms are a workspace setting; below MinScoredResolves resolves there
// is not enough data and the score is empty.

// MinScoredResolves is the fewest resolves in a period that get a score.
const MinScoredResolves = 5

// ScoreSettings are the workspace's weights (percent, summing to 100) and
// first-response norms (working minutes) per kind.
type ScoreSettings struct {
	OnTimeWeight   int `json:"on_time_weight"`
	ResponseWeight int `json:"response_weight"`
	QualityWeight  int `json:"quality_weight"`
	UrgentNormMin  int `json:"urgent_response_min"`
	NormalNormMin  int `json:"normal_response_min"`
}

// DefaultScoreSettings match the migration's defaults.
var DefaultScoreSettings = ScoreSettings{OnTimeWeight: 60, ResponseWeight: 20, QualityWeight: 20, UrgentNormMin: 30, NormalNormMin: 120}

// Validate checks the ranges the database also enforces.
func (s ScoreSettings) Validate() error {
	for _, w := range []struct {
		field string
		v     int
	}{{"on_time_weight", s.OnTimeWeight}, {"response_weight", s.ResponseWeight}, {"quality_weight", s.QualityWeight}} {
		if w.v < 0 || w.v > 100 {
			return invalid(w.field, "must be between 0 and 100")
		}
	}
	if s.OnTimeWeight+s.ResponseWeight+s.QualityWeight != 100 {
		return invalid("on_time_weight", "weights must add up to 100")
	}
	if s.UrgentNormMin < 5 || s.UrgentNormMin > 1440 {
		return invalid("urgent_response_min", "must be between 5 and 1440 minutes")
	}
	if s.NormalNormMin < 5 || s.NormalNormMin > 1440 {
		return invalid("normal_response_min", "must be between 5 and 1440 minutes")
	}
	return nil
}

func (s ScoreSettings) norm(kind string) time.Duration {
	if kind == RequestUrgent {
		return time.Duration(s.UrgentNormMin) * time.Minute
	}
	return time.Duration(s.NormalNormMin) * time.Minute
}

const scoreSettingsCols = `score_on_time_weight, score_response_weight, score_quality_weight, response_norm_urgent_min, response_norm_normal_min`

func scanScoreSettings(row pgx.Row) (ScoreSettings, error) {
	var s ScoreSettings
	err := row.Scan(&s.OnTimeWeight, &s.ResponseWeight, &s.QualityWeight, &s.UrgentNormMin, &s.NormalNormMin)
	return s, err
}

// GetScoreSettings reads the workspace's weights and norms.
func (s *Store) GetScoreSettings(ctx context.Context, wsID uuid.UUID) (ScoreSettings, error) {
	return scanScoreSettings(s.pool.QueryRow(ctx, `SELECT `+scoreSettingsCols+` FROM workspaces WHERE id = $1`, wsID))
}

// SetScoreSettings changes the weights and norms (admin+, checked by the
// route); the change is audited. Scores are computed when read, so past
// periods show the new weights too.
func (s *Store) SetScoreSettings(ctx context.Context, wsID, actorID uuid.UUID, in ScoreSettings) (ScoreSettings, error) {
	if err := in.Validate(); err != nil {
		return ScoreSettings{}, err
	}
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		old, err := scanScoreSettings(tx.QueryRow(ctx, `SELECT `+scoreSettingsCols+` FROM workspaces WHERE id = $1 FOR UPDATE`, wsID))
		if err != nil {
			return err
		}
		if old == in {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE workspaces SET score_on_time_weight = $2, score_response_weight = $3,
			score_quality_weight = $4, response_norm_urgent_min = $5, response_norm_normal_min = $6 WHERE id = $1`,
			wsID, in.OnTimeWeight, in.ResponseWeight, in.QualityWeight, in.UrgentNormMin, in.NormalNormMin); err != nil {
			return err
		}
		return appendEvent(ctx, tx, wsID, actorID, "workspace", wsID, "workspace.request_score_changed", map[string]any{"from": old, "to": in})
	})
	if err != nil {
		return ScoreSettings{}, err
	}
	return in, nil
}

// scoreResponse counts one received request's first response against its
// kind's norm: answered (in the norm or not), or unanswered past the norm
// (a miss). An unanswered request still inside the norm is not measured.
func (row *RequestStatsRow) scoreResponse(r *statReq, c worktime.Clock, set ScoreSettings, now time.Time) {
	norm := set.norm(r.kind)
	if fr := r.firstResponse(); fr != nil {
		row.ResponseMeasured++
		if c.Between(r.created, *fr) <= norm {
			row.ResponseInNorm++
		}
		return
	}
	if c.Between(r.created, now) > norm {
		row.ResponseMeasured++
	}
}

func pct(part, whole int) *float64 {
	if whole == 0 {
		return nil
	}
	v := float64(part) * 100 / float64(whole)
	return &v
}

// score computes the parts and the weighted score. A part with nothing to
// measure (no response measured) drops out and the other weights carry
// the score; below MinScoredResolves there is no score.
func (row *RequestStatsRow) score(set ScoreSettings) {
	row.ResponsePct = pct(row.ResponseInNorm, row.ResponseMeasured)
	row.QualityPct = pct(row.Resolved-row.Reopened, row.Resolved)
	if row.Resolved < MinScoredResolves || row.OnTimePct == nil {
		return
	}
	sum, weights := float64(set.OnTimeWeight)**row.OnTimePct+float64(set.QualityWeight)**row.QualityPct, set.OnTimeWeight+set.QualityWeight
	if row.ResponsePct != nil {
		sum += float64(set.ResponseWeight) * *row.ResponsePct
		weights += set.ResponseWeight
	}
	if weights == 0 {
		return
	}
	v := sum / float64(weights)
	row.Score = &v
}
