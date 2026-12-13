// Package normalize contiene las reglas de limpieza y normalización de
// metadatos. Son funciones puras y testables: la misma entrada produce siempre
// la misma salida.
//
// Filosofía: nunca destruir información de forma irreversible sin dejar rastro.
// El texto original vive en raw_tags; aquí solo producimos una vista canónica
// para búsqueda y agrupación.
package normalize

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// DefaultArtistExceptions son nombres que contienen separadores pero son un
// único artista. La lista crece con los datos reales.
var DefaultArtistExceptions = []string{
	"AC/DC",
	"Simon & Garfunkel",
	"Earth, Wind & Fire",
	"Crosby, Stills & Nash",
	"Crosby, Stills, Nash & Young",
	"Hall & Oates",
	"Florence + The Machine",
	"Guns N' Roses",
	"Jay-Z",
	"A Tribe Called Quest",
	"Sly & The Family Stone",
	"Kool & The Gang",
	"Tears for Fears",
	"Nick Cave & The Bad Seeds",
	"Tom Petty and the Heartbreakers",
}

var (
	multiSpaceRe = regexp.MustCompile(`\s+`)
	extRe        = regexp.MustCompile(`(?i)\.(mp3|m4a|flac|ogg|oga|opus|wav|aiff?|wma)$`)
	leadingNumRe = regexp.MustCompile(`^\s*\d{1,3}\s*[\s._\-–]+\s*`)
	yearRe       = regexp.MustCompile(`\b(19|20)\d{2}\b`)
	digitsRe     = regexp.MustCompile(`^\d+$`)

	bracketJunkRe = regexp.MustCompile(`(?i)\s*[\(\[（]\s*(?:` +
		`official\s*(?:music\s*)?video|official\s*audio|official\s*lyric[s]?\s*video|` +
		`lyric[s]?|hd|hq|4k|full\s*hd|remaster(?:ed)?(?:\s*\d{4})?|` +
		`explicit|clean|mono|stereo|digital\s*remaster(?:ed)?|deluxe(?:\s*edition)?` +
		`)\s*[\)\]）]`)

	artistSplitRe = regexp.MustCompile(`(?i)\s*(?:;|\x00|\sfeat\.?\s|\sft\.?\s|\sfeaturing\s|\svs\.?\s|\s&\s|\sx\s|\s/\s|,\s)\s*`)

	// BOM, zero-width space/joiners, soft hyphen y marcas de dirección.
	invisibleRe = regexp.MustCompile(`[\x{00AD}\x{200B}-\x{200F}\x{202A}-\x{202E}\x{2060}-\x{2064}\x{FEFF}]`)
)

func stripInvisible(s string) string {
	return invisibleRe.ReplaceAllString(s, "")
}

// NFC aplica normalización Unicode NFC y limpia espacios.
func NFC(s string) string {
	return multiSpaceRe.ReplaceAllString(strings.TrimSpace(norm.NFC.String(s)), " ")
}

// CleanTitle limpia el nombre de un archivo para extraer un título aproximado.
// No debe usarse sobre títulos que vienen de una etiqueta: elimina números
// iniciales ("200 COPAS" quedaría "COPAS").
func CleanTitle(s string) string {
	s = extRe.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "_", " ")
	s = bracketJunkRe.ReplaceAllString(s, "")
	s = leadingNumRe.ReplaceAllString(s, "")
	s = NFC(stripInvisible(s))
	return strings.Trim(s, " -–—.")
}

// CleanTagTitle conserva el título tal como lo escribió el sello; solo elimina
// caracteres invisibles (BOM, zero-width) y normaliza espacios.
func CleanTagTitle(s string) string {
	return NFC(stripInvisible(s))
}

// CleanName limpia un nombre de artista/álbum sin eliminar información.
func CleanName(s string) string {
	return NFC(stripInvisible(strings.ReplaceAll(s, "\x00", " ")))
}

// Key produce una clave de comparación: minúsculas, sin acentos, sin
// puntuación. Útil para deduplicar y agrupar.
func Key(s string) string {
	s = norm.NFD.String(strings.ToLower(s))
	var b strings.Builder
	lastSpace := true
	for _, r := range s {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastSpace = false
			continue
		}
		if !lastSpace {
			b.WriteByte(' ')
			lastSpace = true
		}
	}
	return strings.TrimSpace(b.String())
}

