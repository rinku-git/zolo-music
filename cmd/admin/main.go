// Comando admin: tareas de operación sin interfaz web.
//
//	admin migrate [up|down|status]
//	admin create-user --username ana --role listener
//	admin list-users
//	admin reset-password --username ana
//	admin reset-totp --username ana
//	admin disable-user --username ana
//	admin enable-user --username ana
//	admin reconcile
//	admin set-cors [--origins https://panel.example.com,http://localhost:5173]
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/fredyaranmx/musicapp/internal/auth"
	"github.com/fredyaranmx/musicapp/internal/config"
	"github.com/fredyaranmx/musicapp/internal/db"
	"github.com/fredyaranmx/musicapp/internal/reconcile"
	"github.com/fredyaranmx/musicapp/internal/storage"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()

	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		fatal(err)
	}
	auth.SetArgon2Concurrency(cfg.EffectiveArgon2Concurrency())

	switch os.Args[1] {
	case "migrate":
		runMigrate(ctx, cfg, os.Args[2:])
	case "create-user":
		runCreateUser(ctx, cfg, os.Args[2:])
	case "list-users":
		runListUsers(ctx, cfg)
	case "reset-password":
		runResetPassword(ctx, cfg, os.Args[2:])
	case "reset-totp":
		runResetTOTP(ctx, cfg, os.Args[2:])
	case "disable-user", "enable-user":
		runSetDisabled(ctx, cfg, os.Args[1], os.Args[2:])
	case "reconcile":
		runReconcile(ctx, cfg)
	case "set-cors":
		runSetCORS(ctx, cfg, os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `uso:
  admin migrate [up|down|status]
  admin create-user --username <nombre> [--password <clave>] [--role admin|listener]
  admin list-users
  admin reset-password --username <nombre>
  admin reset-totp --username <nombre>
  admin disable-user --username <nombre>
  admin enable-user --username <nombre>
  admin reconcile
  admin set-cors [--origins <origen1,origen2>]`)
}

func runMigrate(ctx context.Context, cfg config.Config, args []string) {
	direction := "up"
	if len(args) > 0 {
		direction = args[0]
	}
	var err error
	switch direction {
	case "up":
		err = db.MigrateUp(ctx, cfg.DatabaseURL)
	case "down":
		err = db.MigrateDown(ctx, cfg.DatabaseURL)
	case "status":
		err = db.MigrateStatus(ctx, cfg.DatabaseURL)
	default:
		fatal(fmt.Errorf("dirección desconocida: %s", direction))
	}
	if err != nil {
		fatal(err)
	}
	if direction == "status" {
		return
	}
	fmt.Printf("migraciones: %s ok\n", direction)
}

func runCreateUser(ctx context.Context, cfg config.Config, args []string) {
	fs := flag.NewFlagSet("create-user", flag.ExitOnError)
	username := fs.String("username", "", "nombre de usuario")
	password := fs.String("password", "", "contraseña (si se omite se genera)")
	role := fs.String("role", "listener", "admin o listener")
	_ = fs.Parse(args)
	if strings.TrimSpace(*username) == "" {
		fatal(fmt.Errorf("falta --username"))
	}

	pool, err := db.OpenConfig(ctx, cfg)
	if err != nil {
		fatal(err)
	}
	defer pool.Close()

	tokens := auth.NewTokenManager(cfg.JWTSecret, cfg.JWTIssuer, cfg.AccessTTL)
	service := auth.NewService(db.NewAuthStore(pool), tokens, cfg.RefreshTTL)
	result, err := service.CreateUser(ctx, *username, *password, auth.Role(*role))
	if err != nil {
		fatal(err)
	}

	fmt.Printf("usuario creado\n  id:       %s\n  usuario:  %s\n  rol:      %s\n", result.User.ID, result.User.Username, result.User.Role)
	if result.GeneratedBy {
		fmt.Printf("  contraseña temporal: %s\n", result.Password)
	}
	if result.TOTPSecret != "" {
		fmt.Printf("  TOTP secret: %s\n  TOTP URL:    %s\n", result.TOTPSecret, result.TOTPURL)
		fmt.Println("  Escanea la URL en tu app de autenticación antes de iniciar sesión.")
	}
}

func runListUsers(ctx context.Context, cfg config.Config) {
	pool, err := db.OpenConfig(ctx, cfg)
	if err != nil {
		fatal(err)
	}
	defer pool.Close()

	tokens := auth.NewTokenManager(cfg.JWTSecret, cfg.JWTIssuer, cfg.AccessTTL)
	service := auth.NewService(db.NewAuthStore(pool), tokens, cfg.RefreshTTL)
	users, err := service.ListUsers(ctx)
	if err != nil {
		fatal(err)
	}
	fmt.Printf("%-36s  %-20s  %-9s  %-8s  %s\n", "ID", "USUARIO", "ROL", "ACTIVO", "TOTP")
	for _, u := range users {
		fmt.Printf("%-36s  %-20s  %-9s  %-8v  %v\n", u.ID, u.Username, u.Role, !u.Disabled, u.TOTPEnabled)
	}
}

