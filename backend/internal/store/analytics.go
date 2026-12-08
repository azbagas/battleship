package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// ErrInvalidFilter indicates an unsupported analytics range or mode filter parameter.
var ErrInvalidFilter = errors.New("invalid analytics filter")

const (
	Range24h = "24h"
	Range7d  = "7d"
	Range30d = "30d"
	RangeAll = "all"

	ModeAll = "all"
	ModePvP = "pvp"
	ModeAI  = "ai"

	GranularityHour = "hour"
	GranularityDay  = "day"
)

var canonicalEndReasons = []string{
	"all_sunk",
	"forfeit",
	"disconnect_timeout",
	"abandoned",
}

// AnalyticsFilter scopes analytics and match list queries by time window and game mode.
type AnalyticsFilter struct {
	Range string
	Mode  string
	Now   time.Time
}

// ParseAnalyticsFilter validates raw query parameters and returns a normalized AnalyticsFilter.
func ParseAnalyticsFilter(rangeParam, modeParam string) (AnalyticsFilter, error) {
	r := strings.ToLower(strings.TrimSpace(rangeParam))
	if r == "" {
		r = Range7d
	}
	switch r {
	case Range24h, Range7d, Range30d, RangeAll:
	default:
		return AnalyticsFilter{}, fmt.Errorf("%w: unsupported range %q", ErrInvalidFilter, rangeParam)
	}

	m := strings.ToLower(strings.TrimSpace(modeParam))
	if m == "" {
		m = ModeAll
	}
	switch m {
	case ModeAll, ModePvP, ModeAI:
	default:
		return AnalyticsFilter{}, fmt.Errorf("%w: unsupported mode %q", ErrInvalidFilter, modeParam)
	}

	return AnalyticsFilter{
		Range: r,
		Mode:  m,
		Now:   time.Now().UTC(),
	}, nil
}

// AnalyticsSummary holds aggregate KPI values across filtered completed matches.
type AnalyticsSummary struct {
	TotalGames     int     `json:"totalGames"`
	PvPGames       int     `json:"pvpGames"`
	AIGames        int     `json:"aiGames"`
	CompletedGames int     `json:"completedGames"`
	CompletionRate float64 `json:"completionRate"`
	AvgDurationSec float64 `json:"avgDurationSec"`
	AvgShots       float64 `json:"avgShots"`
}

// TimelineBucket represents match volume for a single hour or day bucket in UTC.
type TimelineBucket struct {
	Bucket string `json:"bucket"`
	PvP    int    `json:"pvp"`
	AI     int    `json:"ai"`
	Total  int    `json:"total"`
}

// EndReasonCount summarizes match count and percentage for an end reason.
type EndReasonCount struct {
	Reason     string  `json:"reason"`
	Count      int     `json:"count"`
	Percentage float64 `json:"percentage"`
}

// AnalyticsReport is the complete analytics payload returned by GetAnalytics.
type AnalyticsReport struct {
	Range       string           `json:"range"`
	Mode        string           `json:"mode"`
	Granularity string           `json:"granularity"`
	Summary     AnalyticsSummary `json:"summary"`
	Timeline    []TimelineBucket `json:"timeline"`
	EndReasons  []EndReasonCount `json:"endReasons"`
}

// GameSummary captures completed match metadata without the large shot_log JSON payload.
type GameSummary struct {
	ID          string    `json:"id"`
	StartedAt   time.Time `json:"startedAt"`
	EndedAt     time.Time `json:"endedAt"`
	DurationSec int64     `json:"durationSec"`
	Player1Name string    `json:"player1Name"`
	Player2Name string    `json:"player2Name"`
	WinnerSlot  *int      `json:"winnerSlot,omitempty"`
	EndReason   string    `json:"endReason"`
	TotalShots  int       `json:"totalShots"`
	IsAI        bool      `json:"isAi"`
}

