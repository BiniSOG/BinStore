package main

import (
	"testing"
	"time"

	"github.com/binisog/binstore/backend/pkg/httpx"
)

func TestWeekStartIsMonday(t *testing.T) {
	loc := httpx.Location()
	// Sunday 2026-12-06 23:30 Addis → week starts Monday 2026-11-30.
	ws := weekStart(time.Date(2026, 12, 6, 23, 30, 0, 0, loc))
	if ws.Weekday() != time.Monday || ws.Day() != 30 {
		t.Fatalf("weekStart = %v", ws)
	}
	// Monday 00:05 belongs to the new week.
	ws = weekStart(time.Date(2026, 12, 7, 0, 5, 0, 0, loc))
	if ws.Day() != 7 {
		t.Fatalf("weekStart = %v", ws)
	}
}

func TestPayoutPeakIncentive(t *testing.T) {
	s := &svc{basePay: 30, perKm: 8, peakBonus: 15}
	loc := httpx.Location()
	base, inc := s.payoutFor(2.5, time.Date(2026, 1, 1, 12, 0, 0, 0, loc))
	if base != 50 || inc != 15 {
		t.Fatalf("peak payout = %v + %v", base, inc)
	}
	_, inc = s.payoutFor(2.5, time.Date(2026, 1, 1, 16, 0, 0, 0, loc))
	if inc != 0 {
		t.Fatalf("off-peak incentive = %v", inc)
	}
}
