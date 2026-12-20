package catalog

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/fredyaranmx/musicapp/pkg/normalize"
)

// GenreCard es un género con contenido reproducible para la pantalla Explorar.
type GenreCard struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	TrackCount int    `json:"track_count"`
	ArtURL     string `json:"art_url,omitempty"`
	// ArtRecordingID elige la grabación cuya carátula representa al género; la
	// API la usa para firmar ArtURL y no se serializa.
	ArtRecordingID string `json:"-"`
}

// MoodDef define un estado de ánimo como conjunto de palabras clave sobre el
// nombre de los géneros de las pistas. Los MP3 no traen un metadato de mood
// fiable, así que se deriva de las etiquetas de género.
type MoodDef struct {
	ID       string
	Label    string
	Keywords []string
}

// MoodCard es un estado de ánimo con al menos una pista en el catálogo.
type MoodCard struct {
	ID             string   `json:"id"`
	Label          string   `json:"label"`
	TrackCount     int      `json:"track_count"`
	Genres         []string `json:"genres,omitempty"`
	ArtURL         string   `json:"art_url,omitempty"`
	ArtRecordingID string   `json:"-"`
}

// ExploreCollection es el contenido de un género o un estado de ánimo.
type ExploreCollection struct {
	ID         string             `json:"id"`
	Kind       string             `json:"kind"`
	Title      string             `json:"title"`
	TrackCount int                `json:"track_count"`
	Recordings []RecordingSummary `json:"recordings"`
}

var moodDefs = []MoodDef{
	{
		ID:    "entrenar",
		Label: "Para entrenar",
		Keywords: []string{
			"reggaeton", "dembow", "dance", "dancehall", "electronica", "electronic",
			"edm", "house", "techno", "trance", "hip hop", "rap", "trap", "rock",
			"metal", "punk", "drum and bass", "dubstep",
		},
	},
	{
		ID:    "fiesta",
		Label: "De fiesta",
		Keywords: []string{
			"reggaeton", "dembow", "dance", "dancehall", "house", "techno",
			"electronica", "electronic", "pop", "salsa", "cumbia", "merengue",
			"bachata", "vallenato", "disco", "funk", "latin", "latina",
		},
	},
	{
		ID:    "concentracion",
		Label: "Concentración",
		Keywords: []string{
			"lo fi", "lofi", "ambient", "instrumental", "clasica", "classical",
			"piano", "jazz", "downtempo", "chillout", "chill out",
		},
	},
	{
		ID:    "relax",
		Label: "Relax",
		Keywords: []string{
			"chill", "ambient", "lo fi", "lofi", "lounge", "downtempo",
			"acustico", "acoustic", "balada", "jazz", "soul", "r b", "r and b",
		},
	},
	{
		ID:    "dormir",
		Label: "Para dormir",
		Keywords: []string{
			"ambient", "clasica", "classical", "piano", "instrumental",
			"lo fi", "lofi", "new age", "chill",
		},
	},
	{
		ID:    "conducir",
		Label: "Para conducir",
		Keywords: []string{
			"rock", "indie", "alternative", "alternativo", "pop", "electronica",
			"electronic", "hip hop", "rap", "reggaeton", "house",
		},
	},
	{
		ID:    "recuerdos",
		Label: "Buenos recuerdos",
		Keywords: []string{
			"pop", "rock", "balada", "bolero", "disco", "funk", "soul",
			"oldies", "soundtrack",
		},
	},
	{
		ID:    "melancolia",
		Label: "Melancolía",
		Keywords: []string{
			"balada", "indie", "alternative", "alternativo", "acustico",
			"acoustic", "blues", "soul", "piano", "ambient",
		},
	},
}

func moodByID(id string) (MoodDef, bool) {
	for _, def := range moodDefs {
		if def.ID == id {
			return def, true
		}
	}
	return MoodDef{}, false
}

func matchMood(def MoodDef, genreName string) bool {
	key := normalize.Key(genreName)
	if key == "" {
		return false
	}
	for _, kw := range def.Keywords {
		k := normalize.Key(kw)
		if k != "" && strings.Contains(key, k) {
			return true
		}
	}
	return false
}

// Genres lista los géneros con pistas reproducibles, ordenados por número de
// canciones. El arte se resuelve con la grabación más reciente que tenga
// carátula.
func (s *Service) Genres(ctx context.Context, limit int) ([]GenreCard, error) {
	if limit <= 0 || limit > 500 {
		limit = 40
	}
	rows, err := s.pool.Query(ctx, `
		SELECT g.id::text, g.name,
			count(DISTINCT rg.recording_id) AS tracks,
			(
				SELECT rg2.recording_id::text
				FROM recording_genres rg2
				JOIN recordings r2 ON r2.id = rg2.recording_id AND r2.deleted_at IS NULL
				JOIN release_tracks rt2 ON rt2.recording_id = r2.id
				JOIN release_track_files rtf2 ON rtf2.release_track_id = rt2.id
				JOIN track_files tf2 ON tf2.id = rtf2.track_file_id
				WHERE rg2.genre_id = g.id AND tf2.art_key IS NOT NULL
				ORDER BY r2.created_at DESC, r2.id
				LIMIT 1
			) AS art_recording
		FROM genres g
		JOIN recording_genres rg ON rg.genre_id = g.id
		JOIN recordings rec ON rec.id = rg.recording_id AND rec.deleted_at IS NULL
		WHERE EXISTS (
			SELECT 1
			FROM release_tracks rt
			JOIN release_track_files rtf ON rtf.release_track_id = rt.id
			WHERE rt.recording_id = rec.id
		)
		GROUP BY g.id
		ORDER BY tracks DESC, g.name_norm, g.id
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []GenreCard{}
	for rows.Next() {
		var g GenreCard
		var art *string
		if err := rows.Scan(&g.ID, &g.Name, &g.TrackCount, &art); err != nil {
			return nil, err
		}
		if art != nil {
			g.ArtRecordingID = *art
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *Service) countRecordingsByGenres(ctx context.Context, genreIDs []string) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
		SELECT count(DISTINCT rg.recording_id)
		FROM recording_genres rg
		JOIN recordings rec ON rec.id = rg.recording_id AND rec.deleted_at IS NULL
		WHERE rg.genre_id = ANY($1)
		  AND EXISTS (
			SELECT 1
			FROM release_tracks rt
			JOIN release_track_files rtf ON rtf.release_track_id = rt.id
			WHERE rt.recording_id = rec.id
		  )`, genreIDs).Scan(&n)
	return n, err
}

