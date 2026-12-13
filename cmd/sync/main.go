// Comando sync: herramienta de escritorio del administrador.
//
//	# Auditoría (M0): no sube nada, genera informe HTML + JSON
//	musicapp-sync scan --root "D:\Musica"
//
//	# Sincronización (M2): sube y registra de forma reanudable
//	musicapp-sync sync --root "D:\Musica" --api https://api.example.com
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/fredyaranmx/musicapp/internal/apiclient"
	"github.com/fredyaranmx/musicapp/internal/audit"
	"github.com/fredyaranmx/musicapp/internal/syncer"
	"github.com/fredyaranmx/musicapp/internal/syncstate"
)

const version = "0.2.0-m2"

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
  musicapp-sync sync --root <carpeta> --api <url> [--user usuario] [--concurrency 4]
                     [--skip-existing=true] [--force] [--limit N] [--state ruta.db]
  musicapp-sync sync --root <carpeta> --dry-run
  musicapp-sync version

Descripción:
  scan   Audita etiquetas ID3 y genera un informe. No modifica ni sube nada.
  sync   Sube los archivos a Backblaze B2 y registra metadatos de forma reanudable.

Credenciales:
  La contraseña y el TOTP se piden por consola si no se pasan. También se pueden
  definir con MUSICAPP_USERNAME, MUSICAPP_PASSWORD y MUSICAPP_TOTP.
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
	user := fs.String("user", env("MUSICAPP_USERNAME", ""), "usuario (o MUSICAPP_USERNAME)")
	pass := fs.String("password", env("MUSICAPP_PASSWORD", ""), "contraseña (o MUSICAPP_PASSWORD)")
	totp := fs.String("totp", env("MUSICAPP_TOTP", ""), "código TOTP (o MUSICAPP_TOTP)")
	stateDir := fs.String("state", "", "ruta de la base de estado (por defecto ~/.musicapp-sync/state.db)")
	concurrency := fs.Int("concurrency", 4, "archivos procesados en paralelo")
	skipExisting := fs.Bool("skip-existing", true, "no volver a subir audios que ya están en B2")
	dryRun := fs.Bool("dry-run", false, "leer etiquetas y calcular hashes sin subir nada")
	force := fs.Bool("force", false, "ignorar el estado local y reprocesar todo")
	limit := fs.Int("limit", 0, "procesar como máximo N archivos (0 = todos)")
	_ = fs.Parse(args)

	if *root == "" {
		fmt.Fprintln(os.Stderr, "error: falta --root")
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if *dryRun {
		return doSyncDryRun(ctx, *root, *limit, *concurrency)
	}
	if *apiURL == "" {
		fmt.Fprintln(os.Stderr, "error: falta --api")
		return 2
	}

	client, err := apiclient.New(*apiURL, apiclient.Options{DeviceName: "musicapp-sync", Platform: "cli"})
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 2
	}

	if err := loginInteractive(ctx, client, *user, *pass, *totp); err != nil {
		fmt.Fprintln(os.Stderr, "error de autenticación:", err)
		return 1
	}
	fmt.Printf("Sesión iniciada como %s en %s\n", client.User().Username, *apiURL)

	state, err := syncstate.Open(*stateDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error abriendo estado local:", err)
		return 1
	}
	defer state.Close()

	started := time.Now()
	summary, err := syncer.Run(ctx, syncer.Options{
		Root:         *root,
		API:          client,
		State:        state,
		Concurrency:  *concurrency,
		SkipExisting: *skipExisting,
		Force:        *force,
		Limit:        *limit,
		OnStart: func(total int) {
			fmt.Printf("Sincronizando %d archivos desde %s\n", total, *root)
		},
		OnFile: func(done, total int, res syncer.FileResult) {
			printFileResult(done, total, res)
		},
		OnWarning: func(path string, err error) {
			fmt.Fprintf(os.Stderr, "aviso: %s: %v\n", path, err)
		},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		if summary.Files == 0 {
			return 1
		}
	}

	fmt.Printf(`
Resumen (%s)
  Archivos:        %d
  Subidos:         %d (%s)
  Vinculados:      %d
  Omitidos:        %d
  Errores:         %d
`,
		time.Since(started).Round(time.Second),
		summary.Files,
		summary.Uploaded,
		humanBytes(summary.BytesUploaded),
		summary.Linked,
		summary.Skipped,
		summary.Errors,
	)
	if summary.Errors > 0 || err != nil {
		return 1
	}
	return 0
}

// doSyncDryRun valida etiquetas y calcula hashes sin red ni estado.
func doSyncDryRun(ctx context.Context, root string, limit, concurrency int) int {
	summary, err := syncer.Run(ctx, syncer.Options{
		Root:        root,
		DryRun:      true,
		Limit:       limit,
		Concurrency: concurrency,
		OnStart: func(total int) {
			fmt.Printf("Simulación: %d archivos en %s\n", total, root)
		},
		OnFile: func(done, total int, res syncer.FileResult) {
			if res.Err != nil || done == total {
				printFileResult(done, total, res)
			}
		},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
	}
	fmt.Printf("\nSimulación: %d archivos, %d errores (no se subió nada)\n", summary.Files, summary.Errors)
	if err != nil || summary.Errors > 0 {
		return 1
	}
	return 0
}

func printFileResult(done, total int, res syncer.FileResult) {
	label := res.Status
	if res.Err != nil {
		label = "error: " + res.Err.Error()
	}
	fmt.Printf("[%d/%d] %-8s %s\n", done, total, label, res.Path)
}

// loginInteractive pide usuario, contraseña y TOTP cuando faltan. Si el login
// responde totp_required, pregunta el código una sola vez y reintenta.
func loginInteractive(ctx context.Context, client *apiclient.Client, user, pass, totp string) error {
	reader := bufio.NewReader(os.Stdin)

	if strings.TrimSpace(user) == "" {
		fmt.Print("Usuario: ")
		line, _ := reader.ReadString('\n')
		user = strings.TrimSpace(line)
	}
	if pass == "" {
		fmt.Print("Contraseña: ")
		if term.IsTerminal(int(os.Stdin.Fd())) {
			raw, err := term.ReadPassword(int(os.Stdin.Fd()))
			fmt.Println()
			if err != nil {
				return err
			}
			pass = string(raw)
		} else {
			line, _ := reader.ReadString('\n')
			pass = strings.TrimRight(line, "\r\n")
		}
	}
	if totp == "" {
		fmt.Print("Código TOTP (vacío si no aplica): ")
		line, _ := reader.ReadString('\n')
		totp = strings.TrimSpace(line)
	}

	err := client.Login(ctx, strings.TrimSpace(user), pass, strings.TrimSpace(totp))
	if err == nil {
		return nil
	}
	if !apiclient.IsTOTPRequired(err) {
		return err
	}

	fmt.Print("Código TOTP: ")
	line, _ := reader.ReadString('\n')
	return client.Login(ctx, strings.TrimSpace(user), pass, strings.TrimSpace(line))
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for n/div >= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}
