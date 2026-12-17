package storage

import (
	"regexp"
	"strings"
)

var (
	shaRe = regexp.MustCompile(`^[a-f0-9]{64}$`)
	extRe = regexp.MustCompile(`^\.(jpg|jpeg|png|webp)$`)
)

// ValidSHA comprueba que sea un SHA-256 en minúsculas.
func ValidSHA(sha string) bool { return shaRe.MatchString(sha) }

// AudioKey devuelve la clave inmutable del audio.
func AudioKey(sha string) string { return "audio/" + strings.ToLower(sha) + ".mp3" }

// RawArtKey devuelve la clave de la carátula original extraída.
func RawArtKey(sha, ext string) string {
	ext = strings.ToLower(ext)
	if !extRe.MatchString(ext) {
		ext = ".jpg"
	}
	return "art/raw/" + strings.ToLower(sha) + ext
}

// ReleaseArtKey devuelve la clave de una variante de carátula de edición.
func ReleaseArtKey(releaseID string, size int, ext string) string {
	ext = strings.ToLower(ext)
	if !extRe.MatchString(ext) {
		ext = ".jpg"
	}
	switch size {
	case 300, 600, 1200:
	default:
		size = 600
	}
	return "art/" + sanitizeSegment(releaseID) + "/" + itoa(size) + ext
}

// ArtistArtKey devuelve la clave inmutable de una variante de imagen de
// artista. El sha permite cachear la respuesta indefinidamente.
func ArtistArtKey(artistID, sha string, size int) string {
	if size != ArtistArtThumb && size != ArtistArtFull {
		size = ArtistArtThumb
	}
	return "art/artists/" + sanitizeSegment(artistID) + "/" + strings.ToLower(sha) + "-" + itoa(size) + ".jpg"
}

// Tamaños admitidos para la imagen de artista.
const (
	ArtistArtThumb = 320
	ArtistArtFull  = 1080
)

// AvatarKey devuelve la clave inmutable de la foto de perfil de un usuario.
func AvatarKey(userID, sha string) string {
	return "avatars/" + sanitizeSegment(userID) + "/" + strings.ToLower(sha) + ".jpg"
}

func sanitizeSegment(s string) string {
	s = strings.TrimSpace(s)
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "unknown"
	}
	return b.String()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