// Moods deriva los estados de ánimo con contenido a partir de los géneros
// presentes en el catálogo. Omite los moods sin pistas.
func (s *Service) Moods(ctx context.Context) ([]MoodCard, error) {
	genres, err := s.Genres(ctx, 500)
	if err != nil {
		return nil, err
	}
	out := []MoodCard{}
	for _, def := range moodDefs {
		ids := []string{}
		names := []string{}
		artRec := ""
		for _, g := range genres {
			if !matchMood(def, g.Name) {
				continue
			}
			ids = append(ids, g.ID)
			names = append(names, g.Name)
			if artRec == "" && g.ArtRecordingID != "" {
				artRec = g.ArtRecordingID
			}
		}
		if len(ids) == 0 {
			continue
		}
		count, err := s.countRecordingsByGenres(ctx, ids)
		if err != nil {
			return nil, err
		}
		if count == 0 {
			continue
		}
		out = append(out, MoodCard{
			ID:             def.ID,
			Label:          def.Label,
			TrackCount:     count,
			Genres:         names,
			ArtRecordingID: artRec,
		})
	}
	return out, nil
}

// GenreCollection devuelve las pistas de un género.
func (s *Service) GenreCollection(ctx context.Context, genreID string, limit int) (ExploreCollection, error) {
	var name string
	err := s.pool.QueryRow(ctx, `SELECT name FROM genres WHERE id = $1::uuid`, genreID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return ExploreCollection{}, ErrNotFound
	}
	if err != nil {
		return ExploreCollection{}, err
	}
	recordings, err := s.recordingsByGenres(ctx, []string{genreID}, limit)
	if err != nil {
		return ExploreCollection{}, err
	}
	return ExploreCollection{
		ID:         genreID,
		Kind:       "genre",
		Title:      name,
		TrackCount: len(recordings),
		Recordings: recordings,
	}, nil
}

// MoodCollection devuelve las pistas cuyos géneros coinciden con el mood.
func (s *Service) MoodCollection(ctx context.Context, moodID string, limit int) (ExploreCollection, error) {
	def, ok := moodByID(moodID)
	if !ok {
		return ExploreCollection{}, ErrNotFound
	}
	rows, err := s.pool.Query(ctx, `SELECT id::text, name FROM genres ORDER BY name_norm, id`)
	if err != nil {
		return ExploreCollection{}, err
	}
	var ids []string
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			rows.Close()
			return ExploreCollection{}, err
		}
		if matchMood(def, name) {
			ids = append(ids, id)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return ExploreCollection{}, err
	}
	rows.Close()

	recordings := []RecordingSummary{}
	if len(ids) > 0 {
		recordings, err = s.recordingsByGenres(ctx, ids, limit)
		if err != nil {
			return ExploreCollection{}, err
		}
	}
	return ExploreCollection{
		ID:         moodID,
		Kind:       "mood",
		Title:      def.Label,
		TrackCount: len(recordings),
		Recordings: recordings,
	}, nil
}

// recordingsByGenres devuelve las grabaciones reproducibles que pertenecen a
// cualquiera de los géneros dados, ordenadas por escuchas y luego por
// lanzamiento más reciente.
func (s *Service) recordingsByGenres(ctx context.Context, genreIDs []string, limit int) ([]RecordingSummary, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.pool.Query(ctx, `
		SELECT rec.id, rec.title, rec.duration_ms,
			COALESCE(array_agg(DISTINCT ar.name) FILTER (WHERE ar.name IS NOT NULL), '{}'),
			EXISTS (
				SELECT 1 FROM release_tracks rt
				JOIN release_track_files rtf ON rtf.release_track_id = rt.id
				WHERE rt.recording_id = rec.id
			)
		FROM recordings rec
		JOIN recording_genres rg ON rg.recording_id = rec.id
		LEFT JOIN recording_artists ra ON ra.recording_id = rec.id AND ra.role = 'primary'
		LEFT JOIN artists ar ON ar.id = ra.artist_id
		WHERE rg.genre_id = ANY($1) AND rec.deleted_at IS NULL
		  AND EXISTS (
			SELECT 1 FROM release_tracks rt
			JOIN release_track_files rtf ON rtf.release_track_id = rt.id
			WHERE rt.recording_id = rec.id
		  )
		GROUP BY rec.id
		ORDER BY COALESCE((SELECT rs.plays FROM recording_stats rs WHERE rs.recording_id = rec.id), 0) DESC,
			(SELECT max(r.year)
			 FROM release_tracks rt
			 JOIN releases r ON r.id = rt.release_id
			 WHERE rt.recording_id = rec.id AND r.deleted_at IS NULL) DESC NULLS LAST,
			rec.title_norm, rec.id
		LIMIT $2`, genreIDs, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []RecordingSummary{}
	for rows.Next() {
		var r RecordingSummary
		if err := rows.Scan(&r.ID, &r.Title, &r.DurationMS, &r.Artists, &r.HasFile); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
