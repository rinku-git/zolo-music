package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/fredyaranmx/musicapp/internal/art"
	"github.com/fredyaranmx/musicapp/internal/id3"
	"github.com/fredyaranmx/musicapp/pkg/normalize"
)

// Options configura una auditoría.
type Options struct {
	Root        string
	Hash        bool
	MaxExamples int
}

type analysis struct {
	Entry      FileEntry
	Problems   []Example
	Suspicious []Example
}

// Run recorre Root y construye el informe de metadatos.
func Run(opts Options) (*Report, error) {
	root, err := filepath.Abs(opts.Root)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s no es un directorio", root)
	}
	if opts.MaxExamples <= 0 {
		opts.MaxExamples = 200
	}

	r := &Report{
		GeneratedAt:      time.Now(),
		Root:             root,
		HashEnabled:      opts.Hash,
		ID3Versions:      map[string]int{},
		FieldPresence:    map[string]int{},
		FieldPresencePct: map[string]float64{},
		ProblemCounts:    map[string]int{},
		Covers:           CoverStats{Formats: map[string]int{}},
	}

	var paths []string
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			if p != root && strings.HasPrefix(d.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		if strings.EqualFold(filepath.Ext(p), ".mp3") {
			paths = append(paths, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)

	for _, p := range paths {
		a, err := analyzeFile(root, p, opts.Hash)
		if err != nil {
			r.ProblemCounts["lectura"]++
			if len(r.ProblemExamples) < opts.MaxExamples {
				r.ProblemExamples = append(r.ProblemExamples, Example{
					Path: relPath(root, p), Problem: "lectura", Value: err.Error(),
				})
			}
			continue
		}
		r.Files = append(r.Files, a.Entry)
		r.Totals.Files++
		r.Totals.SizeBytes += a.Entry.Size
		r.Totals.DurationSec += a.Entry.DurationSec
		if a.Entry.ID3Version == "sin tag" {
			r.Totals.WithoutTags++
		} else {
			r.Totals.WithTags++
		}
		if a.Entry.HasCover {
			r.Totals.WithCover++
		}
		r.ID3Versions[a.Entry.ID3Version]++

		for _, ex := range a.Problems {
			r.ProblemCounts[ex.Problem]++
			if len(r.ProblemExamples) < opts.MaxExamples {
				r.ProblemExamples = append(r.ProblemExamples, ex)
			}
		}
		for _, ex := range a.Suspicious {
			if len(r.Suspicious) < opts.MaxExamples {
				r.Suspicious = append(r.Suspicious, ex)
			}
		}
	}

	computePresence(r)
	computeDuplicates(r)
	computeNearDuplicates(r)
	computeAlbums(r)
	computeFilenameMismatch(r)
	computeProblemNames(r)
	r.Totals.DurationSec = round2(r.Totals.DurationSec)
	return r, nil
}

func analyzeFile(root, path string, hash bool) (analysis, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return analysis{}, err
	}
	res := id3.Parse(path, data)
	tag := res.MergedTag()

	rel := relPath(root, path)
	e := FileEntry{
		Path:        path,
		RelPath:     rel,
		Size:        res.Size,
		ID3Version:  res.VersionLabel(),
		DurationSec: res.Audio.DurationSec,
		Bitrate:     res.Audio.Bitrate,
		SampleRate:  res.Audio.SampleRate,
		Channels:    res.Audio.Channels,
		VBR:         res.Audio.VBR,
	}
	if hash {
		sum := sha256.Sum256(data)
		e.SHA256 = hex.EncodeToString(sum[:])
	}

	var problems, suspicious []Example
	seenProblem := map[string]bool{}
	for _, p := range res.Problems {
		key := classifyProblem(p)
		if !seenProblem[key] {
			seenProblem[key] = true
			e.Problems = append(e.Problems, key)
		}
		problems = append(problems, Example{
			Path: rel, Problem: key, Value: truncate(p, 160),
		})
	}

	if tag != nil {
		e.Title = normalize.CleanTagTitle(tag.Title)
		e.Artist = normalize.CleanName(tag.Artist)
		e.Album = normalize.CleanName(tag.Album)
		e.AlbumArtist = normalize.CleanName(tag.AlbumArtist)
		e.Track = strings.TrimSpace(tag.Track)
		e.Disc = strings.TrimSpace(tag.Disc)
		e.Genre = normalize.Genre(tag.Genre)
		e.Composer = normalize.CleanName(tag.Composer)
		e.Label = normalize.CleanName(tag.Label)
		if y, ok := normalize.ParseYear(tag.Date); ok {
			e.Year = strconv.Itoa(y)
		}
		if len(tag.Pictures) > 0 {
			pic := bestPicture(tag.Pictures)
			img := art.Detect(pic.Data)
			e.HasCover = true
			e.CoverFormat = img.Format
			e.CoverWidth = img.Width
			e.CoverHeight = img.Height
			e.CoverBytes = len(pic.Data)
		}

		check := func(field, value string) {
			if normalize.IsSuspicious(value) {
				if !containsString(e.SuspiciousFields, field) {
					e.SuspiciousFields = append(e.SuspiciousFields, field)
				}
				suspicious = append(suspicious, Example{
					Path: rel, Field: field, Problem: "valor_sospechoso", Value: truncate(value, 120),
				})
			}
		}
		check("title", tag.Title)
		check("artist", tag.Artist)
		check("album", tag.Album)
		check("album_artist", tag.AlbumArtist)
		check("genre", tag.Genre)
		check("composer", tag.Composer)
		check("label", tag.Label)
	}

	return analysis{Entry: e, Problems: problems, Suspicious: suspicious}, nil
}

