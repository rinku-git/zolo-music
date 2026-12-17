# MusicApp

App de streaming de música **personal**: música pura, sin algoritmos invasivos, sin podcasts.

- **Backend**: Go + PostgreSQL
- **Panel admin**: React
- **Cliente**: Android (Kotlin + Media3) y Roku (Zolo, BrightScript/SceneGraph)
- **Almacenamiento**: Backblaze B2 detrás de Cloudflare

El diseño completo está en [`docs/PLAN.md`](docs/PLAN.md).

---

## Estado

| Hito | Estado |
|---|---|
| M0 — auditoría de metadatos | ✅ |
| M1 — backend (DB, auth, B2, ingesta) | ✅ validado en local y en staging (Railway) |
| M2 — sync + normalización + admin | ✅ sync, catálogo, reconciliación, API admin, panel React, subida a B2 e imágenes de artista |
| Cliente Roku — Zolo | 🟡 MVP implementado; falta probar en hardware |
| Cliente Android — Zolo | 🟡 MVP de streaming en `android/`; falta validar en dispositivo |
| M3 — Android MVP | 🟡 login, biblioteca paginada, búsqueda, cola, favoritos y listas; falta validar en dispositivo |
| M4 — offline + pulido | 🟡 offline y rediseño de inicio (dos rieles, mini player y navegación inferior) implementados; faltan métricas y validar en dispositivo |

### M1 disponible

- Migraciones embebidas con goose y comando `admin migrate`.
- PostgreSQL con `pgxpool`.
- Auth: Argon2id, JWT 15 min, refresh rotativo con hash en DB, TOTP obligatorio para admin, revocación por dispositivo.
- API: login/refresh/logout/me, administración de usuarios y sesiones.
- Ingesta: `check` por SHA-256, presign simple/multipart a B2 y `complete` que registra el catálogo (`releases`, `recordings`, `release_tracks`, `track_files`).
- Readiness que comprueba Postgres y B2.

---

## Requisitos

- Go 1.26+
- PostgreSQL 17 (o Docker para levantar Postgres + MinIO)
- Node 20+ (panel admin)
- Android Studio (cliente Android, más adelante)
- Roku con modo desarrollador y Node 20+ (cliente Zolo; ver [`roku/README.md`](roku/README.md))

---

## Quickstart M1

Levanta Postgres y MinIO:

```bash
docker compose up -d
```

Copia el entorno y ajusta si hace falta:

```bash
cp .env.example .env
```

Aplica migraciones y crea el primer admin:

```bash
go run ./cmd/admin migrate up
go run ./cmd/admin create-user --username admin --role admin
```

El comando imprime una contraseña temporal y el secreto/URL TOTP. Escanea la URL en tu app de autenticación: el admin no puede iniciar sesión sin TOTP.

Arranca la API:

```bash
go run ./cmd/api
```

Prueba el login:

```bash
curl -X POST http://localhost:8080/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"username":"admin","password":"...","totp_code":"123456","device_name":"CLI"}'
```

### Panel admin

El panel React se compila con Vite y queda embebido en el binario de Go. Se
sirve en el mismo origen que la API, sin CORS ni un servicio extra:

```bash
cd web
npm install
npm run build        # escribe internal/webui/dist
cd ..
go run ./cmd/api     # panel en http://localhost:8080/admin/
```

Para desarrollo con recarga en caliente:

```bash
cd web
npm run dev          # http://localhost:5173
```

Vite hace proxy de `/v1` a `http://localhost:8080`. Para apuntar a staging:
`$env:VITE_PROXY_TARGET = "https://musicapp-api-production.up.railway.app"; npm run dev`.

`internal/webui/dist` se versiona a propósito: el `Dockerfile` compila solo Go y
así el despliegue del panel viaja con el de la API. Recuerda `npm run build` y
commitear el resultado cuando cambies la UI.

Desde **Subir música** el panel calcula el SHA-256 en el navegador, pide una URL
firmada y sube el MP3 directo a B2 (sin pasar el audio por la API). Además de
elegir archivos sueltos, **Elegir carpeta** recorre la carpeta y sus subcarpetas
en busca de MP3 (ignora el resto) y toma un `folder.jpg`/`folder.png`/`folder.webp`
de la carpeta de un artista como su imagen si todavía no tiene una (el nombre de
la carpeta debe coincidir con el del artista). Después
`POST /v1/admin/uploads/complete` descarga el objeto, valida el hash, extrae
etiquetas/carátula con el mismo parser que el CLI y registra el catálogo. La CSP
del panel autoriza el origen de `MUSICAPP_B2_ENDPOINT` y el bucket necesita la
regla CORS de `admin set-cors`.

