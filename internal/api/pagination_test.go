package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPageParams(t *testing.T) {
	s := &server{}
	cases := []struct {
		name       string
		target     string
		wantLimit  int
		wantOffset int
		wantPaged  bool
		wantStatus int
	}{
		{name: "sin paginacion", target: "/v1/favorites", wantPaged: false, wantStatus: 0},
		{name: "limit y offset", target: "/v1/favorites?limit=25&offset=50", wantLimit: 25, wantOffset: 50, wantPaged: true, wantStatus: 0},
		{name: "solo offset usa limite por defecto", target: "/v1/favorites?offset=10", wantLimit: 200, wantOffset: 10, wantPaged: true, wantStatus: 0},
		{name: "limit invalido", target: "/v1/favorites?limit=0", wantPaged: true, wantStatus: http.StatusBadRequest},
		{name: "limit demasiado alto", target: "/v1/favorites?limit=1001", wantPaged: true, wantStatus: http.StatusBadRequest},
		{name: "offset negativo", target: "/v1/favorites?offset=-1", wantPaged: true, wantStatus: http.StatusBadRequest},
		{name: "offset no numerico", target: "/v1/favorites?offset=abc", wantPaged: true, wantStatus: http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			rr := httptest.NewRecorder()
			limit, offset, paged, ok := s.pageParams(rr, req, 200, 1000)
			if tc.wantStatus != 0 {
				if ok || rr.Code != tc.wantStatus {
					t.Fatalf("ok=%v status=%d, esperaba status %d", ok, rr.Code, tc.wantStatus)
				}
				var body map[string]any
				if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
					t.Fatalf("cuerpo de error no es JSON: %v", err)
				}
				return
			}
			if !ok || paged != tc.wantPaged || limit != tc.wantLimit || offset != tc.wantOffset {
				t.Fatalf("pageParams = (%d, %d, %v, %v)", limit, offset, paged, ok)
			}
		})
	}
}
