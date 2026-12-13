package audit

import (
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"sort"
	"strings"
	"time"
)

// Report es el resultado completo de una auditoría de metadatos.
type Report struct {
	GeneratedAt      time.Time          `json:"generated_at"`
	Root             string             `json:"root"`
	HashEnabled      bool               `json:"hash_enabled"`
	Totals           Totals             `json:"totals"`
	ID3Versions      map[string]int     `json:"id3_versions"`
	FieldPresence    map[string]int     `json:"field_presence"`
	FieldPresencePct map[string]float64 `json:"field_presence_pct"`
	ProblemCounts    map[string]int     `json:"problem_counts"`
	ProblemExamples  []Example          `json:"problem_examples"`
	Suspicious       []Example          `json:"suspicious_values"`
	Duplicates       []DuplicateGroup   `json:"duplicates"`
	NearDuplicates   []NearDuplicate    `json:"near_duplicates"`
	Releases         ReleaseStats       `json:"releases"`
	Covers           CoverStats         `json:"covers"`
	FilenameMismatch []Mismatch         `json:"filename_mismatches"`
	ProblemArtists   []NameCount        `json:"problem_artists"`
	ProblemAlbums    []NameCount        `json:"problem_albums"`
	Files            []FileEntry        `json:"files"`
}

// Totals resume el inventario.
type Totals struct {
	Files       int     `json:"files"`
	SizeBytes   int64   `json:"size_bytes"`
	DurationSec float64 `json:"duration_sec"`
	WithTags    int     `json:"with_tags"`
	WithoutTags int     `json:"without_tags"`
	WithCover   int     `json:"with_cover"`
}

// FileEntry es el resumen por archivo que aparece en el informe.
type FileEntry struct {
	Path             string   `json:"path"`
	RelPath          string   `json:"rel_path"`
	Size             int64    `json:"size"`
	SHA256           string   `json:"sha256,omitempty"`
	ID3Version       string   `json:"id3_version"`
	Title            string   `json:"title,omitempty"`
	Artist           string   `json:"artist,omitempty"`
	Album            string   `json:"album,omitempty"`
	AlbumArtist      string   `json:"album_artist,omitempty"`
	Track            string   `json:"track,omitempty"`
	Disc             string   `json:"disc,omitempty"`
	Year             string   `json:"year,omitempty"`
	Genre            string   `json:"genre,omitempty"`
	Composer         string   `json:"composer,omitempty"`
	Label            string   `json:"label,omitempty"`
	HasCover         bool     `json:"has_cover"`
	CoverFormat      string   `json:"cover_format,omitempty"`
	CoverWidth       int      `json:"cover_width,omitempty"`
	CoverHeight      int      `json:"cover_height,omitempty"`
	CoverBytes       int      `json:"cover_bytes,omitempty"`
	DurationSec      float64  `json:"duration_sec,omitempty"`
	Bitrate          int      `json:"bitrate_kbps,omitempty"`
	SampleRate       int      `json:"sample_rate,omitempty"`
	Channels         int      `json:"channels,omitempty"`
	VBR              bool     `json:"vbr"`
	Problems         []string `json:"problems,omitempty"`
	SuspiciousFields []string `json:"suspicious_fields,omitempty"`
}

// Example es un caso concreto de un problema.
type Example struct {
	Path    string `json:"path"`
	Field   string `json:"field,omitempty"`
	Problem string `json:"problem"`
	Value   string `json:"value,omitempty"`
}

// DuplicateGroup agrupa archivos con el mismo SHA-256.
type DuplicateGroup struct {
	SHA256    string   `json:"sha256"`
	SizeBytes int64    `json:"size_bytes"`
	Count     int      `json:"count"`
	Paths     []string `json:"paths"`
}

// NearDuplicate agrupa grabaciones probablemente iguales con distinto archivo.
type NearDuplicate struct {
	Artist      string   `json:"artist"`
	Title       string   `json:"title"`
	Album       string   `json:"album,omitempty"`
	DurationSec float64  `json:"duration_sec"`
	Count       int      `json:"count"`
	Paths       []string `json:"paths"`
}