func bestPicture(pics []id3.Picture) id3.Picture {
	best := pics[0]
	bestScore := pictureScore(best)
	for _, p := range pics[1:] {
		if s := pictureScore(p); s > bestScore {
			best, bestScore = p, s
		}
	}
	return best
}

func pictureScore(p id3.Picture) int {
	score := len(p.Data)
	if p.Type == 3 { // front cover
		score += 1 << 30
	}
	if art.Detect(p.Data).Format != "unknown" {
		score += 1 << 29
	}
	return score
}

func computePresence(r *Report) {
	if len(r.Files) == 0 {
		return
	}
	counts := map[string]int{}
	for _, e := range r.Files {
		if e.Title != "" {
			counts["title"]++
		}
		if e.Artist != "" {
			counts["artist"]++
		}
		if e.Album != "" {
			counts["album"]++
		}
		if e.AlbumArtist != "" {
			counts["album_artist"]++
		}
		if e.Track != "" {
			counts["track"]++
		}
		if e.Disc != "" {
			counts["disc"]++
		}
		if e.Year != "" {
			counts["year"]++
		}
		if e.Genre != "" {
			counts["genre"]++
		}
		if e.Composer != "" {
			counts["composer"]++
		}
		if e.Label != "" {
			counts["label"]++
		}
		if e.HasCover {
			counts["cover"]++
		}
	}
	total := float64(len(r.Files))
	for k, v := range counts {
		r.FieldPresence[k] = v
		r.FieldPresencePct[k] = round1(float64(v) / total * 100)
	}
}

func computeDuplicates(r *Report) {
	type acc struct {
		size  int64
		paths []string
	}
	byHash := map[string]*acc{}
	for _, e := range r.Files {
		if e.SHA256 == "" {
			continue
		}
		a := byHash[e.SHA256]
		if a == nil {
			a = &acc{size: e.Size}
			byHash[e.SHA256] = a
		}
		a.paths = append(a.paths, e.RelPath)
	}
	for hash, a := range byHash {
		if len(a.paths) < 2 {
			continue
		}
		r.Duplicates = append(r.Duplicates, DuplicateGroup{
			SHA256: hash, SizeBytes: a.size, Count: len(a.paths), Paths: a.paths,
		})
	}
	sort.Slice(r.Duplicates, func(i, j int) bool {
		if r.Duplicates[i].Count != r.Duplicates[j].Count {
			return r.Duplicates[i].Count > r.Duplicates[j].Count
		}
		return r.Duplicates[i].SHA256 < r.Duplicates[j].SHA256
	})
}

func computeNearDuplicates(r *Report) {
	type group struct {
		artist, title, album string
		duration             float64
		entries              []FileEntry
	}
	groups := map[string]*group{}
	for _, e := range r.Files {
		if e.Artist == "" || e.Title == "" || e.DurationSec <= 0 {
			continue
		}
		k := normalize.Key(e.Artist) + "\x00" + normalize.Key(e.Title)
		g := groups[k]
		if g == nil {
			g = &group{artist: e.Artist, title: e.Title, album: e.Album, duration: e.DurationSec}
			groups[k] = g
		}
		g.entries = append(g.entries, e)
	}

	for _, g := range groups {
		if len(g.entries) < 2 {
			continue
		}
		sort.Slice(g.entries, func(i, j int) bool {
			return g.entries[i].DurationSec < g.entries[j].DurationSec
		})
		// Agrupar por proximidad de duración (±2 s).
		var cluster []FileEntry
		flush := func() {
			if len(cluster) < 2 {
				return
			}
			uniqueHash := map[string]bool{}
			var paths []string
			for _, e := range cluster {
				paths = append(paths, e.RelPath)
				uniqueHash[e.SHA256] = true
			}
			if len(uniqueHash) == 1 && cluster[0].SHA256 != "" {
				return // duplicado exacto, ya reportado
			}
			r.NearDuplicates = append(r.NearDuplicates, NearDuplicate{
				Artist:      cluster[0].Artist,
				Title:       cluster[0].Title,
				Album:       cluster[0].Album,
				DurationSec: round2(cluster[0].DurationSec),
				Count:       len(cluster),
				Paths:       paths,
			})
		}
		for _, e := range g.entries {
			if len(cluster) == 0 || e.DurationSec-cluster[0].DurationSec <= 2.0 {
				cluster = append(cluster, e)
				continue
			}
			flush()
			cluster = []FileEntry{e}
		}
		flush()
	}
	sort.Slice(r.NearDuplicates, func(i, j int) bool {
		if r.NearDuplicates[i].Count != r.NearDuplicates[j].Count {
			return r.NearDuplicates[i].Count > r.NearDuplicates[j].Count
		}
		return r.NearDuplicates[i].Title < r.NearDuplicates[j].Title
	})
}

