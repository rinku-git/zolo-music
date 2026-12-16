//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/fredyaranmx/musicapp/internal/auth"
	"github.com/fredyaranmx/musicapp/internal/history"
	"github.com/fredyaranmx/musicapp/pkg/normalize"
)

func newUUIDString(t *testing.T) string {
	t.Helper()
	return uuid.NewString()
}

func TestHistoryHTTPFlowAgainstPostgres(t *testing.T) {
	p := requireDB(t)
	ctx := context.Background()
	service, tokens := newAuthService(p)
	h := testHandler(p, service, tokens, presignStore{}, nil)

	suffix := uniqueSuffix(t)
	user, err := service.CreateUser(ctx, "ithist_"+suffix, testPassword, auth.RoleListener)
	if err != nil {
		t.Fatal(err)
	}
	other, err := service.CreateUser(ctx, "ithist2_"+suffix, testPassword, auth.RoleListener)
	if err != nil {
		t.Fatal(err)
	}

	var rec1, rec2 string
	for i, id := range []*string{&rec1, &rec2} {
		title := "IT History " + suffix
		if i == 1 {
			title += " B"
		}
		if err := p.QueryRow(ctx, `
			INSERT INTO recordings (title, title_norm, duration_ms)
			VALUES ($1, $2, 200000) RETURNING id`,
			title, normalize.Key(title)).Scan(id); err != nil {
			t.Fatalf("crear grabación: %v", err)
		}
	}

	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if _, err := p.Exec(cleanupCtx,
			`DELETE FROM recordings WHERE id = ANY($1::uuid[])`,
			[]string{rec1, rec2}); err != nil {
			t.Logf("limpieza de grabaciones: %v", err)
		}
		deleteUsers(t, p, user.User.ID, other.User.ID)
	}()

	bearer := loginListener(t, h, user.User.Username, testPassword).AccessToken
	otherBearer := loginListener(t, h, other.User.Username, testPassword).AccessToken

	now := time.Now().UTC()
	uuidA := newUUIDString(t)
	uuidB := newUUIDString(t)
	uuidC := newUUIDString(t)

	batch := map[string]any{
		"events": []map[string]any{
			{"client_event_id": uuidA, "recording_id": rec1, "played_at": now.Add(-2 * time.Minute),
				"ms_played": 45000, "completed": false},
			{"client_event_id": uuidB, "recording_id": rec2, "played_at": now.Add(-time.Minute),
				"ms_played": 180000, "completed": true},
			// Grabación inexistente: se ignora sin fallar el lote.
			{"client_event_id": uuidC, "recording_id": "00000000-0000-0000-0000-000000000000",
				"played_at": now, "ms_played": 1000, "completed": false},
		},
	}

	if rr := doJSON(t, h, http.MethodPost, "/v1/history/plays", "", batch); rr.Code != http.StatusUnauthorized {
		t.Fatalf("escuchas sin token = %d", rr.Code)
	}
	if rr := doJSON(t, h, http.MethodPost, "/v1/history/plays", bearer,
		map[string]any{"events": []map[string]any{{"client_event_id": "no-uuid"}}}); rr.Code != http.StatusBadRequest {
		t.Fatalf("escucha con client_event_id inválido = %d", rr.Code)
	}
	if rr := doJSON(t, h, http.MethodPost, "/v1/history/plays", bearer,
		map[string]any{"events": []map[string]any{}}); rr.Code != http.StatusBadRequest {
		t.Fatalf("lote vacío = %d", rr.Code)
	}
	future := map[string]any{
		"events": []map[string]any{{"client_event_id": newUUIDString(t), "recording_id": rec1,
			"played_at": now.Add(2 * time.Hour), "ms_played": 1000}},
	}
	if rr := doJSON(t, h, http.MethodPost, "/v1/history/plays", bearer, future); rr.Code != http.StatusBadRequest {
		t.Fatalf("escucha en el futuro = %d", rr.Code)
	}

	rr := doJSON(t, h, http.MethodPost, "/v1/history/plays", bearer, batch)
	if rr.Code != http.StatusAccepted {
		t.Fatalf("enviar lote = %d: %s", rr.Code, rr.Body.String())
	}
	var accepted struct {
		Accepted int `json:"accepted"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &accepted); err != nil {
		t.Fatal(err)
	}
	if accepted.Accepted != 2 {
		t.Fatalf("aceptadas = %d, se esperaban 2", accepted.Accepted)
	}

	// Reintento del mismo lote: idempotente, no duplica nada.
	rr = doJSON(t, h, http.MethodPost, "/v1/history/plays", bearer, batch)
	if err := json.Unmarshal(rr.Body.Bytes(), &accepted); err != nil {
		t.Fatal(err)
	}
	if accepted.Accepted != 0 {
		t.Fatalf("reintento aceptó %d escuchas", accepted.Accepted)
	}

	// El mismo evento reenviado con la posición final actualiza la fila, no la duplica.
	update := map[string]any{
		"events": []map[string]any{{
			"client_event_id": uuidA, "recording_id": rec1, "played_at": now.Add(-2 * time.Minute),
			"ms_played": 60000, "completed": true,
		}},
	}
	rr = doJSON(t, h, http.MethodPost, "/v1/history/plays", bearer, update)
	if rr.Code != http.StatusAccepted {
		t.Fatalf("actualizar escucha = %d: %s", rr.Code, rr.Body.String())
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &accepted); err != nil {
		t.Fatal(err)
	}
	if accepted.Accepted != 0 {
		t.Fatalf("la actualización contó %d inserciones", accepted.Accepted)
	}
	var storedMs int
	var storedCompleted bool
	if err := p.QueryRow(ctx,
		`SELECT ms_played, completed FROM play_history WHERE user_id = $1 AND client_event_id = $2`,
		user.User.ID, uuidA).Scan(&storedMs, &storedCompleted); err != nil {
		t.Fatalf("leer escucha actualizada: %v", err)
	}
	if storedMs != 60000 || !storedCompleted {
		t.Fatalf("escucha actualizada = ms %d, completed %v", storedMs, storedCompleted)
	}
	var eventCount int
	if err := p.QueryRow(ctx,
		`SELECT count(*) FROM play_history WHERE user_id = $1 AND client_event_id = $2`,
		user.User.ID, uuidA).Scan(&eventCount); err != nil {
		t.Fatal(err)
	}
	if eventCount != 1 {
		t.Fatalf("el reenvío duplicó la escucha: %d filas", eventCount)
	}

	rr = doJSON(t, h, http.MethodGet, "/v1/history/recent?limit=10", bearer, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("historial = %d: %s", rr.Code, rr.Body.String())
	}
	var recent struct {
		Tracks []history.Recent `json:"tracks"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &recent); err != nil {
		t.Fatal(err)
	}
	if len(recent.Tracks) != 2 || recent.Tracks[0].ID != rec2 || recent.Tracks[1].ID != rec1 {
		t.Fatalf("historial en orden incorrecto: %+v", recent.Tracks)
	}

	rr = doJSON(t, h, http.MethodGet, "/v1/history/recent", otherBearer, nil)
	if err := json.Unmarshal(rr.Body.Bytes(), &recent); err != nil {
		t.Fatal(err)
	}
	if len(recent.Tracks) != 0 {
		t.Fatalf("otro usuario ve historial ajeno: %+v", recent.Tracks)
	}

	if rr = doJSON(t, h, http.MethodGet, "/v1/history/recent?limit=0", bearer, nil); rr.Code != http.StatusBadRequest {
		t.Fatalf("limit inválido = %d", rr.Code)
	}
}
