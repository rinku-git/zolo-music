// Package manifest define los tipos JSON que comparten el CLI y la API durante
// la ingesta. Es el contrato estable entre ambos procesos.
package manifest

// Track es la unidad que el CLI envía a la API al registrar un archivo.
type Track struct {
	SHA256 string `json:"sha256"`
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	Tech   Tech   `json:"tech"`
	Tags   Tags   `json:"tags"`
	ArtKey string `json:"art_key,omitempty"`
}

// Tech resume los datos técnicos calculados durante la lectura del archivo.
type Tech struct {
	DurationSec float64 `json:"duration_sec"`
	Bitrate     int     `json:"bitrate_kbps"`
	SampleRate  int     `json:"sample_rate"`
	Channels    int     `json:"channels"`
	VBR         bool    `json:"vbr"`
}

// Tags es el volcado crudo y decodificado de la etiqueta. Se guarda tal cual en
// la columna raw_tags para poder reprocesar sin volver a leer el audio.
type Tags struct {
	Version     string            `json:"version"`
	Title       string            `json:"title,omitempty"`
	Artist      string            `json:"artist,omitempty"`
	AlbumArtist string            `json:"album_artist,omitempty"`
	Album       string            `json:"album,omitempty"`
	Date        string            `json:"date,omitempty"`
	Genre       string            `json:"genre,omitempty"`
	Composer    string            `json:"composer,omitempty"`
	Label       string            `json:"label,omitempty"`
	Track       string            `json:"track,omitempty"`
	Disc        string            `json:"disc,omitempty"`
	Comment     string            `json:"comment,omitempty"`
	TXXX        map[string]string `json:"txxx,omitempty"`
	Pictures    []Picture         `json:"pictures,omitempty"`
	Problems    []string          `json:"problems,omitempty"`
}

// Picture describe una carátula sin incluir los bytes (que van a B2 aparte).
type Picture struct {
	MIME        string `json:"mime"`
	Type        byte   `json:"type"`
	Description string `json:"description,omitempty"`
	Size        int    `json:"size"`
}