// ReleaseStats resume la agrupación de ediciones (álbumes, singles, EPs).
type ReleaseStats struct {
	Distinct        int              `json:"distinct"`
	FullAlbums      int              `json:"full_albums"` // 4+ pistas
	EPs             int              `json:"eps"`         // 2–3 pistas
	Singles         int              `json:"singles"`     // 1 pista
	Compilations    int              `json:"compilations"`
	MultiDisc       int              `json:"multi_disc"`
	CandidateMerges []MergeCandidate `json:"candidate_merges"`
}

// MergeCandidate es un par de álbumes que probablemente deberían unirse.
type MergeCandidate struct {
	AlbumArtist string  `json:"album_artist"`
	A           string  `json:"a"`
	B           string  `json:"b"`
	Similarity  float64 `json:"similarity"`
}

// CoverStats resume la calidad de las carátulas.
type CoverStats struct {
	WithCover    int            `json:"with_cover"`
	WithoutCover int            `json:"without_cover"`
	Tiny         int            `json:"tiny"`
	Large        int            `json:"large"`
	TotalBytes   int64          `json:"total_bytes"`
	Formats      map[string]int `json:"formats"`
}

// Mismatch compara el nombre de archivo con la etiqueta de título.
type Mismatch struct {
	Path       string  `json:"path"`
	Filename   string  `json:"filename"`
	Title      string  `json:"title"`
	Similarity float64 `json:"similarity"`
}

// NameCount es un nombre con su frecuencia.
type NameCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// WriteJSON escribe el informe como JSON indentado.
func WriteJSON(path string, r *Report) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

// WriteHTML escribe un informe autocontenido.
func WriteHTML(path string, r *Report) error {
	data := prepareView(r)
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := htmlReport.Execute(f, data); err != nil {
		return err
	}
	return nil
}

type kv struct {
	Key   string
	Count int
	Pct   float64
}

type fieldRow struct {
	Name     string
	Count    int
	Pct      float64
	BarStyle string
}

type htmlData struct {
	R            *Report
	Generated    string
	Versions     []kv
	Fields       []fieldRow
	Problems     []kv
	TotalSize    string
	TotalDur     string
	TaggedPct    float64
	CoverPct     float64
	FilesShown   int
	FilesLimited bool
}

func prepareView(r *Report) htmlData {
	d := htmlData{
		R:         r,
		Generated: r.GeneratedAt.Format("2006-01-02 15:04"),
		TotalSize: humanBytes(r.Totals.SizeBytes),
		TotalDur:  humanDuration(r.Totals.DurationSec),
	}
	if r.Totals.Files > 0 {
		d.TaggedPct = float64(r.Totals.WithTags) / float64(r.Totals.Files) * 100
		d.CoverPct = float64(r.Totals.WithCover) / float64(r.Totals.Files) * 100
	}
	for _, k := range sortedKeys(r.ID3Versions) {
		d.Versions = append(d.Versions, kv{Key: k, Count: r.ID3Versions[k]})
	}
	for _, k := range fieldOrder {
		pct := r.FieldPresencePct[k]
		d.Fields = append(d.Fields, fieldRow{
			Name:     fieldLabel(k),
			Count:    r.FieldPresence[k],
			Pct:      pct,
			BarStyle: fmt.Sprintf("width:%.1f%%", pct),
		})
	}
	for _, k := range sortedKeys(r.ProblemCounts) {
		d.Problems = append(d.Problems, kv{Key: k, Count: r.ProblemCounts[k]})
	}
	d.FilesShown = len(r.Files)
	if d.FilesShown > maxHTMLFiles {
		d.FilesShown = maxHTMLFiles
		d.FilesLimited = true
	}
	return d
}

const maxHTMLFiles = 2000

var fieldOrder = []string{
	"title", "artist", "album", "album_artist", "track", "disc",
	"year", "genre", "composer", "label", "cover",
}

func fieldLabel(k string) string {
	switch k {
	case "album_artist":
		return "album artist"
	default:
		return k
	}
}

func sortedKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for x := n / unit; x >= unit; x /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

func humanDuration(sec float64) string {
	if sec < 60 {
		return fmt.Sprintf("%.0f s", sec)
	}
	total := int(sec)
	h := total / 3600
	m := (total % 3600) / 60
	if h > 0 {
		return fmt.Sprintf("%d h %d min", h, m)
	}
	return fmt.Sprintf("%d min", m)
}

