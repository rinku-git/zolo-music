package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Parámetros de Argon2id. Se guardan dentro del hash PHC, así que se pueden
// subir en el futuro sin invalidar contraseñas existentes.
const (
	argonMemory      = 64 * 1024 // KiB
	argonIterations  = 3
	argonParallelism = 2
	argonSaltLength  = 16
	argonKeyLength   = 32
)

// ErrPasswordHash inválido o corrupto.
var ErrPasswordHash = errors.New("hash de contraseña inválido")

// HashPassword produce un hash Argon2id en formato PHC.
func HashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, argonIterations, argonMemory, argonParallelism, argonKeyLength)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		argonMemory,
		argonIterations,
		argonParallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

// VerifyPassword compara una contraseña con un hash PHC en tiempo constante.
func VerifyPassword(encoded, password string) (bool, error) {
	params, salt, expected, err := parsePHC(encoded)
	if err != nil {
		return false, err
	}
	actual := argon2.IDKey([]byte(password), salt, params.iterations, params.memory, params.parallelism, uint32(len(expected)))
	return subtle.ConstantTimeCompare(actual, expected) == 1, nil
}

// NeedsRehash indica si el hash usa parámetros distintos a los actuales.
func NeedsRehash(encoded string) bool {
	params, _, _, err := parsePHC(encoded)
	if err != nil {
		return true
	}
	return params.memory != argonMemory || params.iterations != argonIterations || params.parallelism != argonParallelism
}

type phcParams struct {
	memory      uint32
	iterations  uint32
	parallelism uint8
}

func parsePHC(encoded string) (phcParams, []byte, []byte, error) {
	var p phcParams
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return p, nil, nil, ErrPasswordHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return p, nil, nil, ErrPasswordHash
	}
	var pStr string
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%s", &p.memory, &p.iterations, &pStr); err != nil {
		return p, nil, nil, ErrPasswordHash
	}
	parallelism, err := strconv.ParseUint(pStr, 10, 8)
	if err != nil {
		return p, nil, nil, ErrPasswordHash
	}
	p.parallelism = uint8(parallelism)
	if p.memory == 0 || p.iterations == 0 || p.parallelism == 0 {
		return p, nil, nil, ErrPasswordHash
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < 8 {
		return p, nil, nil, ErrPasswordHash
	}
	key, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(key) < 16 {
		return p, nil, nil, ErrPasswordHash
	}
	return p, salt, key, nil
}

// ValidatePassword aplica la política mínima. Sin límite superior absurdo:
// Argon2id ya cuesta lo mismo con una frase larga.
func ValidatePassword(password string) error {
	if len(password) < 12 {
		return ErrWeakPassword
	}
	return nil
}

const passwordAlphabet = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// GeneratePassword crea una contraseña temporal de 20 caracteres.
func GeneratePassword() (string, error) {
	out := make([]byte, 20)
	randBytes := make([]byte, len(out))
	if _, err := rand.Read(randBytes); err != nil {
		return "", err
	}
	for i, b := range randBytes {
		out[i] = passwordAlphabet[int(b)%len(passwordAlphabet)]
	}
	return string(out), nil
}