type releaseAcc struct {
	artist         string
	title          string
	tracks         int
	covers         int
	discNumbers    map[int]bool
	discTotal      int
	artistKeys     map[string]bool
	hasAlbumArtist bool
}

func computeAlbums(r *Report) {
	releases := map[string]*releaseAcc{}
	for _, e := range r.Files {
		if e.Album == "" {
			continue
		}
		artist := e.AlbumArtist
		if artist == "" {
			artist = e.Artist
		}
		k := normalize.Key(e.Album) + "\x00" + normalize.Key(artist)
		a := releases[k]
		if a == nil {
			a = &releaseAcc{
				artist: artist, title: e.Album,
				discNumbers: map[int]bool{}, artistKeys: map[string]bool{},
			}
			releases[k] = a
		}
		a.tracks++
		if e.HasCover {
			a.covers++
		}
		if e.AlbumArtist != "" {
			a.hasAlbumArtist = true
		}
		if e.Artist != "" {
			a.artistKeys[normalize.Key(e.Artist)] = true
		}
		if num, total, ok := normalize.ParseTrack(e.Disc); ok {
			a.discNumbers[num] = true
			if total > a.discTotal {
				a.discTotal = total
			}
		}
	}

	r.Releases.Distinct = len(releases)
	for _, a := range releases {
		// Estimación inicial. La app permite corregir el tipo con un override.
		switch {
		case a.tracks <= 1:
			r.Releases.Singles++
		case a.tracks <= 3:
			r.Releases.EPs++
		default:
			r.Releases.FullAlbums++
		}

		// Un álbum normal con muchos invitados no es un recopilatorio.
		// Solo lo es si el álbum pertenece a Various Artists o si no hay
		// album artist y las pistas son de tres o más artistas.
		if isVariousArtists(a.artist) || (!a.hasAlbumArtist && len(a.artistKeys) >= 3) {
			r.Releases.Compilations++
		}
		if a.discTotal > 1 || len(a.discNumbers) > 1 {
			r.Releases.MultiDisc++
		}
	}

	// Candidatos a merge: mismo artista, títulos parecidos.
	byArtist := map[string][]*releaseAcc{}
	for _, a := range releases {
		k := normalize.Key(a.artist)
		byArtist[k] = append(byArtist[k], a)
	}
	for _, list := range byArtist {
		if len(list) < 2 {
			continue
		}
		for i := 0; i < len(list); i++ {
			for j := i + 1; j < len(list); j++ {
				ka, kb := normalize.Key(list[i].title), normalize.Key(list[j].title)
				if ka == kb {
					continue
				}
				sim := similarity(ka, kb)
				if sim >= 0.85 {
					r.Releases.CandidateMerges = append(r.Releases.CandidateMerges, MergeCandidate{
						AlbumArtist: list[i].artist,
						A:           list[i].title,
						B:           list[j].title,
						Similarity:  round2(sim),
					})
				}
			}
		}
	}
	sort.Slice(r.Releases.CandidateMerges, func(i, j int) bool {
		return r.Releases.CandidateMerges[i].Similarity > r.Releases.CandidateMerges[j].Similarity
	})
	if len(r.Releases.CandidateMerges) > 100 {
		r.Releases.CandidateMerges = r.Releases.CandidateMerges[:100]
	}

	// Cobertura de carátulas.
	for _, e := range r.Files {
		if e.HasCover {
			r.Covers.WithCover++
			r.Covers.TotalBytes += int64(e.CoverBytes)
			if e.CoverFormat != "" {
				r.Covers.Formats[e.CoverFormat]++
			}
			if e.CoverWidth > 0 && e.CoverWidth < 300 {
				r.Covers.Tiny++
			}
			if e.CoverBytes > 2*1024*1024 {
				r.Covers.Large++
			}
		} else {
			r.Covers.WithoutCover++
		}
	}
}