// GameListPage contains a paginated slice of recent completed matches.
type GameListPage struct {
	Games      []GameSummary `json:"games"`
	Total      int           `json:"total"`
	Page       int           `json:"page"`
	PageSize   int           `json:"pageSize"`
	TotalPages int           `json:"totalPages"`
}

func (f AnalyticsFilter) effectiveNow() time.Time {
	if f.Now.IsZero() {
		return time.Now().UTC()
	}
	return f.Now.UTC()
}

func (f AnalyticsFilter) cutoff(now time.Time) (time.Time, bool) {
	// Truncate to whole seconds so SQL string comparisons on normalized timestamps
	// match GetAnalytics and ListGames identically.
	base := now.UTC().Truncate(time.Second)
	switch f.Range {
	case Range24h:
		return base.Add(-24 * time.Hour), true
	case Range7d:
		return base.AddDate(0, 0, -7), true
	case Range30d:
		return base.AddDate(0, 0, -30), true
	default:
		return time.Time{}, false
	}
}

func buildWhereClause(filter AnalyticsFilter, now time.Time) (string, []any) {
	var conditions []string
	var args []any

	if cutoff, hasCutoff := filter.cutoff(now); hasCutoff {
		conditions = append(conditions, `replace(substr(ended_at, 1, 19), 'T', ' ') >= ?`)
		args = append(args, cutoff.Format("2006-01-02 15:04:05"))
	}

	switch filter.Mode {
	case ModePvP:
		conditions = append(conditions, `is_ai = 0`)
	case ModeAI:
		conditions = append(conditions, `is_ai = 1`)
	}

	if len(conditions) == 0 {
		return "", nil
	}
	return "WHERE " + strings.Join(conditions, " AND "), args
}

// GetAnalytics computes aggregate KPIs, timeline series, and end-reason breakdowns from SQLite.
func (s *SQLiteStore) GetAnalytics(ctx context.Context, filter AnalyticsFilter) (*AnalyticsReport, error) {
	normalized, err := ParseAnalyticsFilter(filter.Range, filter.Mode)
	if err != nil {
		return nil, err
	}
	now := filter.effectiveNow()
	normalized.Now = now

	whereSQL, args := buildWhereClause(normalized, now)
	query := fmt.Sprintf(`
		SELECT started_at, ended_at, end_reason, total_shots, is_ai
		FROM games
		%s;
	`, whereSQL)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query analytics games: %w", err)
	}
	defer func() { _ = rows.Close() }()

	granularity := GranularityDay
	if normalized.Range == Range24h {
		granularity = GranularityHour
	}

	var (
		summary      AnalyticsSummary
		totalDurSec  float64
		totalShots   int64
		reasonCounts = make(map[string]int)
		bucketMap    = make(map[string]*TimelineBucket)
		minDay       time.Time
		maxDay       time.Time
	)

	for rows.Next() {
		var (
			startedAt time.Time
			endedAt   time.Time
			endReason string
			shots     int
			isAIInt   int
		)
		if err := rows.Scan(&startedAt, &endedAt, &endReason, &shots, &isAIInt); err != nil {
			return nil, fmt.Errorf("scan analytics row: %w", err)
		}

		startedUTC := startedAt.UTC()
		endedUTC := endedAt.UTC()
		isAI := isAIInt != 0

		summary.TotalGames++
		if isAI {
			summary.AIGames++
		} else {
			summary.PvPGames++
		}
		if endReason == "all_sunk" {
			summary.CompletedGames++
		}
		reasonCounts[endReason]++

		dur := endedUTC.Sub(startedUTC).Seconds()
		if dur < 0 {
			dur = 0
		}
		totalDurSec += dur
		totalShots += int64(shots)

		var bucketKey string
		if granularity == GranularityHour {
			bucketKey = endedUTC.Truncate(time.Hour).Format("2006-01-02T15:04:05Z")
		} else {
			day := time.Date(endedUTC.Year(), endedUTC.Month(), endedUTC.Day(), 0, 0, 0, 0, time.UTC)
			bucketKey = day.Format("2006-01-02")
			if minDay.IsZero() || day.Before(minDay) {
				minDay = day
			}
			if maxDay.IsZero() || day.After(maxDay) {
				maxDay = day
			}
		}

		bucket, ok := bucketMap[bucketKey]
		if !ok {
			bucket = &TimelineBucket{Bucket: bucketKey}
			bucketMap[bucketKey] = bucket
		}
		if isAI {
			bucket.AI++
		} else {
			bucket.PvP++
		}
		bucket.Total++
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate analytics rows: %w", err)
	}

	if summary.TotalGames > 0 {
		total := float64(summary.TotalGames)
		summary.CompletionRate = roundOneDecimal((float64(summary.CompletedGames) / total) * 100.0)
		summary.AvgDurationSec = roundOneDecimal(totalDurSec / total)
		summary.AvgShots = roundOneDecimal(float64(totalShots) / total)
	}

	timeline := buildTimeline(normalized, now, granularity, bucketMap, minDay, maxDay)
	endReasons := buildEndReasonCounts(summary.TotalGames, reasonCounts)

	return &AnalyticsReport{
		Range:       normalized.Range,
		Mode:        normalized.Mode,
		Granularity: granularity,
		Summary:     summary,
		Timeline:    timeline,
		EndReasons:  endReasons,
	}, nil
}

