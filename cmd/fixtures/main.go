// Comando fixtures genera MP3 sintéticos para probar el parser y el informe.
//
//	go run ./cmd/fixtures [-out testdata/mp3]
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/fredyaranmx/musicapp/internal/testutil"
)

func main() {
	out := flag.String("out", filepath.Join("testdata", "mp3"), "directorio de salida")
	flag.Parse()

	if err := os.MkdirAll(*out, 0o755); err != nil {
		fatal(err)
	}

	type fixture struct {
		name string
		data []byte
	}

	text := func(id, value string, enc byte) testutil.TextFrame {
		return testutil.TextFrame{ID: id, Value: value, Encoding: enc}
	}
	makeFile := func(frames []testutil.TextFrame, pics []testutil.Picture, seconds float64) []byte {
		return testutil.BuildMP3(testutil.BuildV2(3, frames, pics, 64), seconds)
	}

	fixtures := []fixture{
		{
			name: "v23_utf16.mp3",
			data: makeFile([]testutil.TextFrame{
				text("TIT2", "Café del Mar", 1),
				text("TPE1", "Röyksopp", 1),
				text("TPE2", "Röyksopp", 1),
				text("TALB", "Melody A.M.", 1),
				text("TYER", "2001", 1),
				text("TRCK", "03/12", 1),
				text("TCON", "Electronic", 1),
			}, nil, 9),
		},
		{
			name: "v23_utf8_disguised_latin1.mp3",
			data: testutil.BuildMP3(testutil.BuildV2(3, []testutil.TextFrame{
				// Encoding 0 (Latin-1) pero los bytes son UTF-8.
				{ID: "TIT2", Payload: append([]byte{0}, []byte("José Antonio")...)},
				{ID: "TPE1", Payload: append([]byte{0}, []byte("Niño Einstein")...)},
				text("TALB", "Álbum de prueba", 0),
			}, nil, 32), 7),
		},
		{
			name: "v24_utf8.mp3",
			data: testutil.BuildMP3(testutil.BuildV2(4, []testutil.TextFrame{
				text("TIT2", "Niña", 3),
				text("TPE1", "Bomba Estéreo", 3),
				text("TALB", "Amanecer", 3),
				text("TDRC", "2019-05-17", 3),
				text("TCON", "17", 3),
			}, nil, 16), 12),
		},
		{
			name: "v1_only.mp3",
			data: func() []byte {
				d := testutil.BuildMP3(nil, 6)
				return append(d, testutil.BuildV1(
					"La Bamba", "Los Lobos", "La Bamba", "1987", "soundtrack", 1, 12)...)
			}(),
		},
		{
			name: "no_tags.mp3",
			data: testutil.BuildMP3(nil, 5),
		},
		{
			name: "v22.mp3",
			data: testutil.BuildMP3(testutil.BuildV2(2, []testutil.TextFrame{
				text("TT2", "Aguanilé", 0),
				text("TP1", "Willie Colón", 0),
				text("TAL", "El Baile", 0),
				text("TRK", "4", 0),
			}, nil, 8), 8),
		},
		{
			name: "cover_600.mp3",
			data: makeFile([]testutil.TextFrame{
				text("TIT2", "Con carátula", 3),
				text("TPE1", "Artista X", 3),
				text("TALB", "Álbum Y", 3),
			}, []testutil.Picture{
				{MIME: "image/png", Type: 3, Desc: "front", Data: testutil.PNG(600, 600)},
			}, 6),
		},
		{
			name: "cover_200.mp3",
			data: makeFile([]testutil.TextFrame{
				text("TIT2", "Carátula diminuta", 3),
				text("TPE1", "Artista X", 3),
			}, []testutil.Picture{
				{MIME: "image/png", Type: 3, Desc: "", Data: testutil.PNG(200, 200)},
			}, 5),
		},
		{
			name: "trck_disc.mp3",
			data: makeFile([]testutil.TextFrame{
				text("TIT2", "Pista tres", 3),
				text("TPE1", "Artista Z", 3),
				text("TALB", "Doble disco", 3),
				text("TRCK", "03/12", 3),
				text("TPOS", "1/2", 3),
			}, nil, 10),
		},
		{
			name: "feat_variants.mp3",
			data: makeFile([]testutil.TextFrame{
				text("TIT2", "Colaboración", 3),
				text("TPE1", "Artist A feat. Artist B; Artist C", 3),
				text("TALB", "Singles", 3),
			}, nil, 6),
		},
		{
			name: "genre_numeric.mp3",
			data: makeFile([]testutil.TextFrame{
				text("TIT2", "Rock and roll", 3),
				text("TPE1", "Led Zeppelin", 3),
				text("TCON", "17", 3),
			}, nil, 4),
		},
		{
			name: "mojibake.mp3",
			data: makeFile([]testutil.TextFrame{
				// "Café" en UTF-8, decodificado como Latin-1 y re-guardado como UTF-8.
				{ID: "TIT2", Payload: append([]byte{3}, []byte(mojibake("Café"))...)},
				text("TPE1", "Mojibake Band", 3),
			}, nil, 3),
		},
		{
			name: "utf16_no_bom.mp3",
			data: makeFile([]testutil.TextFrame{
				text("TIT2", "Sin BOM", 2),
				text("TPE1", "Ñandú", 2),
				text("TALB", "Codificación", 2),
			}, nil, 4),
		},
		{
			name: "accents.mp3",
			data: makeFile([]testutil.TextFrame{
				text("TIT2", "El niño de la ñ", 3),
				text("TPE1", "Los Años Luz", 3),
				text("TALB", "Canción de cuna", 3),
				text("TCOM", "José María", 3),
				text("TPUB", "Discos Ñ", 3),
			}, nil, 5),
		},
		{
			name: "v23_plus_v1.mp3",
			data: func() []byte {
				v2 := testutil.BuildV2(3, []testutil.TextFrame{
					text("TIT2", "Título v2", 3),
					text("TPE1", "Artista v2", 3),
				}, nil, 16)
				mp3 := testutil.BuildMP3(v2, 4)
				return append(mp3, testutil.BuildV1("Título v1", "Artista v1", "Álbum v1", "1999", "", 2, 17)...)
			}(),
		},
		{
			name: "sin_tags_con_estructura.mp3",
			data: testutil.BuildMP3(nil, 4),
		},
	}

	for _, f := range fixtures {
		path := filepath.Join(*out, f.name)
		if err := os.WriteFile(path, f.data, 0o644); err != nil {
			fatal(err)
		}
		fmt.Printf("  %-36s %8d bytes\n", f.name, len(f.data))
	}

	// Un archivo dentro de una estructura de carpetas, para probar el fallback.
	nested := filepath.Join(*out, "Los Prisioneros", "La Voz de los 80 (1984)")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		fatal(err)
	}
	path := filepath.Join(nested, "03 - Latinoamérica.mp3")
	if err := os.WriteFile(path, testutil.BuildMP3(nil, 4), 0o644); err != nil {
		fatal(err)
	}
	fmt.Printf("  %-36s (estructura de carpetas)\n", "Los Prisioneros/.../03 - Latinoamérica.mp3")

	fmt.Printf("\n%d fixtures generados en %s\n", len(fixtures)+1, *out)
}

// mojibake simula el resultado de decodificar UTF-8 como Latin-1.
func mojibake(s string) string {
	raw := []byte(s)
	var b strings.Builder
	for _, c := range raw {
		b.WriteRune(rune(c))
	}
	return b.String()
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}
