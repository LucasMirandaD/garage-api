package domain

import (
	"testing"
	"time"
)

func TestComputeFuelEconomy(t *testing.T) {
	kmPerL, lPer100 := ComputeFuelEconomy(85000, 85500, 40)
	if kmPerL == nil || lPer100 == nil {
		t.Fatalf("expected non-nil economy values")
	}
	if *kmPerL != 12.5 {
		t.Errorf("expected 12.5 km/L, got %v", *kmPerL)
	}
	if *lPer100 != 8.0 {
		t.Errorf("expected 8.0 L/100km, got %v", *lPer100)
	}

	k2, l2 := ComputeFuelEconomy(85500, 85500, 30)
	if k2 != nil || l2 != nil {
		t.Errorf("expected nil for zero distance")
	}
}

func TestEvaluateReminderWhicheverComesFirst(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

	dueFuture := "2027-06-01"
	dueKmSoon := 85800
	r := Reminder{
		Title:         "Cambio de aceite",
		DueDate:       &dueFuture,
		DueOdometerKm: &dueKmSoon,
	}
	EvaluateReminder(&r, now, 85000)
	if r.Status != "due_soon" {
		t.Errorf("expected due_soon (800 km left), got %s", r.Status)
	}

	duePast := "2026-12-01"
	dueKmFar := 95000
	r2 := Reminder{
		Title:         "VTV",
		DueDate:       &duePast,
		DueOdometerKm: &dueKmFar,
	}
	EvaluateReminder(&r2, now, 85000)
	if r2.Status != "overdue" {
		t.Errorf("expected overdue (past date), got %s", r2.Status)
	}
}
