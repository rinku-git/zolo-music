// Package syncer recorre una biblioteca local y la sincroniza con la API:
// hash, etiquetas, carátula, subida a B2 y registro en el catálogo.
package syncer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/fredyaranmx/musicapp/internal/apiclient"
	"github.com/fredyaranmx/musicapp/internal/art"
	"github.com/fredyaranmx/musicapp/internal/id3"
	"github.com/fredyaranmx/musicapp/internal/syncstate"
	"github.com/fredyaranmx/musicapp/pkg/manifest"
)

// API es la parte de apiclient que necesita el sincronizador.
type API interface {
	Check(ctx context.Context, hashes []string) (existing, missing []string, err error)
	PresignAudio(ctx context.Context, sha string, size int64) (*apiclient.Presign, error)
	PresignArt(ctx context.Context, sha, ext, contentType string, size int64) (*apiclient.Presign, error)
	Upload(ctx context.Context, rawURL string, data []byte, contentType string) error
	Complete(ctx context.Context, track manifest.Track) (apiclient.IngestResult, int, error)
}

// State es la persistencia local de progreso.
type State interface {
	Get(ctx context.Context, path string) (syncstate.FileState, bool, error)
	Set(ctx context.Context, st syncstate.FileState) error
}

// Options configura una sincronización.
type Options struct {
	Root         string
	API          API
	State        State
	Concurrency  int
	SkipExisting bool
	DryRun       bool
	Force        bool
	Limit        int

	OnStart   func(total int)
	OnFile    func(done, total int, res FileResult)
	OnWarning func(path string, err error)
}

// FileResult es el resultado de un archivo.
type FileResult struct {
	Path     string
	SHA256   string
	Bytes    int64
	Status   string // uploaded | linked | skipped | dry-run | error
	Existing bool
	Err      error
}

// Summary resume una sincronización.
type Summary struct {
	Files         int
	Uploaded      int
	Linked        int
	Skipped       int
	Errors        int
	BytesUploaded int64
	StartedAt     time.Time
	FinishedAt    time.Time
}

// Analysis es el resultado de leer un MP3 una sola vez.
type Analysis struct {
	Track   manifest.Track
	Audio   []byte
	Art     []byte
	ArtExt  string
	ArtMIME string
}

