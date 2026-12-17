//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/fredyaranmx/musicapp/internal/auth"
)

func loginDevice(t *testing.T, h http.Handler, username, password, device string) loginResponse {
	t.Helper()
	rr := doJSON(t, h, http.MethodPost, "/v1/auth/login", "", map[string]string{
		"username":    username,
		"password":    password,
		"device_name": device,
		"platform":    "android",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("login %s = %d: %s", device, rr.Code, rr.Body.String())
	}
	var login loginResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &login); err != nil {
		t.Fatal(err)
	}
	return login
}

func TestMySessionsHTTPFlow(t *testing.T) {
	p := requireDB(t)
	ctx := context.Background()
	service, tokens := newAuthService(p)
	h := testHandler(p, service, tokens, presignStore{}, nil)

	suffix := uniqueSuffix(t)
	user, err := service.CreateUser(ctx, "itsess_"+suffix, testPassword, auth.RoleListener)
	if err != nil {
		t.Fatal(err)
	}
	defer deleteUsers(t, p, user.User.ID)

	tokenA := loginDevice(t, h, user.User.Username, testPassword, "phone-a")
	tokenB := loginDevice(t, h, user.User.Username, testPassword, "laptop-b")
	tokenC := loginDevice(t, h, user.User.Username, testPassword, "tablet-c")

	type sessionItem struct {
		ID         string `json:"id"`
		DeviceName string `json:"device_name"`
		Platform   string `json:"platform"`
		Current    bool   `json:"current"`
	}
	type sessionsResponse struct {
		Sessions []sessionItem `json:"sessions"`
	}
	listSessions := func(bearer string) sessionsResponse {
		rr := doJSON(t, h, http.MethodGet, "/v1/me/sessions", bearer, nil)
		if rr.Code != http.StatusOK {
			t.Fatalf("GET /v1/me/sessions = %d: %s", rr.Code, rr.Body.String())
		}
		var resp sessionsResponse
		if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		return resp
	}

	resp := listSessions(tokenA.AccessToken)
	if len(resp.Sessions) != 3 {
		t.Fatalf("sesiones = %d, quiero 3: %+v", len(resp.Sessions), resp.Sessions)
	}
	currentCount := 0
	var currentID, otherID string
	for _, sess := range resp.Sessions {
		if sess.Current {
			currentCount++
			currentID = sess.ID
		} else if sess.DeviceName == "laptop-b" {
			otherID = sess.ID
		}
	}
	if currentCount != 1 {
		t.Errorf("sesiones actuales = %d, quiero 1", currentCount)
	}
	if currentID == "" || otherID == "" {
		t.Fatalf("no encontré la sesión actual o la de laptop-b: %+v", resp.Sessions)
	}

	// No se puede revocar la sesión actual por el endpoint de revocación.
	if rr := doJSON(t, h, http.MethodDelete, "/v1/me/sessions/"+currentID, tokenA.AccessToken, nil); rr.Code != http.StatusBadRequest {
		t.Errorf("revocar sesión actual = %d, quiero 400", rr.Code)
	}

	// Revocar una sesión propia concreta.
	if rr := doJSON(t, h, http.MethodDelete, "/v1/me/sessions/"+otherID, tokenA.AccessToken, nil); rr.Code != http.StatusNoContent {
		t.Fatalf("revocar sesión propia = %d: %s", rr.Code, rr.Body.String())
	}
	// El refresh token de la sesión revocada ya no sirve.
	rr := doJSON(t, h, http.MethodPost, "/v1/auth/refresh", "", map[string]string{
		"refresh_token": tokenB.RefreshToken,
		"device_name":   "laptop-b",
		"platform":      "android",
	})
	if rr.Code != http.StatusUnauthorized {
		t.Errorf("refresh con sesión revocada = %d, quiero 401", rr.Code)
	}

	// Cerrar el resto de sesiones (queda solo la actual).
	rr = doJSON(t, h, http.MethodPost, "/v1/me/sessions/revoke-others", tokenA.AccessToken, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("revoke-others = %d: %s", rr.Code, rr.Body.String())
	}
	var revoked struct {
		Revoked int `json:"revoked"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &revoked); err != nil {
		t.Fatal(err)
	}
	if revoked.Revoked != 1 {
		t.Errorf("revoked = %d, quiero 1", revoked.Revoked)
	}
	// El refresh token de C también quedó revocado.
	rr = doJSON(t, h, http.MethodPost, "/v1/auth/refresh", "", map[string]string{
		"refresh_token": tokenC.RefreshToken,
		"device_name":   "tablet-c",
		"platform":      "android",
	})
	if rr.Code != http.StatusUnauthorized {
		t.Errorf("refresh con sesión C revocada = %d, quiero 401", rr.Code)
	}
	after := listSessions(tokenA.AccessToken)
	if len(after.Sessions) != 1 || !after.Sessions[0].Current {
		t.Errorf("sesiones tras revoke-others = %+v", after.Sessions)
	}
}
