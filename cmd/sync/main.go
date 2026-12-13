// Comando sync: herramienta de escritorio del administrador.
//
//	# Auditoría (M0): no sube nada, genera informe HTML + JSON
//	musicapp-sync scan --root "D:\Musica"
//
//	# Sincronización (M2): sube y registra de forma reanudable
//	musicapp-sync sync --root "D:\Musica" --api https://api.example.com
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/fredyaranmx/musicapp/internal/audit"
)

const version = "0.1.0-m0"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "scan":
		os.Exit(runScan(os.Args[2:]))
	case "sync":
		os.Exit(runSync(os.Args[2:]))
	case "version", "-v", "--version":
		fmt.Println("musicapp-sync", version)
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "comando desconocido: %s\n\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `musicapp-sync — ingesta de música para MusicApp

Uso:
  musicapp-sync scan --root <carpeta> [--out informe.html] [--json informe.json] [--hash=true]
  musicapp-sync sync --root <carpeta> --api <url> [--concurrency 6] [--skip-existing] [--dry-run]
  musicapp-sync version

Descripción:
  scan   Audita etiquetas ID3 y genera un informe. No modifica ni sube nada.
  sync   Sube los archivos a Backblaze B2 y registra metadatos (M2).
`)
}

func runScan(args []string) int {
	fs := flag.NewFlagSet("scan", flag.ExitOnError)
	root := fs.String("root", "", "carpeta raíz con archivos MP3 (obligatorio)")
	out := fs.String("out", "informe.html", "ruta del informe HTML")
	jsonOut := fs.String("json", "informe.json", "ruta del informe JSON")
	hash := fs.Bool("hash", true, "calcular SHA-256 para detectar duplicados exactos")
	_ = fs.Parse(args)

	if *root == "" {
		fmt.Fprintln(os.Stderr, "error: falta --root")
		fs.Usage()
		return 2
	}
	return doScan(*root, *out, *jsonOut, *hash)
}

func doScan(root, htmlOut, jsonOut string, hash bool) int {
	fmt.Printf("Analizando %s ...\n", root)
	if !hash {
		fmt.Println("SHA-256 desactivado: no se detectarán duplicados exactos.")
	}

	report, err := audit.Run(audit.Options{Root: root, Hash: hash})
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	if err := audit.WriteJSON(jsonOut, report); err != nil {
		fmt.Fprintln(os.Stderr, "error escribiendo JSON:", err)
		return 1
	}
	if err := audit.WriteHTML(htmlOut, report); err != nil {
		fmt.Fprintln(os.Stderr, "error escribiendo HTML:", err)
		return 1
	}

	fmt.Printf(`
Listo.
  Archivos:       %d
  Con etiqueta:   %d
  Con carátula:   %d
  Problemas:      %d tipos
  Duplicados:     %d grupos
  Casi duplicados:%d grupos
  Ediciones:      %d (álbumes %d · EPs %d · singles %d)
  Candidatos merge:%d

  Informe HTML:   %s
  Informe JSON:   %s
`,
		report.Totals.Files,
		report.Totals.WithTags,
		report.Totals.WithCover,
		len(report.ProblemCounts),
		len(report.Duplicates),
		len(report.NearDuplicates),
		report.Releases.Distinct,
		report.Releases.FullAlbums,
		report.Releases.EPs,
		report.Releases.Singles,
		len(report.Releases.CandidateMerges),
		htmlOut,
		jsonOut,
	)
	return 0
}

func runSync(args []string) int {
	fs := flag.NewFlagSet("sync", flag.ExitOnError)
	root := fs.String("root", "", "carpeta raíz con archivos MP3")
	apiURL := fs.String("api", "", "URL base de la API")
	concurrency := fs.Int("concurrency", 6, "subidas en paralelo")
	skipExisting := fs.Bool("skip-existing", true, "saltar archivos ya registrados")
	dryRun := fs.Bool("dry-run", false, "solo auditar, sin subir nada")
	_ = fs.Parse(args)

	if *root == "" {
		fmt.Fprintln(os.Stderr, "error: falta --root")
		return 2
	}
	if *dryRun {
		return doScan(*root, "informe.html", "informe.json", true)
	}
	if *apiURL == "" {
		fmt.Fprintln(os.Stderr, "error: falta --api")
		return 2
	}
	_ = concurrency
	_ = skipExisting

	fmt.Fprintln(os.Stderr,
		"musicapp-sync: la subida reanudable se implementa en M2.\n"+
			"Por ahora usa `musicapp-sync scan` para auditar la biblioteca.")
	return 3
}