// Discover devuelve los MP3 de root, ordenados y sin directorios ocultos.
func Discover(root string) ([]string, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s no es un directorio", abs)
	}

	var files []string
	err = filepath.WalkDir(abs, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			if p != abs && strings.HasPrefix(d.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		if strings.EqualFold(filepath.Ext(p), ".mp3") {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

// Analyze lee un MP3 y construye el manifiesto de ingesta.
func Analyze(path string) (Analysis, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Analysis{}, err
	}
	res := id3.Parse(path, data)
	tag := res.MergedTag()

	tags := manifest.Tags{Version: res.VersionLabel()}
	if tag != nil {
		artist := tag.Artist
		if strings.TrimSpace(artist) == "" {
			artist = tag.AlbumArtist
		}
		tags.Title = tag.Title
		tags.Artist = artist
		tags.AlbumArtist = tag.AlbumArtist
		tags.Album = tag.Album
		tags.Date = tag.Date
		tags.Genre = tag.Genre
		tags.Composer = tag.Composer
		tags.Label = tag.Label
		tags.Track = tag.Track
		tags.Disc = tag.Disc
		tags.Comment = tag.Comment
		tags.TXXX = tag.TXXX
		tags.Problems = res.Problems
		for _, p := range tag.Pictures {
			tags.Pictures = append(tags.Pictures, manifest.Picture{
				MIME:        p.MIME,
				Type:        p.Type,
				Description: p.Description,
				Size:        len(p.Data),
			})
		}
	} else {
		tags.Problems = res.Problems
	}

	if strings.TrimSpace(tags.Title) == "" {
		return Analysis{}, errors.New("la etiqueta no tiene título")
	}
	if strings.TrimSpace(tags.Artist) == "" {
		return Analysis{}, errors.New("la etiqueta no tiene artista")
	}

	sum := sha256.Sum256(data)
	track := manifest.Track{
		SHA256: hex.EncodeToString(sum[:]),
		Path:   path,
		Size:   int64(len(data)),
		Tech: manifest.Tech{
			DurationSec: res.Audio.DurationSec,
			Bitrate:     res.Audio.Bitrate,
			SampleRate:  res.Audio.SampleRate,
			Channels:    res.Audio.Channels,
			VBR:         res.Audio.VBR,
		},
		Tags: tags,
	}

	var artData []byte
	var artExt, artMIME string
	if tag != nil {
		artData, artExt, artMIME = pickArt(tag.Pictures)
	}
	return Analysis{Track: track, Audio: data, Art: artData, ArtExt: artExt, ArtMIME: artMIME}, nil
}

// pickArt elige la carátula frontal de mayor tamaño, ignorando imágenes
// diminutas, gigantes o con formato no soportado.
func pickArt(pics []id3.Picture) (data []byte, ext, mime string) {
	best := -1
	for _, p := range pics {
		if len(p.Data) < 512 || len(p.Data) > 10<<20 {
			continue
		}
		info := art.Detect(p.Data)
		var e, m string
		switch info.Format {
		case "jpeg":
			e, m = ".jpg", "image/jpeg"
		case "png":
			e, m = ".png", "image/png"
		case "webp":
			e, m = ".webp", "image/webp"
		default:
			continue
		}
		if info.Width < 300 || info.Height < 300 {
			continue
		}
		score := len(p.Data)
		if p.Type == 3 { // front cover
			score += 1 << 30
		}
		if score > best {
			best = score
			data, ext, mime = p.Data, e, m
		}
	}
	return data, ext, mime
}

// Run ejecuta la sincronización.
func Run(ctx context.Context, opts Options) (Summary, error) {
	start := time.Now()
	if opts.Concurrency <= 0 {
		opts.Concurrency = 4
	}
	if !opts.DryRun && (opts.API == nil || opts.State == nil) {
		return Summary{}, errors.New("faltan API o estado local")
	}

	files, err := Discover(opts.Root)
	if err != nil {
		return Summary{}, err
	}
	if opts.Limit > 0 && len(files) > opts.Limit {
		files = files[:opts.Limit]
	}
	total := len(files)
	if opts.OnStart != nil {
		opts.OnStart(total)
	}

	summary := Summary{Files: total, StartedAt: start}
	r := &runner{opts: opts}

	if opts.DryRun {
		for i, path := range files {
			if ctx.Err() != nil {
				break
			}
			res := r.process(ctx, path)
			note(&summary, res)
			if opts.OnFile != nil {
				opts.OnFile(i+1, total, res)
			}
		}
		summary.FinishedAt = time.Now()
		return summary, ctx.Err()
	}

	jobs := make(chan string, len(files))
	for _, path := range files {
		jobs <- path
	}
	close(jobs)

	results := make(chan FileResult)
	var wg sync.WaitGroup
	wg.Add(opts.Concurrency)
	for i := 0; i < opts.Concurrency; i++ {
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case path, ok := <-jobs:
					if !ok {
						return
					}
					res := r.process(ctx, path)
					select {
					case results <- res:
					case <-ctx.Done():
						return
					}
				}
			}
		}()
	}
	go func() {
		wg.Wait()
		close(results)
	}()

	done := 0
	for res := range results {
		done++
		note(&summary, res)
		if opts.OnFile != nil {
			opts.OnFile(done, total, res)
		}
	}
	summary.FinishedAt = time.Now()
	return summary, ctx.Err()
}

func note(s *Summary, res FileResult) {
	switch res.Status {
	case "uploaded":
		s.Uploaded++
		s.BytesUploaded += res.Bytes
	case "linked":
		s.Linked++
	case "skipped":
		s.Skipped++
	case "error":
		s.Errors++
	}
}

type runner struct {
	opts Options
}

