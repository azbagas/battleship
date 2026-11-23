package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func newTestAnalyticsStore(t *testing.T) *SQLiteStore {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "analytics_test.db")
	s, err := New(dbPath)
	if err != nil {
		t.Fatalf("failed to create sqlite store: %v", err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("failed to close store: %v", err)
		}
	})
	return s
}

func seedAnalyticsGames(t *testing.T, s *SQLiteStore, now time.Time) {
	t.Helper()
	ctx := context.Background()
	slot1 := 1
	slot2 := 2

	records := []*GameRecord{
		{
			ID:          "g-2h-pvp-sunk",
			StartedAt:   now.Add(-2*time.Hour - 5*time.Minute),
			EndedAt:     now.Add(-2 * time.Hour),
			Player1Name: "Alice",
			Player2Name: "Bob",
			WinnerSlot:  &slot1,
			EndReason:   "all_sunk",
			TotalShots:  40,
			ShotLog:     "[]",
			IsAI:        false,
		},
		{
			ID:          "g-10h-ai-forfeit",
			StartedAt:   now.Add(-10*time.Hour - 2*time.Minute),
			EndedAt:     now.Add(-10 * time.Hour),
			Player1Name: "Charlie",
			Player2Name: "AI Opponent",
			WinnerSlot:  &slot2,
			EndReason:   "forfeit",
			TotalShots:  16,
			ShotLog:     "[]",
			IsAI:        true,
		},
		{
			ID:          "g-3d-pvp-timeout",
			StartedAt:   now.AddDate(0, 0, -3).Add(-3 * time.Minute),
			EndedAt:     now.AddDate(0, 0, -3),
			Player1Name: "Dana",
			Player2Name: "Eli",
			WinnerSlot:  &slot1,
			EndReason:   "disconnect_timeout",
			TotalShots:  24,
			ShotLog:     "[]",
			IsAI:        false,
		},
		{
			ID:          "g-15d-ai-sunk",
			StartedAt:   now.AddDate(0, 0, -15).Add(-4 * time.Minute),
			EndedAt:     now.AddDate(0, 0, -15),
			Player1Name: "Frank",
			Player2Name: "AI Opponent",
			WinnerSlot:  &slot1,
			EndReason:   "all_sunk",
			TotalShots:  50,
			ShotLog:     "[]",
			IsAI:        true,
		},
		{
			ID:          "g-45d-pvp-abandoned",
			StartedAt:   now.AddDate(0, 0, -45).Add(-1 * time.Minute),
			EndedAt:     now.AddDate(0, 0, -45),
			Player1Name: "Grace",
			Player2Name: "Hank",
			WinnerSlot:  nil,
			EndReason:   "abandoned",
			TotalShots:  10,
			ShotLog:     "[]",
			IsAI:        false,
		},
	}

	for _, rec := range records {
		if err := s.SaveGame(ctx, rec); err != nil {
			t.Fatalf("seed game %q: %v", rec.ID, err)
		}
	}
}

func TestParseAnalyticsFilter(t *testing.T) {
	f, err := ParseAnalyticsFilter("", "")
	if err != nil {
		t.Fatalf("expected empty params to default, got %v", err)
	}
	if f.Range != Range7d || f.Mode != ModeAll {
		t.Fatalf("unexpected defaults: %+v", f)
	}

	if _, err := ParseAnalyticsFilter("90d", "all"); !errors.Is(err, ErrInvalidFilter) {
		t.Fatalf("expected ErrInvalidFilter for invalid range, got %v", err)
	}
	if _, err := ParseAnalyticsFilter("7d", "ranked"); !errors.Is(err, ErrInvalidFilter) {
		t.Fatalf("expected ErrInvalidFilter for invalid mode, got %v", err)
	}
}

func TestSQLiteStore_GetAnalytics_EmptyDB(t *testing.T) {
	s := newTestAnalyticsStore(t)
	now := time.Date(2026, 11, 23, 12, 30, 0, 0, time.UTC)

	report, err := s.GetAnalytics(context.Background(), AnalyticsFilter{
		Range: Range7d,
		Mode:  ModeAll,
		Now:   now,
	})
	if err != nil {
		t.Fatalf("GetAnalytics failed: %v", err)
	}

	if report.Summary.TotalGames != 0 || report.Summary.CompletionRate != 0 || report.Summary.AvgShots != 0 {
		t.Fatalf("expected zero summary, got %+v", report.Summary)
	}
	if report.Granularity != GranularityDay || len(report.Timeline) != 8 {
		t.Fatalf("expected 8 zero-filled day buckets for 7d, got granularity=%s len=%d", report.Granularity, len(report.Timeline))
	}
	if len(report.EndReasons) != 4 {
		t.Fatalf("expected 4 canonical end reasons, got %d", len(report.EndReasons))
	}

	allReport, err := s.GetAnalytics(context.Background(), AnalyticsFilter{
		Range: RangeAll,
		Mode:  ModeAll,
		Now:   now,
	})
	if err != nil {
		t.Fatalf("GetAnalytics all failed: %v", err)
	}
	if len(allReport.Timeline) != 0 {
		t.Fatalf("expected empty timeline on empty DB for range=all, got %d", len(allReport.Timeline))
	}
}