// SplitArtists separa una cadena de artistas usando separadores habituales y
// protegiendo las excepciones conocidas.
func SplitArtists(s string) []string {
	return SplitArtistsWith(s, DefaultArtistExceptions)
}

// SplitArtistsWith es como SplitArtists pero con una lista de excepciones.
func SplitArtistsWith(s string, exceptions []string) []string {
	s = strings.TrimSpace(extRe.ReplaceAllString(s, ""))
	if s == "" {
		return nil
	}

	// Proteger excepciones con tokens que no contengan separadores.
	protected := s
	type restore struct{ token, original string }
	var restores []restore
	for i, exc := range exceptions {
		re, err := regexp.Compile(`(?i)` + regexp.QuoteMeta(exc))
		if err != nil {
			continue
		}
		if !re.MatchString(protected) {
			continue
		}
		token := "\x01" + strconv.Itoa(i) + "\x01"
		protected = re.ReplaceAllString(protected, token)
		restores = append(restores, restore{token: token, original: exc})
	}

	parts := artistSplitRe.Split(protected, -1)
	seen := map[string]bool{}
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		for _, r := range restores {
			p = strings.ReplaceAll(p, r.token, r.original)
		}
		p = CleanName(p)
		k := strings.ToLower(p)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, p)
	}
	return out
}

// ParseTrack interpreta "03/12", "3", "03 of 12". Devuelve ok=false si no hay
// un número reconocible.
func ParseTrack(s string) (num, total int, ok bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, 0, false
	}
	lower := strings.ToLower(s)
	lower = strings.ReplaceAll(lower, "of", "/")
	if i := strings.IndexAny(lower, "/-"); i > 0 {
		n, err1 := strconv.Atoi(strings.TrimSpace(lower[:i]))
		t, err2 := strconv.Atoi(strings.TrimSpace(lower[i+1:]))
		if err1 == nil && n > 0 {
			if err2 == nil && t >= n {
				return n, t, true
			}
			return n, 0, true
		}
	}
	if digitsRe.MatchString(lower) {
		n, err := strconv.Atoi(lower)
		if err == nil && n > 0 {
			return n, 0, true
		}
	}
	return 0, 0, false
}

// ParseYear extrae un año de 4 dígitos de una fecha ID3.
func ParseYear(s string) (int, bool) {
	if m := yearRe.FindString(s); m != "" {
		if y, err := strconv.Atoi(m); err == nil {
			return y, true
		}
	}
	return 0, false
}

// Genre resuelve un género numérico ID3 a su nombre, o limpia uno textual.
func Genre(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if digitsRe.MatchString(s) {
		if id, err := strconv.Atoi(s); err == nil {
			if name := GenreByID(id); name != "" {
				return name
			}
		}
	}
	// Algunos escritores usan "(17)" o "17 Rock".
	if id, rest, ok := parseNumericPrefix(s); ok {
		if name := GenreByID(id); name != "" {
			if rest == "" {
				return name
			}
			return name + " / " + CleanName(rest)
		}
	}
	return CleanName(s)
}

func parseNumericPrefix(s string) (int, string, bool) {
	open := strings.IndexByte(s, '(')
	if open < 0 {
		return 0, "", false
	}
	close := strings.IndexByte(s[open:], ')')
	if close < 0 {
		return 0, "", false
	}
	inner := s[open+1 : open+close]
	id, err := strconv.Atoi(strings.TrimSpace(inner))
	if err != nil {
		return 0, "", false
	}
	rest := strings.TrimSpace(s[:open] + " " + s[open+close+1:])
	return id, rest, true
}

// IsSuspicious marca valores que probablemente necesitan revisión humana.
func IsSuspicious(s string) bool {
	if s == "" {
		return false
	}
	if s != strings.TrimSpace(s) {
		return true
	}
	if strings.Contains(s, "  ") {
		return true
	}
	if strings.ContainsAny(s, "ÃÂ\u0080\u009f") {
		return true
	}
	if strings.ContainsRune(s, '\x00') {
		return true
	}
	return false
}

// SortedKeys devuelve las claves ordenadas de un mapa de conteos.
func SortedKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