Otros comandos útiles:

```bash
go run ./cmd/admin list-users
go run ./cmd/admin reset-password --username admin
go run ./cmd/admin disable-user --username alguien
go run ./cmd/admin reconcile
go run ./cmd/admin set-cors --origins https://musicapp-api-production.up.railway.app
go run ./cmd/worker
```

`admin reconcile` ejecuta una pasada idempotente sobre todo el catálogo:
rellena el vector de búsqueda, ajusta `release_type`, envía avisos a la cola de
revisión y crea candidatos de grabaciones parecidas. El worker hace lo mismo al
arrancar y cada `MUSICAPP_RECONCILE_INTERVAL_MINUTES` (60 por defecto).

`admin set-cors` aplica al bucket la regla CORS que permite al panel subir audio
directo a B2 desde el navegador. Por defecto usa `MUSICAPP_CORS_ORIGINS` más
`MUSICAPP_PUBLIC_BASE_URL`; los orígenes siempre deben incluir el del panel (el
mismo de la API si está embebido).

### Cliente Roku Zolo

El canal vive en [`roku/`](roku/README.md) y consume la misma API con
`art_url` y `playback.url` firmadas. Es un MVP de streaming: login, artistas,
ediciones, pistas y reproducción; sin offline, búsqueda ni cola persistente.

```powershell
powershell -ExecutionPolicy Bypass -File .\roku\tools\package.ps1
```

El comando valida con BrighterScript y genera `roku/out/zolo-roku.zip` para
sideload. El logo fuente es `logo.png`; las imágenes de marca se regeneran con
`roku/tools/make-images.ps1`.

### Cliente Android Zolo

El MVP vive en [`android/`](android/README.md): Compose + Material 3, Hilt,
Retrofit, Media3 y Coil. Compila con JDK 17 y Android SDK 35:

```powershell
cd android
.\gradlew.bat :app:assembleDebug
```

Por defecto usa staging; `-PzoloApiBaseUrl=http://10.0.2.2:8080/` apunta al
backend local. Incluye login con TOTP condicional, artistas/ediciones paginados,
búsqueda, cola reproducible, detalle de edición, reproducción en background y
renovación de URLs firmadas.

### API