func runResetPassword(ctx context.Context, cfg config.Config, args []string) {
	fs := flag.NewFlagSet("reset-password", flag.ExitOnError)
	username := fs.String("username", "", "nombre de usuario")
	_ = fs.Parse(args)
	if *username == "" {
		fatal(fmt.Errorf("falta --username"))
	}
	pool, store, service := adminService(ctx, cfg)
	defer pool.Close()

	user, err := store.GetUserByUsername(ctx, *username)
	if err != nil {
		fatal(err)
	}
	result, err := service.UpdateUser(ctx, user.ID, nil, nil, true)
	if err != nil {
		fatal(err)
	}
	fmt.Printf("contraseña temporal para %s: %s\n", result.User.Username, result.TemporaryPassword)
}

func runResetTOTP(ctx context.Context, cfg config.Config, args []string) {
	fs := flag.NewFlagSet("reset-totp", flag.ExitOnError)
	username := fs.String("username", "", "nombre de usuario")
	_ = fs.Parse(args)
	if *username == "" {
		fatal(fmt.Errorf("falta --username"))
	}
	pool, store, service := adminService(ctx, cfg)
	defer pool.Close()

	user, err := store.GetUserByUsername(ctx, *username)
	if err != nil {
		fatal(err)
	}
	result, err := service.ResetTOTP(ctx, user.ID)
	if err != nil {
		fatal(err)
	}
	fmt.Printf("nuevo TOTP para %s\n  secret: %s\n  URL:    %s\n", result.User.Username, result.Secret, result.URL)
}

func runSetDisabled(ctx context.Context, cfg config.Config, command string, args []string) {
	fs := flag.NewFlagSet(command, flag.ExitOnError)
	username := fs.String("username", "", "nombre de usuario")
	_ = fs.Parse(args)
	if *username == "" {
		fatal(fmt.Errorf("falta --username"))
	}
	pool, store, service := adminService(ctx, cfg)
	defer pool.Close()

	user, err := store.GetUserByUsername(ctx, *username)
	if err != nil {
		fatal(err)
	}
	disabled := command == "disable-user"
	result, err := service.UpdateUser(ctx, user.ID, nil, &disabled, false)
	if err != nil {
		fatal(err)
	}
	state := "activado"
	if result.User.Disabled {
		state = "desactivado"
	}
	fmt.Printf("usuario %s: %s\n", result.User.Username, state)
}

func runReconcile(ctx context.Context, cfg config.Config) {
	pool, err := db.OpenConfig(ctx, cfg)
	if err != nil {
		fatal(err)
	}
	defer pool.Close()

	summary, err := reconcile.New(pool).Run(ctx)
	if err != nil {
		fatal(err)
	}
	fmt.Printf("reconciliación completada\n")
	fmt.Printf("  vectores de búsqueda: %d\n", summary.SearchVectors)
	fmt.Printf("  tipos de edición:     %d\n", summary.ReleaseTypes)
	fmt.Printf("  discos de edición:    %d\n", summary.ReleaseDiscs)
	fmt.Printf("  avisos de revisión:   %d\n", summary.ReviewItems)
	fmt.Printf("  candidatos:           %d\n", summary.Candidates)
	fmt.Printf("  duración:             %s\n", summary.Duration)
}

func runSetCORS(ctx context.Context, cfg config.Config, args []string) {
	fs := flag.NewFlagSet("set-cors", flag.ExitOnError)
	origins := fs.String("origins", "", "orígenes permitidos separados por coma")
	_ = fs.Parse(args)

	list := append([]string{}, cfg.CORSOrigins...)
	if strings.TrimSpace(*origins) != "" {
		list = strings.Split(*origins, ",")
	}
	// El panel vive en el mismo origen que la API, así que también necesita
	// permiso para subir a B2 directamente desde el navegador.
	if cfg.PublicBaseURL != "" {
		list = append(list, cfg.PublicBaseURL)
	}
	cleaned := cleanOrigins(list)
	if len(cleaned) == 0 {
		fatal(fmt.Errorf("no hay orígenes: usa --origins o MUSICAPP_CORS_ORIGINS"))
	}

	client, err := storage.New(ctx, cfg)
	if err != nil {
		fatal(err)
	}
	if err := client.SetBucketCORS(ctx, cleaned); err != nil {
		fatal(err)
	}
	fmt.Printf("CORS aplicado al bucket %s\n  orígenes: %s\n", client.Bucket(), strings.Join(cleaned, ", "))
}

// cleanOrigins normaliza y deduplica orígenes: sin barra final y sin vacíos.
func cleanOrigins(origins []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(origins))
	for _, origin := range origins {
		origin = strings.TrimRight(strings.TrimSpace(origin), "/")
		if origin == "" || seen[origin] {
			continue
		}
		seen[origin] = true
		out = append(out, origin)
	}
	return out
}

func adminService(ctx context.Context, cfg config.Config) (*pgxpool.Pool, *db.AuthStore, *auth.Service) {
	pool, err := db.OpenConfig(ctx, cfg)
	if err != nil {
		fatal(err)
	}
	store := db.NewAuthStore(pool)
	tokens := auth.NewTokenManager(cfg.JWTSecret, cfg.JWTIssuer, cfg.AccessTTL)
	return pool, store, auth.NewService(store, tokens, cfg.RefreshTTL)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}