func pct(v float64) string { return fmt.Sprintf("%.1f%%", v) }

func joinProblems(v []string) string { return strings.Join(v, ", ") }

var htmlReport = template.Must(template.New("report").Funcs(template.FuncMap{
	"bytes": humanBytes,
	"dur":   humanDuration,
	"pct":   pct,
	"join":  joinProblems,
	"mul": func(a, b float64) float64 {
		return a * b
	},
}).Parse(reportTemplate))

const reportTemplate = `<!doctype html>
<html lang="es">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>MusicApp · Informe de metadatos</title>
<style>
  :root { --bg:#0f1115; --card:#171a21; --line:#272c36; --text:#e6e8ec; --muted:#9aa3b2;
          --accent:#6ea8fe; --ok:#3ddc97; --warn:#ffb454; --bad:#ff6b6b; }
  * { box-sizing:border-box; }
  body { margin:0; padding:32px; background:var(--bg); color:var(--text);
         font:14px/1.5 -apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif; }
  h1 { font-size:22px; margin:0 0 4px; }
  h2 { font-size:16px; margin:0 0 12px; }
  .sub { color:var(--muted); margin-bottom:24px; }
  .grid { display:grid; gap:16px; grid-template-columns:repeat(auto-fit,minmax(260px,1fr)); }
  .card { background:var(--card); border:1px solid var(--line); border-radius:10px; padding:18px; }
  .cards { display:grid; gap:16px; grid-template-columns:repeat(auto-fit,minmax(150px,1fr)); margin-bottom:16px; }
  .metric { background:var(--card); border:1px solid var(--line); border-radius:10px; padding:16px; }
  .metric .label { color:var(--muted); font-size:12px; text-transform:uppercase; letter-spacing:.06em; }
  .metric .value { font-size:24px; font-weight:600; margin-top:4px; }
  .metric .hint { color:var(--muted); font-size:12px; margin-top:2px; }
  table { width:100%; border-collapse:collapse; }
  th,td { text-align:left; padding:8px 10px; border-bottom:1px solid var(--line); vertical-align:top; }
  th { color:var(--muted); font-weight:500; font-size:12px; text-transform:uppercase; letter-spacing:.05em; }
  tr:last-child td { border-bottom:none; }
  code, .mono { font-family:ui-monospace,SFMono-Regular,Consolas,monospace; font-size:12px; }
  .bar { height:6px; background:var(--line); border-radius:3px; overflow:hidden; margin-top:6px; }
  .bar > i { display:block; height:100%; background:var(--accent); }
  .ok { color:var(--ok); } .warn { color:var(--warn); } .bad { color:var(--bad); }
  .muted { color:var(--muted); }
  .scroll { max-height:420px; overflow:auto; }
  .empty { color:var(--muted); font-style:italic; }
  section { margin-bottom:16px; }
  .pill { display:inline-block; padding:1px 8px; border-radius:999px; background:var(--line); font-size:12px; }
</style>
</head>
<body>
<h1>Informe de metadatos</h1>
<div class="sub mono">{{.R.Root}} · generado {{.Generated}}{{if not .R.HashEnabled}} · sin SHA-256{{end}}</div>

<div class="cards">
  <div class="metric"><div class="label">Archivos</div><div class="value">{{.R.Totals.Files}}</div></div>
  <div class="metric"><div class="label">Tamaño</div><div class="value">{{.TotalSize}}</div></div>
  <div class="metric"><div class="label">Duración</div><div class="value">{{.TotalDur}}</div></div>
  <div class="metric"><div class="label">Con etiqueta</div><div class="value">{{.R.Totals.WithTags}}</div><div class="hint">{{pct .TaggedPct}}</div></div>
  <div class="metric"><div class="label">Con carátula</div><div class="value">{{.R.Totals.WithCover}}</div><div class="hint">{{pct .CoverPct}}</div></div>
</div>

<section class="card">
  <h2>Versiones de ID3</h2>
  {{if .Versions}}
  <table><thead><tr><th>Versión</th><th>Archivos</th></tr></thead><tbody>
  {{range .Versions}}<tr><td class="mono">{{.Key}}</td><td>{{.Count}}</td></tr>{{end}}
  </tbody></table>
  {{else}}<p class="empty">Sin archivos.</p>{{end}}
</section>

<section class="card">
  <h2>Presencia por campo</h2>
  <table><thead><tr><th>Campo</th><th style="width:60%">Cobertura</th><th>Archivos</th></tr></thead><tbody>
  {{range .Fields}}<tr>
    <td>{{.Name}}</td>
    <td><div class="bar"><i style="{{.BarStyle}}"></i></div></td>
    <td class="mono">{{.Count}} <span class="muted">({{pct .Pct}})</span></td>
  </tr>{{end}}
  </tbody></table>
</section>

<div class="grid">
  <section class="card">
    <h2>Problemas de parsing</h2>
    {{if .Problems}}
    <table><thead><tr><th>Problema</th><th>Casos</th></tr></thead><tbody>
    {{range .Problems}}<tr><td class="mono">{{.Key}}</td><td>{{.Count}}</td></tr>{{end}}
    </tbody></table>
    {{else}}<p class="empty">Sin problemas detectados.</p>{{end}}
  </section>

  <section class="card">
    <h2>Carátulas</h2>
    <table><tbody>
      <tr><td>Con carátula</td><td class="mono">{{.R.Covers.WithCover}}</td></tr>
      <tr><td>Sin carátula</td><td class="mono">{{.R.Covers.WithoutCover}}</td></tr>
      <tr><td>Diminutas (&lt;300 px)</td><td class="mono warn">{{.R.Covers.Tiny}}</td></tr>
      <tr><td>Grandes (&gt;2 MB)</td><td class="mono warn">{{.R.Covers.Large}}</td></tr>
      <tr><td>Peso total</td><td class="mono">{{bytes .R.Covers.TotalBytes}}</td></tr>
    </tbody></table>
    {{if .R.Covers.Formats}}
    <p class="muted" style="margin-top:12px">Formatos:
      {{range $k, $v := .R.Covers.Formats}}<span class="pill">{{$k}}: {{$v}}</span> {{end}}
    </p>
    {{end}}
  </section>
</div>

<div class="grid">
  <section class="card">
    <h2>Ediciones</h2>
    <table><tbody>
      <tr><td>Distintas</td><td class="mono">{{.R.Releases.Distinct}}</td></tr>
      <tr><td>Álbumes (4+ pistas)</td><td class="mono">{{.R.Releases.FullAlbums}}</td></tr>
      <tr><td>EPs (2–3 pistas)</td><td class="mono">{{.R.Releases.EPs}}</td></tr>
      <tr><td>Singles (1 pista)</td><td class="mono">{{.R.Releases.Singles}}</td></tr>
      <tr><td>Compilaciones</td><td class="mono">{{.R.Releases.Compilations}}</td></tr>
      <tr><td>Multi-disco</td><td class="mono">{{.R.Releases.MultiDisc}}</td></tr>
      <tr><td>Candidatos a merge</td><td class="mono warn">{{len .R.Releases.CandidateMerges}}</td></tr>
    </tbody></table>
    <p class="muted" style="margin-top:8px">Heurística: 1 pista → single, 2–3 → EP, 4+ → álbum. Editable en la app.</p>
  </section>

  <section class="card">
    <h2>Duplicados exactos</h2>
    {{if .R.Duplicates}}
    <div class="scroll"><table><thead><tr><th>Hash</th><th>Copias</th></tr></thead><tbody>
    {{range .R.Duplicates}}<tr><td class="mono">{{printf "%.12s" .SHA256}}…</td><td>{{.Count}}</td></tr>{{end}}
    </tbody></table></div>
    {{else}}<p class="empty">Ninguno.</p>{{end}}
    <h2 style="margin-top:20px">Casi duplicados</h2>
    {{if .R.NearDuplicates}}
    <div class="scroll"><table><thead><tr><th>Artista · Título</th><th>Dur.</th><th>Copias</th></tr></thead><tbody>
    {{range .R.NearDuplicates}}<tr><td>{{.Artist}} · {{.Title}}</td><td class="mono">{{printf "%.0f" .DurationSec}}s</td><td>{{.Count}}</td></tr>{{end}}
    </tbody></table></div>
    {{else}}<p class="empty">Ninguno.</p>{{end}}
  </section>
</div>

{{if .R.Releases.CandidateMerges}}
<section class="card">
  <h2>Ediciones candidatas a unir</h2>
  <table><thead><tr><th>Artista</th><th>A</th><th>B</th><th>Similitud</th></tr></thead><tbody>
  {{range .R.Releases.CandidateMerges}}<tr>
    <td>{{.AlbumArtist}}</td><td>{{.A}}</td><td>{{.B}}</td>
    <td class="mono">{{printf "%.0f%%" (mul .Similarity 100)}}</td>
  </tr>{{end}}
  </tbody></table>
</section>
{{end}}

{{if .R.Suspicious}}
<section class="card">
  <h2>Valores sospechosos ({{len .R.Suspicious}})</h2>
  <div class="scroll"><table><thead><tr><th>Archivo</th><th>Campo</th><th>Valor</th></tr></thead><tbody>
  {{range .R.Suspicious}}<tr>
    <td class="mono">{{.Path}}</td><td>{{.Field}}</td><td class="mono bad">{{.Value}}</td>
  </tr>{{end}}
  </tbody></table></div>
</section>
{{end}}

{{if .R.FilenameMismatch}}
<section class="card">
  <h2>Nombre de archivo vs etiqueta</h2>
  <div class="scroll"><table><thead><tr><th>Archivo</th><th>Título</th><th>Similitud</th></tr></thead><tbody>
  {{range .R.FilenameMismatch}}<tr>
    <td class="mono">{{.Filename}}</td><td>{{.Title}}</td>
    <td class="mono warn">{{printf "%.0f%%" (mul .Similarity 100)}}</td>
  </tr>{{end}}
  </tbody></table></div>
</section>
{{end}}

<div class="grid">
  <section class="card">
    <h2>Artistas problemáticos</h2>
    {{if .R.ProblemArtists}}
    <table><thead><tr><th>Nombre</th><th>Casos</th></tr></thead><tbody>
    {{range .R.ProblemArtists}}<tr><td class="mono">{{.Name}}</td><td>{{.Count}}</td></tr>{{end}}
    </tbody></table>
    {{else}}<p class="empty">Ninguno.</p>{{end}}
  </section>
  <section class="card">
    <h2>Álbumes problemáticos</h2>
    {{if .R.ProblemAlbums}}
    <table><thead><tr><th>Nombre</th><th>Casos</th></tr></thead><tbody>
    {{range .R.ProblemAlbums}}<tr><td class="mono">{{.Name}}</td><td>{{.Count}}</td></tr>{{end}}
    </tbody></table>
    {{else}}<p class="empty">Ninguno.</p>{{end}}
  </section>
</div>

<section class="card">
  <h2>Archivos ({{.FilesShown}}{{if .FilesLimited}} de {{.R.Totals.Files}}{{end}})</h2>
  {{if .FilesLimited}}<p class="muted">Vista limitada a {{.FilesShown}} filas. El JSON contiene todos los archivos.</p>{{end}}
  <div class="scroll"><table>
    <thead><tr>
      <th>Archivo</th><th>ID3</th><th>Artista</th><th>Álbum</th><th>Título</th>
      <th>Pista</th><th>Año</th><th>Dur.</th><th>Cover</th><th>Problemas</th>
    </tr></thead><tbody>
    {{range $i, $f := .R.Files}}{{if lt $i $.FilesShown}}<tr>
      <td class="mono">{{$f.RelPath}}</td>
      <td class="mono">{{$f.ID3Version}}</td>
      <td>{{$f.Artist}}</td>
      <td>{{$f.Album}}</td>
      <td>{{$f.Title}}</td>
      <td class="mono">{{$f.Track}}</td>
      <td class="mono">{{$f.Year}}</td>
      <td class="mono">{{printf "%.0f" $f.DurationSec}}s</td>
      <td class="mono">{{if $f.HasCover}}{{if lt $f.CoverWidth 300}}<span class="warn">{{$f.CoverWidth}}px</span>{{else}}{{$f.CoverWidth}}px{{end}}{{else}}<span class="bad">no</span>{{end}}</td>
      <td class="mono">{{join $f.Problems}}</td>
    </tr>{{end}}{{end}}
  </tbody></table></div>
</section>

<p class="muted" style="margin-top:24px">
  Generado por <span class="mono">musicapp-sync scan</span> · MusicApp
</p>
</body>
</html>
`