func buildTimeline(
	filter AnalyticsFilter,
	now time.Time,
	granularity string,
	bucketMap map[string]*TimelineBucket,
	minDay time.Time,
	maxDay time.Time,
) []TimelineBucket {
	timeline := make([]TimelineBucket, 0)

	if granularity == GranularityHour {
		cutoff, _ := filter.cutoff(now)
		startHour := cutoff.UTC().Truncate(time.Hour)
		endHour := now.UTC().Truncate(time.Hour)
		for cursor := startHour; !cursor.After(endHour); cursor = cursor.Add(time.Hour) {
			key := cursor.Format("2006-01-02T15:04:05Z")
			if existing, ok := bucketMap[key]; ok {
				timeline = append(timeline, *existing)
			} else {
				timeline = append(timeline, TimelineBucket{Bucket: key})
			}
		}
		return timeline
	}

	var startDay, endDay time.Time
	if cutoff, hasCutoff := filter.cutoff(now); hasCutoff {
		startDay = time.Date(cutoff.Year(), cutoff.Month(), cutoff.Day(), 0, 0, 0, 0, time.UTC)
		endDay = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	} else {
		if minDay.IsZero() {
			return timeline
		}
		startDay = minDay
		endDay = maxDay
		// Guard against unbounded multi-year gaps on "all" range by capping contiguous zero-fill at 180 days.
		if endDay.Sub(startDay) > 180*24*time.Hour {
			keys := make([]string, 0, len(bucketMap))
			for k := range bucketMap {
				keys = append(keys, k)
			}
			sortStrings(keys)
			for _, k := range keys {
				timeline = append(timeline, *bucketMap[k])
			}
			return timeline
		}
	}

	for cursor := startDay; !cursor.After(endDay); cursor = cursor.AddDate(0, 0, 1) {
		key := cursor.Format("2006-01-02")
		if existing, ok := bucketMap[key]; ok {
			timeline = append(timeline, *existing)
		} else {
			timeline = append(timeline, TimelineBucket{Bucket: key})
		}
	}
	return timeline
}