func TestSQLiteStore_GetAnalytics_RangesAndModes(t *testing.T) {
	s := newTestAnalyticsStore(t)
	now := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	seedAnalyticsGames(t, s, now)

	ctx := context.Background()

	// 24h all modes -> 2 games (g-2h-pvp-sunk, g-10h-ai-forfeit)
	r24h, err := s.GetAnalytics(ctx, AnalyticsFilter{Range: Range24h, Mode: ModeAll, Now: now})
	if err != nil {
		t.Fatalf("24h query failed: %v", err)
	}
	if r24h.Granularity != GranularityHour {
		t.Errorf("expected hour granularity, got %s", r24h.Granularity)
	}
	if len(r24h.Timeline) != 25 {
		t.Errorf("expected 25 hourly buckets (inclusive of cutoff and now hours), got %d", len(r24h.Timeline))
	}
	if r24h.Summary.TotalGames != 2 || r24h.Summary.PvPGames != 1 || r24h.Summary.AIGames != 1 {
		t.Errorf("unexpected 24h counts: %+v", r24h.Summary)
	}
	if r24h.Summary.CompletionRate != 50.0 {
		t.Errorf("expected 50.0%% completion rate, got %v", r24h.Summary.CompletionRate)
	}
	if r24h.Summary.AvgDurationSec != 210.0 {
		t.Errorf("expected avg duration 210.0s, got %v", r24h.Summary.AvgDurationSec)
	}
	if r24h.Summary.AvgShots != 28.0 {
		t.Errorf("expected avg shots 28.0, got %v", r24h.Summary.AvgShots)
	}

	// 7d pvp only -> 2 games (g-2h-pvp-sunk, g-3d-pvp-timeout)
	r7dPvP, err := s.GetAnalytics(ctx, AnalyticsFilter{Range: Range7d, Mode: ModePvP, Now: now})
	if err != nil {
		t.Fatalf("7d pvp query failed: %v", err)
	}
	if r7dPvP.Summary.TotalGames != 2 || r7dPvP.Summary.PvPGames != 2 || r7dPvP.Summary.AIGames != 0 {
		t.Errorf("unexpected 7d pvp counts: %+v", r7dPvP.Summary)
	}

	// 30d ai only -> 2 games (g-10h-ai-forfeit, g-15d-ai-sunk)
	r30dAI, err := s.GetAnalytics(ctx, AnalyticsFilter{Range: Range30d, Mode: ModeAI, Now: now})
	if err != nil {
		t.Fatalf("30d ai query failed: %v", err)
	}
	if r30dAI.Summary.TotalGames != 2 || r30dAI.Summary.AIGames != 2 || r30dAI.Summary.AvgShots != 33.0 {
		t.Errorf("unexpected 30d ai summary: %+v", r30dAI.Summary)
	}

	// all modes -> 5 games
	rAll, err := s.GetAnalytics(ctx, AnalyticsFilter{Range: RangeAll, Mode: ModeAll, Now: now})
	if err != nil {
		t.Fatalf("all query failed: %v", err)
	}
	if rAll.Summary.TotalGames != 5 || rAll.Summary.CompletedGames != 2 || rAll.Summary.CompletionRate != 40.0 {
		t.Errorf("unexpected all summary: %+v", rAll.Summary)
	}

	reasonMap := make(map[string]EndReasonCount)
	for _, er := range rAll.EndReasons {
		reasonMap[er.Reason] = er
	}
	if reasonMap["all_sunk"].Count != 2 || reasonMap["all_sunk"].Percentage != 40.0 {
		t.Errorf("unexpected all_sunk breakdown: %+v", reasonMap["all_sunk"])
	}
	if reasonMap["abandoned"].Count != 1 || reasonMap["abandoned"].Percentage != 20.0 {
		t.Errorf("unexpected abandoned breakdown: %+v", reasonMap["abandoned"])
	}
}

func TestSQLiteStore_ListGames_PaginationAndFiltering(t *testing.T) {
	s := newTestAnalyticsStore(t)
	now := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	seedAnalyticsGames(t, s, now)
	ctx := context.Background()

	// Page 1, size 2 across all games -> newest 2
	page1, err := s.ListGames(ctx, AnalyticsFilter{Range: RangeAll, Mode: ModeAll, Now: now}, 1, 2)
	if err != nil {
		t.Fatalf("ListGames page 1 failed: %v", err)
	}
	if page1.Total != 5 || page1.TotalPages != 3 || len(page1.Games) != 2 {
		t.Fatalf("unexpected page 1 metadata: total=%d pages=%d len=%d", page1.Total, page1.TotalPages, len(page1.Games))
	}
	if page1.Games[0].ID != "g-2h-pvp-sunk" || page1.Games[1].ID != "g-10h-ai-forfeit" {
		t.Fatalf("unexpected ordering on page 1: %+v", page1.Games)
	}
	if page1.Games[0].DurationSec != 300 {
		t.Errorf("expected DurationSec 300, got %d", page1.Games[0].DurationSec)
	}

	// Page 3, size 2 -> 1 remaining item (oldest)
	page3, err := s.ListGames(ctx, AnalyticsFilter{Range: RangeAll, Mode: ModeAll, Now: now}, 3, 2)
	if err != nil {
		t.Fatalf("ListGames page 3 failed: %v", err)
	}
	if len(page3.Games) != 1 || page3.Games[0].ID != "g-45d-pvp-abandoned" {
		t.Fatalf("unexpected page 3 games: %+v", page3.Games)
	}

	// Verify ListGames.Total matches GetAnalytics.Summary.TotalGames for 7d + pvp
	pvpPage, err := s.ListGames(ctx, AnalyticsFilter{Range: Range7d, Mode: ModePvP, Now: now}, 1, 20)
	if err != nil {
		t.Fatalf("ListGames 7d pvp failed: %v", err)
	}
	if pvpPage.Total != 2 || len(pvpPage.Games) != 2 {
		t.Fatalf("expected 2 7d pvp games, got total=%d len=%d", pvpPage.Total, len(pvpPage.Games))
	}
}