```
GET    /healthz
GET    /readyz

POST   /v1/auth/login
POST   /v1/auth/refresh
POST   /v1/auth/logout          (Bearer)
GET    /v1/me                   (Bearer)
PUT    /v1/me/avatar            (Bearer, multipart)
DELETE /v1/me/avatar            (Bearer)
GET    /v1/me/sessions          (Bearer)
DELETE /v1/me/sessions/{id}     (Bearer, no la actual)
POST   /v1/me/sessions/revoke-others (Bearer)

GET    /v1/admin/users          (admin)
POST   /v1/admin/users          (admin)
PATCH  /v1/admin/users/{id}     (admin)
POST   /v1/admin/users/{id}/totp/reset (admin, no sobre uno mismo)
GET    /v1/admin/sessions       (admin)
DELETE /v1/admin/sessions/{id}  (admin)
GET    /v1/admin/stats          (admin)
POST   /v1/admin/reconcile      (admin)
GET    /v1/admin/review-queue?status=&after=&limit=  (admin)
POST   /v1/admin/review-queue/{id}/resolve           (admin)
GET    /v1/admin/recording-candidates?status=&after=&limit= (admin)
POST   /v1/admin/recording-candidates/{id}/resolve  (admin)
POST   /v1/admin/recordings/bulk-edit                (admin)
POST   /v1/admin/recordings/{id}/overrides           (admin)
POST   /v1/admin/releases/{id}/overrides             (admin)
POST   /v1/admin/uploads/complete                    (admin)
POST   /v1/admin/artists/{id}/art                    (admin, multipart)
DELETE /v1/admin/artists/{id}/art                    (admin)

POST   /v1/ingest/check         (admin)
POST   /v1/ingest/presign       (admin)
POST   /v1/ingest/complete      (admin)

GET    /v1/artists?after=&limit=&q=&missing_image=1&with_releases=1   (Bearer)
GET    /v1/artists/{id}                        (Bearer)
GET    /v1/artists/{id}/popular?limit=5        (Bearer)
GET    /v1/genres                              (Bearer)
GET    /v1/genres/{id}                         (Bearer)
GET    /v1/moods                               (Bearer)
GET    /v1/moods/{id}                          (Bearer)
GET    /v1/artists/{id}/art?variant=thumb|full (Bearer)
GET    /v1/releases?after=&limit=&type=&artist_id=&sort=title|newest  (Bearer)
GET    /v1/releases/{id}                       (Bearer)
GET    /v1/releases/{id}/art    → 302 a B2     (Bearer)
GET    /v1/recordings/{id}                     (Bearer)
GET    /v1/recordings/{id}/stream   → 302      (Bearer)
GET    /v1/recordings/{id}/playback → JSON url (Bearer)
GET    /v1/recordings/{id}/download → 302      (Bearer)
GET    /v1/search?q=&type=&limit=              (Bearer)

GET    /v1/favorites                           (Bearer)
GET    /v1/favorites/releases                  (Bearer)
PUT    /v1/favorites/{recordingId}             (Bearer, idempotente)
DELETE /v1/favorites/{recordingId}             (Bearer)
GET    /v1/library/artists                     (Bearer)
PUT    /v1/artists/{id}/follow                 (Bearer, idempotente)
DELETE /v1/artists/{id}/follow                 (Bearer)
PUT    /v1/releases/{id}/favorite              (Bearer, idempotente)
DELETE /v1/releases/{id}/favorite              (Bearer)
GET    /v1/playlists                           (Bearer)
POST   /v1/playlists                           (Bearer)
GET    /v1/playlists/{id}                      (Bearer)
PATCH  /v1/playlists/{id}                      (Bearer)
DELETE /v1/playlists/{id}                      (Bearer)
POST   /v1/playlists/{id}/items                (Bearer)
DELETE /v1/playlists/{id}/items/{itemId}       (Bearer)
POST   /v1/history/plays                       (Bearer, lote idempotente)
GET    /v1/history/recent?limit=               (Bearer)

Los artistas y ediciones incluyen `art_url`, una URL firmada de B2 (TTL 60
min) para clientes que no pueden mandar `Authorization` a un nodo de imagen
(Roku, TV). Los endpoints `/art` siguen existiendo: el de artista sirve la
imagen con caché inmutable y el de edición redirige a B2.

`/v1/releases` ordena por título por defecto; `sort=newest` devuelve primero las
ediciones dadas de alta más recientemente y no pagina (se usa para novedades del
inicio).

GET    /admin/  → panel React embebido (público, exige login)
```

Ejemplo de búsqueda y stream:

```bash
TOKEN="..."   # access_token del login
curl -H "Authorization: Bearer $TOKEN" \
  "http://localhost:8080/v1/search?q=provenza"
curl -L -H "Authorization: Bearer $TOKEN" \
  "http://localhost:8080/v1/recordings/<id>/stream" -o tema.mp3
```

---

## Despliegue en Railway

Staging: **https://musicapp-api-production.up.railway.app**

Panel admin: **https://musicapp-api-production.up.railway.app/admin/** (mismo binario, sin CORS).

El proyecto `zolo` tiene dos servicios:

- `musicapp-api`: construido desde el repo de GitHub con el `Dockerfile` (Alpine,
  usuario sin privilegios). Cada push a `main` despliega automáticamente.
- `Postgres`: PostgreSQL 18 en la red privada de Railway.

La infraestructura se declara en `.railway/railway.ts` (IaC de Railway) con el
build por `Dockerfile`, el arranque (`/app/api`), el healthcheck `/readyz` y el
`preDeploy` (`/app/admin migrate up`): las migraciones corren en un contenedor
con la imagen nueva antes de recibir tráfico, así que un esquema desactualizado
no llega a producción. Si fallan, el deploy se aborta. Las variables se
gestionan en el dashboard (`variables: unmanaged`), no en el archivo.

Tras cambiar `.railway/railway.ts`:

```powershell
npm install          # instala el SDK `railway` que evalúa el archivo
railway config plan  # previsualiza los cambios
railway config apply # los aplica
```

`railway.json` está obsoleto en Railway (deja de leerse el 2027-01-01); no
volver a introducirlo.

Variables del servicio `musicapp-api`:

