package api

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// pageParams parsea limit/offset opcionales para listados administrativos y
// de biblioteca. Sin parámetros devuelve paged=false y los handlers conservan
// su comportamiento histórico (lista completa o límite propio).
func (s *server) pageParams(w http.ResponseWriter, r *http.Request, defaultLimit, maxLimit int) (limit, offset int, paged bool, ok bool) {
	q := r.URL.Query()
	rawLimit := strings.TrimSpace(q.Get("limit"))
	rawOffset := strings.TrimSpace(q.Get("offset"))
	if rawLimit == "" && rawOffset == "" {
		return 0, 0, false, true
	}
	limit = defaultLimit
	if rawLimit != "" {
		n, err := strconv.Atoi(rawLimit)
		if err != nil || n < 1 || n > maxLimit {
			writeProblem(w, http.StatusBadRequest, "invalid_pagination",
				fmt.Sprintf("limit debe estar entre 1 y %d", maxLimit))
			return 0, 0, true, false
		}
		limit = n
	}
	if rawOffset != "" {
		n, err := strconv.Atoi(rawOffset)
		if err != nil || n < 0 || n > 10_000_000 {
			writeProblem(w, http.StatusBadRequest, "invalid_pagination",
				"offset debe ser un entero no negativo")
			return 0, 0, true, false
		}
		offset = n
	}
	return limit, offset, true, true
}