func buildEndReasonCounts(totalGames int, counts map[string]int) []EndReasonCount {
	result := make([]EndReasonCount, 0, len(canonicalEndReasons))
	seen := make(map[string]struct{}, len(canonicalEndReasons))
	for _, reason := range canonicalEndReasons {
		seen[reason] = struct{}{}
		c := counts[reason]
		pct := 0.0
		if totalGames > 0 {
			pct = roundOneDecimal((float64(c) / float64(totalGames)) * 100.0)
		}
		result = append(result, EndReasonCount{
			Reason:     reason,
			Count:      c,
			Percentage: pct,
		})
	}

	var extraReasons []string
	for reason := range counts {
		if _, ok := seen[reason]; !ok {
			extraReasons = append(extraReasons, reason)
		}
	}
	sortStrings(extraReasons)
	for _, reason := range extraReasons {
		c := counts[reason]
		pct := 0.0
		if totalGames > 0 {
			pct = roundOneDecimal((float64(c) / float64(totalGames)) * 100.0)
		}
		result = append(result, EndReasonCount{
			Reason:     reason,
			Count:      c,
			Percentage: pct,
		})
	}

	return result
}

// ListGames returns a paginated list of completed matches ordered newest-first.
func (s *SQLiteStore) ListGames(ctx context.Context, filter AnalyticsFilter, page, pageSize int) (*GameListPage, error) {
	normalized, err := ParseAnalyticsFilter(filter.Range, filter.Mode)
	if err != nil {
		return nil, err
	}
	now := filter.effectiveNow()
	normalized.Now = now

	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 10
	}
	if pageSize > 100 {
		pageSize = 100
	}

	whereSQL, args := buildWhereClause(normalized, now)

	countQuery := fmt.Sprintf(`SELECT COUNT(*) FROM games %s;`, whereSQL)
	var total int
	if err := s.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, fmt.Errorf("count filtered games: %w", err)
	}

	totalPages := 0
	if total > 0 {
		totalPages = (total + pageSize - 1) / pageSize
	}

	offset := (page - 1) * pageSize
	listQuery := fmt.Sprintf(`
		SELECT id, started_at, ended_at, player1_name, player2_name, winner_slot, end_reason, total_shots, is_ai
		FROM games
		%s
		ORDER BY replace(substr(ended_at, 1, 19), 'T', ' ') DESC, ended_at DESC, id DESC
		LIMIT ? OFFSET ?;
	`, whereSQL)

	listArgs := make([]any, 0, len(args)+2)
	listArgs = append(listArgs, args...)
	listArgs = append(listArgs, pageSize, offset)

	rows, err := s.db.QueryContext(ctx, listQuery, listArgs...)
	if err != nil {
		return nil, fmt.Errorf("query games page: %w", err)
	}
	defer func() { _ = rows.Close() }()

	games := make([]GameSummary, 0)
	for rows.Next() {
		var (
			g          GameSummary
			startedAt  time.Time
			endedAt    time.Time
			winnerSlot sql.NullInt64
			isAIInt    int
		)
		if err := rows.Scan(
			&g.ID,
			&startedAt,
			&endedAt,
			&g.Player1Name,
			&g.Player2Name,
			&winnerSlot,
			&g.EndReason,
			&g.TotalShots,
			&isAIInt,
		); err != nil {
			return nil, fmt.Errorf("scan game summary: %w", err)
		}

		g.StartedAt = startedAt.UTC()
		g.EndedAt = endedAt.UTC()
		dur := int64(math.Round(g.EndedAt.Sub(g.StartedAt).Seconds()))
		if dur < 0 {
			dur = 0
		}
		g.DurationSec = dur
		g.IsAI = isAIInt != 0
		if winnerSlot.Valid {
			ws := int(winnerSlot.Int64)
			g.WinnerSlot = &ws
		}
		games = append(games, g)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate games page: %w", err)
	}

	return &GameListPage{
		Games:      games,
		Total:      total,
		Page:       page,
		PageSize:   pageSize,
		TotalPages: totalPages,
	}, nil
}

func roundOneDecimal(val float64) float64 {
	return math.Round(val*10) / 10
}

func sortStrings(items []string) {
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && items[j] < items[j-1]; j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
}