| Variable | Valor |
| --- | --- |
| `MUSICAPP_ENV` | `production` |
| `MUSICAPP_DATABASE_URL` | `${{Postgres.DATABASE_URL}}` |
| `MUSICAPP_PUBLIC_BASE_URL` | `https://musicapp-api-production.up.railway.app` |
| `MUSICAPP_CORS_ORIGINS` | `https://musicapp-api-production.up.railway.app` |
| `MUSICAPP_JWT_SECRET` | 32 bytes aleatorios (64 hex) |
| `MUSICAPP_JWT_ISSUER` | `musicapp` |
| `MUSICAPP_ACCESS_TTL_MINUTES` | `15` |
| `MUSICAPP_REFRESH_TTL_DAYS` | `60` |
| `MUSICAPP_B2_ENDPOINT` | `https://s3.us-east-005.backblazeb2.com` |
| `MUSICAPP_B2_REGION` | `us-east-005` |
| `MUSICAPP_B2_BUCKET` | `musicapp-dev` |
| `MUSICAPP_B2_PATH_STYLE` | `true` |
| `MUSICAPP_B2_KEY_ID` | credencial B2 |
| `MUSICAPP_B2_APP_KEY` | credencial B2 |

El puerto lo inyecta Railway en `PORT`; `config.Load` ya lo respeta.

Altas y mantenimiento (requieren el CLI `railway` y estar logueado):

```powershell
railway link                      # si no está enlazado el directorio
railway status
railway logs --service musicapp-api
railway variable list --service musicapp-api --kv
```

La base no está publicada en internet, solo en la red privada. Para comandos de
administración desde tu máquina (crear usuario, `reconcile`, `set-cors`), el
Postgres tiene un proxy TCP; la URL se arma con las variables del servicio:

```powershell
$pg = (railway variables --service Postgres --json | ConvertFrom-Json)
$env:MUSICAPP_ENV = "development"   # relaja la exigencia de https en el CLI local
$env:MUSICAPP_DATABASE_URL = "postgresql://postgres:$($pg.PGPASSWORD)@$($pg.RAILWAY_TCP_PROXY_DOMAIN):$($pg.RAILWAY_TCP_PROXY_PORT)/railway?sslmode=require"
go run ./cmd/admin list-users
```

Validado el 2026-12-16 en Railway: migraciones 0001→0005 aplicadas por el
pre-deploy, `/readyz` 200, login admin con TOTP, `/v1/me`, `/admin/` y CORS del
bucket aplicado al nuevo origen. La base nace vacía; el catálogo se vuelve a
cargar con `musicapp-sync sync`.

Validado el 2026-12-13 en Render: `/readyz` 200, login admin con TOTP, `/v1/me`, `/v1/admin/users` y una ingesta completa (check → presign → PUT a B2 → complete idempotente). También se validó M2 en staging: `musicapp-sync sync` real con carátula incrustada, búsqueda, detalle de edición y `stream` con 302 a B2. El build `0.5.0-m2` añade reconciliación, cola de revisión, candidatos, el panel React embebido en `/admin/`, la subida de MP3 desde el navegador con deduplicación por SHA-256 y la biblioteca de artistas con foto manual (variantes 320/1080 px en B2 y marcador de iniciales).

Notas:

- Railway no trae backups automáticos de Postgres; conviene un `pg_dump` nocturno
  (pendiente).
- Para producción usa un bucket B2 distinto de `musicapp-dev`.

---

## M0 — auditoría de metadatos

Generar fixtures sintéticos:

```bash
go run ./cmd/fixtures
```

Auditar una carpeta de MP3 y generar el informe:

```bash
go run ./cmd/sync scan --root testdata/mp3 --out informe.html --json informe.json
```

Abrir `informe.html` en el navegador.

Auditar tu propia biblioteca:

```bash
go run ./cmd/sync scan --root "D:\Musica" --hash=false
```

> `--hash=true` (por defecto) calcula SHA-256 para detectar duplicados exactos.
> Desactívalo en una primera pasada si la biblioteca es muy grande.

---

## M2 — sincronización reanudable

El comando `sync` lee cada MP3 una vez (SHA-256, etiquetas, datos técnicos y
carátula), sube el audio y la carátula a B2 y registra el archivo en el
catálogo. El progreso se guarda en SQLite (`~/.musicapp-sync/state.db`), así que
puedes interrumpir y relanzar sin repetir trabajo.