func isVariousArtists(name string) bool {
	switch normalize.Key(name) {
	case "various artists", "various", "va", "vv aa", "v a":
		return true
	}
	return false
}

func computeFilenameMismatch(r *Report) {
	for _, e := range r.Files {
		if e.Title == "" {
			continue
		}
		base := filepath.Base(e.Path)
		name := strings.TrimSuffix(base, filepath.Ext(base))
		name = normalize.CleanTitle(name)
		if name == "" {
			continue
		}
		sim := similarity(normalize.Key(name), normalize.Key(e.Title))
		nameKey, titleKey := normalize.Key(name), normalize.Key(e.Title)
		truncated := nameKey != titleKey && titleKey != "" &&
			strings.Contains(" "+nameKey+" ", " "+titleKey+" ")
		if sim < 0.55 || truncated {
			r.FilenameMismatch = append(r.FilenameMismatch, Mismatch{
				Path: e.RelPath, Filename: base, Title: e.Title, Similarity: round2(sim),
			})
		}
	}
	sort.Slice(r.FilenameMismatch, func(i, j int) bool {
		return r.FilenameMismatch[i].Similarity < r.FilenameMismatch[j].Similarity
	})
	if len(r.FilenameMismatch) > 200 {
		r.FilenameMismatch = r.FilenameMismatch[:200]
	}
}

func computeProblemNames(r *Report) {
	artists := map[string]int{}
	albumNames := map[string]int{}
	for _, e := range r.Files {
		if e.Artist == "" || normalize.IsSuspicious(e.Artist) || normalize.Key(e.Artist) == "" {
			name := e.Artist
			if name == "" {
				name = "«sin artista»"
			}
			artists[name]++
		}
		if e.Album != "" && (normalize.IsSuspicious(e.Album) || normalize.Key(e.Album) == "") {
			albumNames[e.Album]++
		}
	}
	r.ProblemArtists = topNames(artists, 25)
	r.ProblemAlbums = topNames(albumNames, 25)
}

func topNames(m map[string]int, limit int) []NameCount {
	out := make([]NameCount, 0, len(m))
	for k, v := range m {
		out = append(out, NameCount{Name: k, Count: v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func classifyProblem(p string) string {
	switch {
	case strings.Contains(p, "mojibake"):
		return "mojibake_reparado"
	case strings.Contains(p, "utf8_en_latin1"):
		return "utf8_en_latin1"
	case strings.Contains(p, "utf8_invalido"):
		return "utf8_invalido"
	case strings.Contains(p, "encoding_desconocido"):
		return "encoding_desconocido"
	case strings.Contains(p, "truncada"):
		return "etiqueta_truncada"
	case strings.Contains(p, "concatenada"):
		return "etiqueta_concatenada"
	case strings.Contains(p, "sin frames"):
		return "sin_frames"
	case strings.Contains(p, "comprimido") || strings.Contains(p, "cifrado"):
		return "frame_comprimido_cifrado"
	case strings.Contains(p, "fuera de rango") || strings.Contains(p, "tamaño inválido"):
		return "frame_invalido"
	case strings.Contains(p, "synchsafe"):
		return "tamano_synchsafe_en_v23"
	case strings.Contains(p, "desconocida"):
		return "version_desconocida"
	default:
		return "otro"
	}
}

func similarity(a, b string) float64 {
	if a == b {
		return 1
	}
	ra, rb := []rune(a), []rune(b)
	if len(ra) == 0 || len(rb) == 0 {
		return 0
	}
	dist := levenshtein(ra, rb)
	max := len(ra)
	if len(rb) > max {
		max = len(rb)
	}
	return 1 - float64(dist)/float64(max)
}

func levenshtein(a, b []rune) int {
	prev := make([]int, len(b)+1)
	curr := make([]int, len(b)+1)
	for j := 0; j <= len(b); j++ {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		curr[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			curr[j] = min3(curr[j-1]+1, prev[j]+1, prev[j-1]+cost)
		}
		prev, curr = curr, prev
	}
	return prev[len(b)]
}

func min3(a, b, c int) int {
	if a < b {
		if a < c {
			return a
		}
		return c
	}
	if b < c {
		return b
	}
	return c
}

func relPath(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return rel
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func containsString(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

func round1(v float64) float64 { return float64(int(v*10+0.5)) / 10 }
func round2(v float64) float64 { return float64(int(v*100+0.5)) / 100 }