func (r *runner) process(ctx context.Context, path string) FileResult {
	res := FileResult{Path: path}
	info, err := os.Stat(path)
	if err != nil {
		return r.fail(ctx, res, err)
	}

	if !r.opts.Force && r.opts.State != nil {
		st, found, err := r.opts.State.Get(ctx, path)
		if err == nil && found && st.Size == info.Size() && st.MTime == info.ModTime().Unix() &&
			(st.Status == syncstate.StatusUploaded || st.Status == syncstate.StatusSkipped) {
			res.Status = "skipped"
			res.SHA256 = st.SHA256
			return res
		}
	}

	analysis, err := Analyze(path)
	if err != nil {
		return r.fail(ctx, res, err)
	}
	res.SHA256 = analysis.Track.SHA256
	res.Bytes = analysis.Track.Size

	if r.opts.DryRun {
		res.Status = "dry-run"
		return res
	}

	r.save(ctx, syncstate.FileState{
		Path: path, Size: info.Size(), MTime: info.ModTime().Unix(),
		SHA256: analysis.Track.SHA256, Status: syncstate.StatusUploading,
	})

	existing, _, err := r.opts.API.Check(ctx, []string{analysis.Track.SHA256})
	if err != nil {
		return r.fail(ctx, res, fmt.Errorf("check: %w", err))
	}
	alreadyInB2 := len(existing) == 1
	res.Existing = alreadyInB2

	uploaded := false
	if !alreadyInB2 || !r.opts.SkipExisting {
		presign, err := r.opts.API.PresignAudio(ctx, analysis.Track.SHA256, analysis.Track.Size)
		if err != nil {
			return r.fail(ctx, res, fmt.Errorf("presign audio: %w", err))
		}
		if err := r.opts.API.Upload(ctx, presign.URL, analysis.Audio, "audio/mpeg"); err != nil {
			return r.fail(ctx, res, fmt.Errorf("subir audio: %w", err))
		}
		uploaded = true
	}

	if len(analysis.Art) > 0 {
		artSum := sha256.Sum256(analysis.Art)
		artSHA := hex.EncodeToString(artSum[:])
		presign, err := r.opts.API.PresignArt(ctx, artSHA, analysis.ArtExt, analysis.ArtMIME, int64(len(analysis.Art)))
		if err != nil {
			r.warn(path, fmt.Errorf("presign carátula: %w", err))
		} else if err := r.opts.API.Upload(ctx, presign.URL, analysis.Art, analysis.ArtMIME); err != nil {
			r.warn(path, fmt.Errorf("subir carátula: %w", err))
		} else {
			analysis.Track.ArtKey = presign.Key
		}
	}

	result, _, err := r.opts.API.Complete(ctx, analysis.Track)
	if err != nil {
		return r.fail(ctx, res, fmt.Errorf("complete: %w", err))
	}
	res.Existing = result.Existing
	if uploaded {
		res.Status = "uploaded"
	} else {
		res.Status = "linked"
	}
	r.save(ctx, syncstate.FileState{
		Path: path, Size: info.Size(), MTime: info.ModTime().Unix(),
		SHA256: analysis.Track.SHA256, Status: syncstate.StatusUploaded,
	})
	return res
}

func (r *runner) fail(ctx context.Context, res FileResult, err error) FileResult {
	res.Status = "error"
	res.Err = err
	if !r.opts.DryRun && r.opts.State != nil {
		if info, statErr := os.Stat(res.Path); statErr == nil {
			r.save(ctx, syncstate.FileState{
				Path: res.Path, Size: info.Size(), MTime: info.ModTime().Unix(),
				SHA256: res.SHA256, Status: syncstate.StatusError, Error: err.Error(),
			})
		}
	}
	return res
}

func (r *runner) save(ctx context.Context, st syncstate.FileState) {
	if r.opts.State == nil {
		return
	}
	if err := r.opts.State.Set(ctx, st); err != nil {
		r.warn(st.Path, fmt.Errorf("guardar estado: %w", err))
	}
}

func (r *runner) warn(path string, err error) {
	if r.opts.OnWarning != nil {
		r.opts.OnWarning(path, err)
	}
}