```bash
go run ./cmd/sync sync \
  --root "D:\Musica" \
  --api https://musicapp-api-production.up.railway.app \
  --concurrency 4
```

La contraseña y el código TOTP se piden por consola. Para automatizar:

```powershell
$env:MUSICAPP_USERNAME = "fredyaranmx"
$env:MUSICAPP_PASSWORD = "..."
$env:MUSICAPP_TOTP = "123456"
go run ./cmd/sync sync --root "D:\Musica" --api https://musicapp-api-production.up.railway.app
```

Opciones útiles:

| Flag | Efecto |
| --- | --- |
| `--dry-run` | Valida etiquetas y calcula hashes sin red ni subidas |
| `--limit N` | Procesa solo N archivos (pruebas) |
| `--force` | Ignora el estado local y reprocesa todo |
| `--skip-existing=false` | Vuelve a subir audios que ya están en B2 |
| `--state <ruta>` | Usa otra base de estado |
| `--concurrency N` | Archivos en paralelo (por defecto 4) |

Comportamiento:

- Un archivo ya subido y sin cambios (`size` + `mtime`) se omite.
- Si el audio ya existe en B2 pero falta el enlace con la edición, se registra
  sin volver a subirlo (`linked`).
- La carátula se sube como objeto inmutable `art/raw/{sha}.{ext}` y se guarda
  como `art_key` del archivo.
- Los archivos con etiquetas rotas se cuentan como error y se reintentan en la
  siguiente pasada.
- Sale con código ≠ 0 si hubo errores.

Para probar con un solo disco o carpeta, apunta `--root` ahí; para validar sin
tocar el catálogo usa `--dry-run` o `--limit 5`.

---

## Tests

```bash
go test ./...
```

Los tests unitarios no necesitan Postgres ni B2.

### Integración (PostgreSQL real)

Crea una base aparte para no mezclar datos:

```sql
CREATE DATABASE musicapp_test OWNER musicapp;
```

Y ejecuta:

```bash
export MUSICAPP_TEST_DATABASE_URL="postgres://musicapp:...@localhost:5432/musicapp_test?sslmode=disable"
go test -tags=integration ./internal/integration -v
```

Cubre migraciones, login/refresh/logout contra Postgres, TOTP de admin, ingesta con dedupe por SHA-256 y el flujo completo del CLI (`sync`): login TOTP, subida real a B2, carátula, reanudación y re-vinculación desde objetos existentes. Si defines también `MUSICAPP_TEST_B2_BUCKET`, `MUSICAPP_TEST_B2_KEY_ID`, `MUSICAPP_TEST_B2_APP_KEY`, `MUSICAPP_TEST_B2_REGION` y `MUSICAPP_TEST_B2_ENDPOINT`, incluye las subidas/descargas reales a B2 con limpieza de objetos.

Sin `MUSICAPP_TEST_DATABASE_URL` esos tests se saltan, así que `go test ./...` sigue funcionando en cualquier máquina.

---

## Estructura

```
cmd/
  api/        servidor HTTP
  admin/      migraciones y operación de usuarios
  worker/     proceso de jobs (River llega en M2)
  sync/       CLI de auditoría/sincronización
  fixtures/   generador de MP3 de prueba
internal/
  api/        router, middleware y handlers
  art/        detección de imágenes
  audit/      motor del informe de metadatos
  auth/       Argon2id, JWT, refresh, TOTP, servicio de usuarios
  config/     configuración por entorno (+ .env en desarrollo)
  db/         pool pgx, migraciones y repositorios
  id3/        parser ID3v1 + ID3v2.2/2.3/2.4
  ingest/     registro de archivos en el catálogo
  migrations/ SQL embebido
  storage/    B2/MinIO: presign, multipart, claves
  testutil/   constructores de fixtures
pkg/
  manifest/   tipos compartidos CLI <-> API
  normalize/  reglas de normalización
testdata/mp3/ fixtures generados
docs/PLAN.md  diseño completo
docs/PRIVACIDAD.md  borrador de política de privacidad
```

---

## Desarrollo local de infraestructura

```bash
docker compose up -d
```

- PostgreSQL: `localhost:5432`
- MinIO (emula B2/S3): `localhost:9000` (consola en `:9001`)
- Bucket `musicapp` creado automáticamente por `minio-init`
