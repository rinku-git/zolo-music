package history

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRecordRejectsInvalidInputBeforeTouchingDB(t *testing.T) {
	s := New(nil)
	ctx := context.Background()

	if n, err := s.Record(ctx, "u1", nil); err != nil || n != 0 {
		t.Fatalf("lote vacío = (%d, %v)", n, err)
	}

	many := make([]PlayEvent, MaxBatch+1)
	if _, err := s.Record(ctx, "u1", many); !errors.Is(err, ErrInvalid) {
		t.Fatalf("lote demasiado grande: err = %v", err)
	}

	future := []PlayEvent{{
		ClientEventID: "evt",
		RecordingID:   "rec",
		PlayedAt:      time.Now().UTC().Add(time.Hour),
	}}
	if _, err := s.Record(ctx, "u1", future); !errors.Is(err, ErrInvalid) {
		t.Fatalf("escucha futura: err = %v", err)
	}
}

func TestPrepareEventsDeduplicatesClientEventID(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	t1 := now.Add(-2 * time.Minute)
	t2 := now.Add(-time.Minute)

	got, err := prepareEvents([]PlayEvent{
		{ClientEventID: "a", RecordingID: "rec1", PlayedAt: t1, MsPlayed: 30000},
		{ClientEventID: "b", RecordingID: "rec2", PlayedAt: t2, MsPlayed: 1000},
		{ClientEventID: "a", RecordingID: "rec3", PlayedAt: t2, MsPlayed: 60000, Completed: true},
		{ClientEventID: "a", RecordingID: "rec4", PlayedAt: now, MsPlayed: 45000, Completed: false},
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("eventos = %d, se esperaban 2: %+v", len(got), got)
	}
	first := got[0]
	if first.clientEventID != "a" || first.recordingID != "rec1" {
		t.Fatalf("se conservó el primer evento: %+v", first)
	}
	if !first.playedAt.Equal(t1) {
		t.Fatalf("played_at = %v, esperaba %v", first.playedAt, t1)
	}
	if first.msPlayed != 60000 || !first.completed {
		t.Fatalf("acumulado = ms %d completed %v", first.msPlayed, first.completed)
	}
	if got[1].clientEventID != "b" || got[1].msPlayed != 1000 {
		t.Fatalf("segundo evento = %+v", got[1])
	}

	if _, err := prepareEvents([]PlayEvent{
		{ClientEventID: "a", PlayedAt: now.Add(maxFutureSkew + time.Second)},
	}, now); !errors.Is(err, ErrInvalid) {
		t.Fatalf("fecha futura: err = %v", err)
	}
}
