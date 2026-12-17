# PLAN — MusicApp

> App de streaming de música personal: **música pura, sin algoritmos invasivos, sin podcasts**.
> Backend en Go · Panel admin en React · Cliente Android en Kotlin · Almacenamiento en Backblaze B2.

**Estado:** diseño aprobado. Pendiente de iniciar M0.
**Última actualización:** 2026-12-14

---

## 1. Visión y no-objetivos

### 1.1 Qué es

Una instancia **privada** (invitación manual, sin registro público) para escuchar una biblioteca musical propia de **50.000+ pistas**, compartida entre **6–15 personas** de confianza.

### 1.2 Tesis de producto

El valor no es "otro Spotify", es lo contrario:

- La biblioteca **es** la experiencia. Nada se interpone entre el usuario y su música.
- El usuario decide qué suena. La app no decide por él.

### 1.3 No-objetivos (explícitos)

| ❌ No habrá | Motivo |
|---|---|
| Motor de recomendación / ML | No es el producto; elimina infraestructura y sesgo |
| Feed personalizado / "Para ti" | Rompe la tesis |
| Autoplay por defecto | Idem |
| Podcasts, audiolibros, video | Fuera de alcance |
| Letras sincronizadas (v1) | Fuera de alcance; evaluable después |
| Transcodificación de audio | Biblioteca 100% MP3; se sirve el original |
| iOS | Solo Android en móvil; Roku es el cliente de TV |
| Registro público | Instancia privada |

### 1.4 Sí-objetivos

- Navegación **library-first**: agregados recientes, artistas A–Z, álbumes por año/género/sello.
- Búsqueda **explícita** (nunca proactiva).
- "Radio" únicamente como *shuffle* de un álbum/artista/género elegido por el usuario.
- Listas **manuales** y **listas inteligentes basadas en reglas visibles** que define el usuario.
- Reproducción en background, controles de auriculares/Bluetooth, descarga offline.

---

## 2. Decisiones cerradas

| Dimensión | Decisión |
|---|---|
| Alcance | Instancia privada, invitación manual, sin registro público |
| Usuarios | 6–15, biblioteca compartida para todos los autenticados |
| Roles | `admin` y `listener` (solo dos en v1) |
| Formato de audio | MP3 original, sin transcodificar |
| Offline | Sí, descarga por pista o edición completa (Media3) |
| Cliente | Android (Kotlin) para móvil; Roku (BrightScript/SceneGraph) para TV; sin capa compartida |
| Ingesta | CLI `musicapp-sync` en la máquina del admin, reanudable |
| Backend | Go + PostgreSQL, Fly.io (`api` + `worker`), River para jobs |
| Almacenamiento | Backblaze B2 (API S3) tras Cloudflare |
| Búsqueda | PostgreSQL FTS + `unaccent` + `pg_trgm` |
| Admin | React + Vite + TS + TanStack + shadcn/ui |

---

## 3. Arquitectura

### 3.1 Diagrama

```
┌──────────────────┐          ┌─────────────────────────────┐
│ Android          │  REST    │ API Go (chi)                │
│ Compose + Media3 │◄────────►│  · auth multi-usuario       │
└────────┬─────────┘          │  · biblioteca / búsqueda    │
         │                    │  · presign de subida/stream │
         │ URL firmada        └──────────┬──────────────────┘
         │ (audio)                       │
         ▼                               ▼
┌──────────────────────────────────────────────────────────┐
│ Backblaze B2 (S3-compatible)                             │
│   audio/{sha256}.mp3                                     │
│   art/raw/{sha}.jpg                                      │
│   art/{release_id}/{300,600,1200}.jpg                    │
│   ← Cloudflare delante (egress gratis, Bandwidth Alliance)│
└──────────────────────────────────────────────────────────┘

┌──────────────────┐          ┌─────────────────────────────┐
│ CLI musicapp-sync│  REST    │ Worker Go (mismo binario,    │
│ (máquina admin)  │◄────────►│  proceso separado)          │
│  · walk + hash   │          │  · River: normalización,    │
│  · parse ID3     │          │    arte, clustering         │
│  · extrae carátula│         └──────────┬──────────────────┘
│  · sube a B2     │                     │
└──────────────────┘                     ▼
                              ┌─────────────────────────────┐
                              │ PostgreSQL                  │
                              │  metadatos · búsqueda ·     │
                              │  users · playlists · jobs   │
                              └─────────────────────────────┘

┌──────────────────┐
│ React admin      │──► sube/edita vía API; audio directo a B2
└──────────────────┘
```

> **Roku (Zolo)** consume la misma API REST. Reproduce MP3 con el nodo `Audio`
> de SceneGraph y carga las portadas con `art_url` firmadas; no comparte código
> con Android ni tiene offline.

### 3.2 Principios

1. **El servidor Go nunca sirve audio.** Firma URLs de corta duración; el cliente descarga directo de B2. B2 soporta `Range` → el *seek* funciona nativo.
2. **El servidor nunca descarga audio para leer etiquetas.** La extracción ocurre en el CLI (ver §6).
3. **El artefacto original nunca se pierde.** `raw_tags` conserva el volcado crudo de cada archivo; toda mejora de reglas se re-aplica sin volver a subir nada.
4. **La corrección humana es de primera clase.** Los `*_overrides` (grabación, edición y pista) sobreviven a re-scans.
5. **Arte público y hasheado; audio firmado.** Así Cloudflare cachea el arte con agresividad y no cachea audio.

---

## 4. Stack

### 4.1 Backend (Go)

| Pieza | Elección |
|---|---|
| Router | `chi` v5 |
| DB | PostgreSQL 16+ · `pgx` v5 · `sqlc` |
| Migraciones | `goose` |
| Cola de jobs | `river` (sobre Postgres, sin Redis) |
| B2 | `aws-sdk-go-v2` con endpoint S3 de B2 |
| ID3 / MP3 | `abema/go-mp3` (frames, Xing/VBRI, ID3) + capa propia de decodificación |
| Imágenes | `disintegration/imaging` (resize) + JPEG v1 |
| Auth | `golang-jwt/jwt/v5` · Argon2id (`x/crypto`) · TOTP (`pquerna/otp`) |
| SQLite local (CLI) | `modernc.org/sqlite` (puro Go, sin cgo) |
| Logs | `log/slog` |
| Config | variables de entorno tipadas |

> **WebP:** v1 usa JPEG (calidad 85, sin cgo). Migrar a WebP si el peso de arte llega a importar; no es un bloqueo.

### 4.2 Panel admin (React)

Vite · React 19 · TypeScript · TanStack Query/Router/Table · Tailwind v4 · shadcn/ui · zod · react-hook-form · `wavesurfer.js` (preview).

### 4.3 Android (Kotlin)

Jetpack Compose · Material 3 · **Media3** (ExoPlayer + `MediaSessionService` + `DownloadService`) · Hilt · Retrofit + kotlinx.serialization · Room · Paging 3 · Coil 3 · DataStore · WorkManager. `minSdk 26`, `targetSdk` más reciente.

### 4.4 Roku (BrightScript)

SceneGraph + BrightScript, sin WebView. La UI está diseñada a 1280×720 con
`ui_resolutions=hd`: `MarkupGrid` para artistas y ediciones, `MarkupList` para
pistas, `Button` para controles y `Audio` para reproducción. Un `Task` (Worker)
ejecuta HTTP y refresh de tokens fuera del hilo de render; los tokens viven en
`roRegistrySection`. El arte y el audio usan URLs firmadas de B2 para no mandar
`Authorization` al CDN. Código y sideload en [`roku/`](../roku/README.md).

### 4.5 Infraestructura

- **Fly.io**, región `qro` (Querétaro) si el uso principal es México.
- Dos *process groups* del mismo binario: `api` y `worker`. `release_command` corre migraciones.
- **PostgreSQL**: Fly Managed Postgres o Neon de pago. ⚠️ Neon free (0.5 GB) probablemente **no alcanza** por `raw_tags` (§8).
- **Cloudflare** (plan free) delante del bucket B2 con dominio propio.
- HTTPS lo provee Fly; no hace falta terminación TLS propia.

### 4.6 Costes estimados

| Concepto | Estimado |
|---|---|
| B2 (400 GB ≈ 50k × 8 MB) | ~$2.40/mes |
| Egress | $0 (Cloudflare Bandwidth Alliance) |
| Fly.io (api + worker, 256–512 MB) | ~$10–15/mes |
| PostgreSQL gestionado | ~$10–20/mes |
| Dominio | ~$10–15/año |
| **Total** | **~$25–40/mes** |

---

## 5. El desafío central: metadatos ID3

### 5.1 Pipeline de ingesta (7 etapas)

Cada etapa es **idempotente y reintentable**. Las etapas 1–2 y 4–5 corren en el CLI; la normalización y reconciliación (3, 6–7) corren en el worker, sobre `raw_tags`.

| # | Etapa | Dónde | Qué hace |
|---|---|---|---|
| 1 | Extracción | CLI | Lee ID3v2.2/2.3/2.4 + ID3v1 con parser propio. Precedencia v2.4 > v2.3 > v2.2 > v1; si v2 está vacío, usa v1 |
| 2 | Decodificación | CLI | Detecta encoding real, repara mojibake, produce texto Unicode |
| 3 | Normalización | Worker | NFC, trim, limpieza de título, split de artistas, parseo de pista/disco/fecha/género |
| 4 | Arte | CLI | Extrae APIC, detecta formato real por *magic bytes*, sube original a `art/raw/` |
| 5 | Técnicos | CLI | Duración, bitrate, CBR/VBR, sample rate, canales (cabeceras Xing/VBRI/LAME) |
| 6 | Reconciliación | Worker | Agrupa en ediciones (`release_type`), empareja grabaciones, detecta multi-disco y archivos repetidos |
| 7 | Confianza + revisión | Worker | Asigna origen y confianza por campo; lo dudoso va a cola de revisión |

### 5.2 Trampas reales a cubrir

| Caso | Estrategia |
|---|---|
| v2.3 declara Latin-1 pero contiene UTF-8 | Validar UTF-8; si es válido y hay multibytes → interpretar como UTF-8 |
| UTF-16 sin BOM / con BOM invertido | Heurística por distribución de bytes nulos + fallback a CP1252 |
| Mojibake (`Ã©` → `é`) | Detección de doble decodificación UTF-8↔CP1252/Latin-1, aplicada iterativamente con verificación de diccionario |
| Tags duplicados al final del archivo | Recorrer todos los headers ID3 del archivo, no solo el del inicio |
| `TDRC` (v2.4) vs `TYER`/`TDAT` (v2.3) | Mapear ambos a un único campo `date` normalizado |
| `TRCK=03/12`, `TPOS=1/2` | Parsear `n/total`; tolerar `"A1"` (vinilo) como pista desconocida |
| `TPE2` (album artist) ausente | Derivar del artista dominante del álbum; si `TCMP=1`, "Various Artists" |
| `TPE1` con múltiples artistas | Split configurable; **tabla de excepciones** para `AC/DC`, `Simon & Garfunkel`, `Earth, Wind & Fire`… |
| `TIT2` con `(Official Video)`, `[HD]`, `_`, número de pista | Regex de limpieza con confianza |
| Género numérico ID3 (`17` = Rock) | Tabla oficial 0–191 + sinónimos |
| ReplayGain en `TXXX:REPLAYGAIN_*` | Guardar para evitar saltos de volumen sin tocar el sistema |
| MusicBrainz IDs en `TXXX` | Mejor llave para merge de álbumes y duplicados |
| Sin tags pero estructura correcta | Fallback por carpetas: `Artista/Álbum (Año)/01 - Título.mp3` con confianza baja |
| Carátula de 4000 px / PNG de 8 MB | Rechazar <300 px, limitar >10 MB, resize a 300/600/1200 |

### 5.3 Modelo de confianza

Cada campo normalizado guarda:

- **`source`**: `id3v24 | id3v23 | id3v22 | id3v1 | folder | filename | manual | musicbrainz`
- **`confidence`**: `high | medium | low`

Regla: *nunca descartar en silencio*. Todo lo `low` entra a la cola de revisión del admin; todo lo `manual` gana sobre cualquier re-scan.

### 5.4 Detección de duplicados

| Nivel | Criterio | Acción |
|---|---|---|
| Archivo exacto | `sha256` idéntico | No se sube: se reutiliza el `track_file` y solo se crea la nueva `release_track` |
| Archivo alterno | Misma edición + misma grabación + bitrate/formato distinto | Segundo `track_file` de la misma `release_track` |
| Edición | Misma grabación en single y en álbum | **No es duplicado**: dos `release_tracks` con el mismo `recording_id` |
| Grabación | Artistas + título normalizado + duración ±2 s, sin coincidencia exacta | `recording_candidates`, revisión humana |
| Fingerprint | Chromaprint (futuro) | Solo si el volumen lo justifica |

Regla clave: **el título por sí solo nunca fusiona dos grabaciones**. Un remix, una versión en directo o un radio edit son grabaciones distintas aunque compartan título.

---

## 6. CLI `musicapp-sync`

### 6.1 Por qué

Con 50k archivos (~400 GB), subir por navegador es inviable, y hacer que el servidor descargue cada MP3 solo para leer etiquetas es absurdo. El CLI:

- Lee el archivo **una sola vez** (hash + tags + técnicos + carátula).
- Sube **solo el audio y la carátula original**, no reintenta trabajo ya hecho.
- Registra metadatos crudos en la API.
- Es **reanudable**: estado en SQLite local.

### 6.2 Comandos

```bash
# Auditoría: NO sube nada. Genera informe HTML + JSON. (M0)
musicapp-sync scan --root "D:\Musica" --out informe.html --json informe.json

# Sincronización reanudable (M2, implementado)
musicapp-sync sync --root "D:\Musica" \
  --api https://musicapp-api-production.up.railway.app \
  --concurrency 4 \
  --skip-existing
```

Las credenciales se piden por consola o se leen de `MUSICAPP_USERNAME`,
`MUSICAPP_PASSWORD` y `MUSICAPP_TOTP`. Flags: `--dry-run`, `--force`,
`--limit N`, `--state ruta.db`, `--skip-existing=false`.

### 6.3 Flujo por archivo

```
walk (determinista, ordenado)
 ├─ sha256 + tamaño + técnicos (una pasada, archivo en memoria)
 ├─ parse ID3 → raw tags JSON
 ├─ extrae APIC → art/raw/{sha}.{ext}  (si existe y es >= 300px)
 ├─ POST /v1/ingest/check        → ¿existe el hash? → solo vincular
 ├─ POST /v1/ingest/presign      → PUT del audio a B2
 ├─ PUT de la carátula           → art/raw/{sha}.{ext}
 ├─ POST /v1/ingest/complete     → {hash, raw_tags, técnicos, art_key}
 └─ guardar estado en SQLite local
```

### 6.4 Estado local (SQLite)

```sql
CREATE TABLE local_files (
  path        TEXT PRIMARY KEY,
  size        INTEGER NOT NULL,
  mtime       INTEGER NOT NULL,
  sha256      TEXT,
  status      TEXT NOT NULL, -- pending | uploading | uploaded | skipped | error
  error       TEXT,
  updated_at  INTEGER NOT NULL
);
```

Reanudar = releer `local_files`, saltar `uploaded`/`skipped` cuyo `(size, mtime)` no cambió.

### 6.5 Salida y ergonomía

- Progreso por archivo y resumen final: subidos, vinculados, omitidos, errores y bytes.
- `--dry-run` valida etiquetas y hashes sin red.
- Código de salida ≠ 0 si hay errores (útil para scripts).
- La contraseña se pide sin eco; el TOTP se puede pasar por entorno.
- Pendiente: barra con ETA y `--log-json`.

---

## 7. Backblaze B2 + Cloudflare

### 7.1 Layout de objetos

```
audio/{sha256}.mp3              # inmutable, deduplicado por contenido
art/raw/{sha256}.jpg            # carátula original extraída
art/{release_id}/300.jpg        # grid / listas
art/{release_id}/600.jpg        # detalle de edición
art/{release_id}/1200.jpg       # pantalla completa
```

### 7.2 Reglas

| Aspecto | Decisión |
|---|---|
| Audio | URL presignada S3, TTL streaming **15 min**, TTL descarga **60 min** |
| Arte | URL pública inmutable (nombre = hash de contenido), `Cache-Control: public, max-age=31536000, immutable` |
| Subida | Multipart presignado directo a B2 (CLI y admin) |
| Credenciales | Application Keys **scoped por bucket y por capacidad**; el repo nunca las contiene |
| Egress | Cloudflare (Bandwidth Alliance) → $0 |
| Cache key | Arte sin query string → cacheable; audio con query firmada → no cacheado (correcto) |

### 7.3 ⚠️ Riesgo a validar en M1

**Compatibilidad Cloudflare ↔ URLs presignadas S3 de B2.** Hay que confirmar, con una prueba real, que:

1. El SDK genera la firma usando el hostname de Cloudflare (endpoint custom).
2. Cloudflare preserva query string, `Range` y headers en las peticiones.
3. Un 403 por expiración se comporta de forma predecible.

Si falla, plan B: *download authorization tokens* nativos de B2 (`?Authorization=`) o un Worker que valide un JWT propio.

---

## 8. Modelo de datos

### 8.1 Entidades

Cuatro niveles, porque **una canción no es una edición ni un archivo**:

```
release (edición)  ──< release_tracks >──  recording (grabación)
                            │
                   release_track_files
                            │
                     track_files (archivo)
```

- **`recording`** = la canción canónica. Es lo que se busca, se marca favorito y se pone en una playlist.
- **`release`** = la edición donde aparece: álbum, single, EP, recopilatorio, banda sonora, directo.
- **`release_track`** = posición de una grabación dentro de una edición (disco/pista).
- **`track_file`** = el MP3 físico. Se relaciona con las posiciones mediante `release_track_files`; puede servir a varias ediciones y tener versiones alternas.

Así `BICHOTA (single)` y `KG0516` son dos ediciones y **una sola grabación**. Un remix, radio edit o remaster es **otra grabación**, no un duplicado. Nada se borra por tener el mismo título.

```sql
-- Identidad y acceso
users                 (id, username, password_hash, role, totp_secret, disabled, created_at)
sessions              (id, user_id, refresh_hash, device_name, platform,
                       expires_at, last_seen, revoked_at)

-- Catálogo
artists               (id, name, sort_name, name_norm, mbid, created_at)
artist_aliases        (id, artist_id, alias, alias_norm)
labels                (id, name, name_norm)
genres                (id, name, name_norm)
releases              (id, title, title_norm, album_artist_id, release_type,
                       is_compilation, year, label_id, disc_count, mbid, deleted_at)
recordings            (id, title, title_norm, duration_ms, genre_id, composer,
                       mbid, search_vector, deleted_at)
recording_artists     (recording_id, artist_id, position, role)   -- primary/featured/remixer/producer
recording_genres      (recording_id, genre_id)
release_tracks        (id, release_id, recording_id, title NULL, track_no,
                       track_total, disc_no, disc_total)
track_files           (id, sha256 UNIQUE, bitrate, sample_rate, channels, vbr,
                       size_bytes, duration_ms, storage_key, art_key)
release_track_files   (release_track_id, track_file_id, is_primary)
raw_tags              (track_file_id PK, jsonb)                   -- TOAST comprimido
artwork               (id, release_id, source_sha256, width, height, variants jsonb)

-- Correcciones humanas (ganan sobre cualquier re-scan)
recording_overrides     (recording_id, field, value, updated_by, updated_at)
release_overrides       (release_id, field, value, updated_by, updated_at)
release_track_overrides (release_track_id, field, value, updated_by, updated_at)

-- Curaduría y usuario (todo apunta a recordings)
playlists             (id, owner_id NULL, title, description, is_featured, created_at)
playlist_items        (id, playlist_id, recording_id, position, added_at)
smart_playlists       (id, owner_id, name, rules jsonb)
favorites             (user_id, recording_id, created_at)
release_favorites     (user_id, release_id, created_at)
play_history          (id, user_id, recording_id, release_track_id NULL, played_at, ms_played,
                       completed, client_event_id)
playback_positions    (user_id, recording_id, position_ms, updated_at)

-- Operación
ingest_batches        (id, started_at, finished_at, files_total, files_ok, files_err, source)
ingest_errors         (id, batch_id, path, error, created_at)
review_queue          (id, track_file_id, field, reason, resolved_at)
recording_candidates  (id, release_track_id, candidate_recording_id, score,
                       duration_delta_ms, status, resolved_at, resolved_by)
```

`release_type` ∈ `album | single | ep | compilation | soundtrack | live | other`. La heurística inicial (1 pista → single, 2–3 → EP, 4+ → álbum) es solo una propuesta; el admin la corrige con un override.

### 8.2 Índices

```sql
CREATE UNIQUE INDEX ON track_files (sha256);
CREATE INDEX ON release_track_files (track_file_id);
CREATE UNIQUE INDEX ON release_track_files (release_track_id) WHERE is_primary;
CREATE INDEX ON release_tracks (release_id);
CREATE INDEX ON release_tracks (recording_id);
CREATE INDEX ON release_tracks (release_id, disc_no, track_no);  -- NO único
CREATE INDEX ON recordings (updated_at);          -- delta sync Android
CREATE INDEX ON recordings USING gin (search_vector);
CREATE INDEX ON recordings USING gin (title_norm gin_trgm_ops);
CREATE INDEX ON recording_artists (artist_id);
CREATE INDEX ON releases (album_artist_id);
CREATE INDEX ON releases (release_type);
CREATE INDEX ON artists USING gin (name_norm gin_trgm_ops);
CREATE INDEX ON releases USING gin (title_norm gin_trgm_ops);
```

`search_vector` = `to_tsvector('simple', unaccent(title || ' ' || composer))`, y el worker lo amplía con los artistas y la edición. La búsqueda de texto usa `unaccent` + `pg_trgm`.

`release_tracks` **no** tiene índice único por posición a propósito: existen ediciones reales con números repetidos. El importador los detecta y los manda a la cola de revisión en lugar de rechazar el archivo.

### 8.3 Notas

- **Volumen**: 50k grabaciones ≈ pocos MB de filas + `raw_tags` (~150 MB con TOAST). Postgres sin particionar sobra.
- **`raw_tags`**: JSONB comprimido por TOAST. Si crece demasiado, mover a tabla aparte o a B2 con referencia.
- **`track_files` + `release_track_files`**: el archivo es físico y se deduplica por `sha256`; una o varias posiciones de edición lo referencian. El mismo archivo exacto en un single y en un álbum se sube y se guarda **una vez**. `is_primary` elige la versión que suena, las demás quedan como alternativas.
- **Identidad de grabación**: artistas normalizados + título normalizado + duración ±2 s. Los emparejamientos dudosos van a `recording_candidates` y los resuelve una persona; nunca se decide por título solo.
- **Soft delete + `updated_at`** en `releases` y `recordings`, para el endpoint de delta.
- **Singles y álbumes conviven**: el single no se oculta ni se borra; la ficha de la grabación muestra «aparece en».

---

## 9. API REST (v1)

Contrato en **OpenAPI 3.1**; de ahí se genera el cliente Kotlin. Errores en formato RFC 9457.

### 9.1 Público / cliente

```
POST   /v1/auth/login
POST   /v1/auth/refresh
POST   /v1/auth/logout
GET    /v1/me

GET    /v1/library/delta?since=          # cursor + tombstones
GET    /v1/artists?after=&limit=
GET    /v1/artists/{id}                  # incluye álbumes, singles/EPs y apariciones
GET    /v1/releases?after=&limit=&type=album|single|ep|compilation&sort=title|newest
GET    /v1/releases/{id}                 # con sus release_tracks
GET    /v1/recordings/{id}               # grabación + "aparece en" (ediciones)
GET    /v1/recordings/{id}/stream        # → 302 a URL firmada (TTL 15 min)
GET    /v1/recordings/{id}/playback      # → JSON {url} firmada (TTL 60 min)
GET    /v1/recordings/{id}/download      # → 302 a URL firmada (TTL 60 min)
GET    /v1/search?q=&type=

GET    /v1/playlists
POST   /v1/playlists
GET    /v1/playlists/{id}
PATCH  /v1/playlists/{id}
DELETE /v1/playlists/{id}
POST   /v1/playlists/{id}/items
DELETE /v1/playlists/{id}/items/{itemId}

GET    /v1/favorites
PUT    /v1/favorites/{recordingId}
DELETE /v1/favorites/{recordingId}
PUT    /v1/releases/{id}/favorite
DELETE /v1/releases/{id}/favorite
POST   /v1/history/plays
GET    /v1/history/recent
GET    /v1/playback-positions
PUT    /v1/playback-positions/{recordingId}
```

Implementado en M2: `artists`, `releases`, `recordings`, `stream`, `download`,
`releases/{id}/art` y `search`, con autenticación Bearer, paginación por cursor
y errores RFC 9457. La búsqueda usa `title_norm`/`name_norm` + `pg_trgm`
mientras el worker de normalización rellena `search_vector`.

Implementado en M4a: `favorites` y `playlists` por usuario, con aislamiento de
propietario, validación de UUID y carátulas firmadas en lote para las
grabaciones que no tienen arte propio.

### 9.2 Ingesta (CLI / admin)

```
POST   /v1/ingest/check       # [sha256] → {existing:[...], missing:[...]}
POST   /v1/ingest/presign     # {sha256, size, parts} → URL simple o multipart
POST   /v1/ingest/complete    # {manifest.Track, upload_id?, parts?} → catálogo
POST   /v1/ingest/batch       # abrir/cerrar lote, progreso (M2)
```

### 9.3 Administración

```
GET    /v1/admin/users
POST   /v1/admin/users
PATCH  /v1/admin/users/{id}
GET    /v1/admin/sessions
DELETE /v1/admin/sessions/{id}

GET    /v1/admin/review-queue?status=&after=&limit=
POST   /v1/admin/review-queue/{id}/resolve
POST   /v1/admin/recordings/{id}/overrides
POST   /v1/admin/releases/{id}/overrides
POST   /v1/admin/artists/merge
POST   /v1/admin/releases/merge
GET    /v1/admin/recording-candidates?status=pending
POST   /v1/admin/recording-candidates/{id}/resolve
POST   /v1/admin/recordings/bulk-edit   # síncrono, máx. 5000
POST   /v1/admin/reconcile
GET    /v1/admin/batches
GET    /v1/admin/stats
```

Implementado en M2: `stats`, `reconcile`, la cola de revisión, candidatos con
fusión de grabaciones, overrides de grabación/edición y edición masiva de
compositor/género. `bulk-edit` es síncrono y está acotado a 5000 grabaciones;
cuando el catálogo crezca se moverá a un job. Los merges de artistas y
ediciones, `batches` y la UI React quedan para el siguiente corte.

### 9.4 Convenciones

- Paginación **por cursor** (`?after=`) siempre; nunca `OFFSET`.
- `GET` con cache headers y ETag donde aplique.
- Rate limit global + estricto en `/auth/login`.
- Versionado por prefijo `/v1`.

---

## 10. Autenticación y seguridad (instancia privada expuesta)

| Aspecto | Decisión |
|---|---|
| Registro | ❌ No existe. El admin crea la cuenta y muestra una contraseña temporal una vez |
| Email | ❌ No se necesita servidor de correo. Reset de contraseña lo hace el admin |
| Contraseñas | Argon2id, parámetros calibrados |
| Access token | JWT, 15 min, con `sub`, `role`, `sid` |
| Refresh token | Rotativo, 30–90 días, **hash en DB**, revocable por dispositivo |
| Dispositivos | Listado y revocación individual desde el admin |
| 2FA | TOTP **obligatorio para `admin`** |
| Rate limit | Login por IP y por usuario; API global |
| Claves B2 | *Scoped* por bucket y capacidad; fuera del repo y del build |
| Transporte | HTTPS obligatorio (Fly + Cloudflare) |
| Auditoría | Log de accesos admin y cambios de metadatos |

**Supuesto:** la biblioteca es **compartida** entre todos los usuarios autenticados. La visibilidad selectiva por usuario queda fuera de v1.

---

## 11. Panel admin (React)

### 11.1 Funciones

- **Usuarios**: alta, desactivar, reset de contraseña, reset de TOTP, revocar sesiones.
- **Subida**: drag-and-drop de carpetas (multipart presignado), con dedupe en vivo. Para volúmenes grandes, recordatorio de usar el CLI.
- **Salud de metadatos**: % sin carátula, sin año, artistas duplicados, ediciones huérfanas, tipos de edición sin confirmar.
- **Edición masiva**: seleccionar 200 grabaciones → cambiar artistas/género → corre como **job**.
- **Merge de entidades**: artistas y ediciones con previsualización ("¿unir *Beatles* y *The Beatles*?"), y resolución de `recording_candidates`.
- **Cola de revisión**: reproductor al lado, diff de etiqueta original vs normalizada, confianza visible.
- **Carátulas**: reemplazar, elegir entre varias, recortar.
- **Lotes**: progreso y errores de cada `ingest_batch`.
- **Curaduría**: publicar listas destacadas, gestionar temporadas/colecciones.

### 11.2 Reglas de rendimiento

- Tablas **virtualizadas** + paginación servidor.
- Nunca cargar la biblioteca completa en memoria.
- Toda operación sobre >100 registros se encola como job con progreso.
- `wavesurfer.js` solo en la vista de detalle, no en listas.

### 11.3 Implementado en M2

- Login TOTP, refresh automático y cierre de sesión.
- Resumen con contadores y reconciliación manual.
- Cola de revisión con filtros, detalle de tags originales y overrides de
  grabación/edición.
- Candidatos de duplicados con fusión o rechazo.
- Edición masiva de compositor/género por artista o edición.
- Usuarios: alta, desactivación, reset de contraseña y TOTP, revocación de
  sesiones.
- Subida desde el panel: drag-and-drop de MP3, SHA-256 en el navegador, dedupe
  previo, `PUT` directo a B2 y registro en el catálogo con etiquetas y carátula
  extraídas en el servidor.
- Biblioteca de artistas en el panel con búsqueda, filtros “sin imagen” y “con
  ediciones”, y foto propia: recorte cuadrado, variantes 320/1080 px en B2 y
  marcador de iniciales cuando falta. La imagen de artista es siempre manual
  (sin proveedores).
- El panel se compila con Vite y se embebe en el binario de Go (`/admin`), sin
  CORS para la API ni despliegue separado. El bucket necesita una regla CORS
  para la subida directa (`admin set-cors`).

Pendiente: merge de artistas/ediciones, lotes de ingesta con job y curaduría.
La edición masiva es síncrona y está acotada a 5000 grabaciones; se moverá a job
cuando el catálogo lo exija.

---

## 12. App Android (Kotlin)

### 12.1 Arquitectura

- **UI**: Compose + Material 3, navegación tipada.
- **DI**: Hilt.
- **Datos**: Retrofit + kotlinx.serialization contra el OpenAPI; **Room** como caché de la biblioteca; Paging 3 con `RemoteMediator` (cursor).
- **Reproducción**: Media3 `ExoPlayer` + `MediaSessionService`, notificación, controles de auriculares/Bluetooth, audio focus.
- **Imágenes**: Coil 3.
- **Preferencias**: DataStore.
- **Offline**: `DownloadService` + `DownloadManager` + `SimpleCache`.

### 12.2 Pantallas

```
Inicio:      Escuchado recientemente | Recién agregados
Artista:     ediciones → pistas
Edición:     tipo (Álbum/Sencillo/EP), reproducir, aleatorio, guardar en biblioteca,
             descargar (toggle), agregar a la fila/lista, favoritos por pista
Cola:        orden actual, saltar, vaciar; aleatorio del reproductor sobre la cola
Navegación:  barra inferior y mini player visibles en todas las pantallas salvo reproductor y cola
Buscar:      Explorar (géneros/moods) + resultados con filtros
Biblioteca:  Tu biblioteca (favoritos, listas, álbumes, artistas, descargas)
Ajustes:     cuenta y sesiones, Wi-Fi-only, almacenamiento, privacidad, acerca de
```

El inicio combina el historial local de reproducción (DataStore, por
dispositivo) con las últimas ediciones publicadas (`/v1/releases?sort=newest`).
Las pestañas se reconstruyen una por una; el rediseño actual cubre inicio,
mini player y navegación inferior.

### 12.3 Sincronización

- `GET /v1/library/delta?since=` devuelve solo cambios + tombstones; Room aplica el delta.
- Paginación por cursor, nunca `OFFSET`.
- Refresco manual + al abrir app; sin polling agresivo.

### 12.4 ⚠️ Gotcha crítico: expiración de URLs firmadas

ExoPlayer resuelve la URI **una vez** por `MediaItem` y reutiliza la URL en los `Range` requests. Con TTL de 15 min, un track largo puede recibir **403 a mitad de reproducción**.

**Solución obligatoria:** `ResolvingDataSource` de Media3 que:

1. Intercepta la respuesta.
2. En `403/401`, pide URL nueva a la API.
3. Reintenta la petición exacta (mismo `Range`).

Esto va en M3 desde el primer día, no como parche.

### 12.5 Favoritos y listas (implementado)

El backend expone la biblioteca por usuario en `internal/library`:

```text
GET    /v1/favorites
PUT    /v1/favorites/{recordingId}      # idempotente
DELETE /v1/favorites/{recordingId}
GET    /v1/playlists
POST   /v1/playlists                    # {title, description?}
GET    /v1/playlists/{id}               # incluye items
PATCH  /v1/playlists/{id}               # {title?, description?}
DELETE /v1/playlists/{id}
POST   /v1/playlists/{id}/items         # {recording_id}
DELETE /v1/playlists/{id}/items/{itemId}
```

- Favoritos y listas apuntan a **grabaciones**, no a ediciones ni archivos.
- Las ediciones guardadas en la biblioteca van aparte, en `release_favorites`, con
  `PUT`/`DELETE /v1/releases/{id}/favorite`; `GET /v1/releases/{id}` devuelve
  `favorited` según el usuario. Un favorito de edición no marca sus pistas.
- Las listas son privadas: solo el propietario las ve y las modifica.
- `art_url` se firma en lote desde la primera edición que contiene la grabación.
- En Android viven en las pestañas **Favoritos** y **Listas** de la biblioteca;
  el selector de lista se abre desde el icono de la fila en la búsqueda.
- Añadir pistas a una lista desde una edición o desde la cola queda pendiente.

### 12.6 Offline (implementado)

- Descarga por pista desde favoritos, listas, búsqueda y ediciones; botón
  "Descargar" para todas las pistas con archivo de una edición.
- `DownloadManager` de Media3 con índice SQLite (`media3-database`) y cola
  persistente en `SimpleCache` (`NoOpCacheEvictor`): lo descargado no se evicta
  solo.
- Descarga **calidad original** (sin transcodificar) mediante
  `ProgressiveDownloader` con `MimeTypes.AUDIO_MPEG`.
- `ZoloDownloadService` corre en primer plano (`dataSync`) con notificación de
  progreso, así que las descargas siguen al salir de la app o bloquear el
  teléfono.
- La reproducción usa `CacheDataSource` sobre el mismo `SimpleCache`: una pista
  descargada suena sin red y sin volver a firmar URL. La clave de caché es
  `zolo://recording/{id}` en ambos caminos.
- Pestaña **Descargas** en la biblioteca: progreso, tamaño total, pausar /
  reanudar la cola, reintentar, reproducir y borrar por pista o todo.
- Al reabrir la app, las descargas pendientes se reanudan solas; la pausa
  manual dura mientras el proceso está vivo.

Pendiente: `DownloadHelper` para selección de pistas en HLS/DASH si algún día
hay transcodificación, descarga de listas completas desde la biblioteca,
selector WiFi-only, `Scheduler` para reintentar al recuperar red y métricas de
almacenamiento.

### 12.8 Escuchas e historial (implementado)

`internal/history` guarda y lee el historial de cada usuario. Es la base de los
futuros agregados (populares globales, canciones y artistas similares).

- `POST /v1/history/plays` recibe lotes de hasta 200 escuchas. Cada evento lleva un
  `client_event_id` (UUID del dispositivo) con índice único por usuario: al cruzar
  el umbral se inserta y al terminar la pista se reenvía para actualizar
  `ms_played`/`completed` sin duplicar. Una grabación inexistente se ignora sin
  fallar el lote.
- Una escucha cuenta a partir de **30 s o la mitad de la pista**, lo que ocurra
  primero. Android la envía en cuanto cruza el umbral, sin esperar al cambio de
  pista, así no se pierde si se cierra la app; al terminar la actualiza desde la
  cola persistente de `HistoryRepository`.
- `GET /v1/history/recent?limit=` devuelve las últimas grabaciones distintas del
  usuario, de la más reciente a la más antigua. Es la fuente de "Escuchado
  recientemente" en Inicio; el historial local de DataStore queda como respaldo
  cuando el servidor no responde.
- Los endpoints solo devuelven agregados del propio usuario, nunca el historial de
  otro. Borrar la cuenta elimina sus escuchas por `ON DELETE CASCADE`.
- **Privacidad**: el registro de escuchas se informa en la política de privacidad y
  queda activo siempre, sin consentimiento ni interruptor en Ajustes. Los eventos
  crudos se conservan 12 meses; los agregados derivados no caducan.

Pendiente: job nocturno de agregados (`recording_stats`, co-escucha), endpoints de
populares y similares, y sincronización entre dispositivos de "Escuchado
recientemente".

### 12.7 Roku (Zolo)

MVP de TV en `roku/`:

- Login con usuario/contraseña y TOTP solo si la cuenta lo exige.
- Artistas paginados con `after`; ediciones por artista; pistas por edición.
- Reproducción MP3 con el nodo `Audio`; controles anterior / pausa / siguiente.
- Tokens en `roRegistrySection` y refresh automático una vez ante `401`.
- Arte y playback con URL firmada de B2, sin cabecera `Authorization`.

Pendiente: búsqueda, cola persistente, reanudación entre sesiones y probar en
hardware Roku. Se empaqueta con `roku/tools/package.ps1` y BrighterScript.

---

## 13. M0 — Auditoría de metadatos (primer entregable)

### 13.1 Objetivo

Conocer **la realidad** de la biblioteca antes de escribir el pipeline, y dejar el núcleo de ingesta como base del `sync`.

### 13.2 Entrada

**20–50 archivos representativos**, incluyendo a propósito los casos feos:

- Sin carátula.
- Con acentos y caracteres no ASCII.
- Compilaciones (`Various Artists`).
- Sin tags, con estructura de carpetas correcta (`Artista/Álbum/01 - Tema.mp3`).
- Nombres con `_`, `(Official Video)`, prefijos numéricos.
- Con `feat.` en distintos formatos.
- Con tags duplicados o truncados si hay.

### 13.3 Informe

`musicapp-sync scan` produce **HTML + JSON** con:

| Sección | Métricas |
|---|---|
| Inventario | Total de archivos, tamaño, tipos |
| Versión ID3 | sin tag / v1 / v2.2 / v2.3 / v2.4 / mixto |
| Presencia por campo | artista, álbum, album artist, título, pista, disco, año, género, sello, compositor, carátula |
| Encoding | UTF-16 inválido, UTF-8 en Latin-1, mojibake — **con ejemplos concretos** |
| Duplicados | exactos (hash) y casi-duplicados (fuzzy + duración ±2 s) |
| Ediciones | cuántos álbumes, EPs, singles; candidatos a merge; compilaciones y multi-disco |
| Carátulas | faltantes, <300 px, >2 MB |
| Discrepancias | nombre de archivo vs etiqueta |
| Top problemas | artistas/álbumes más sucios |

### 13.4 Fixtures de regresión

Se quedan en `testdata/mp3/` de forma permanente:

```
v23_utf8_disguised_latin1.mp3
v23_utf16_no_bom.mp3
v23_duplicate_tags_at_end.mp3
v24_utf8.mp3
v1_only.mp3
no_tags_folder_structure.mp3
trck_03_of_12.mp3
tpe1_feat_variants.mp3
cover_png_8mb.mp3
cover_300px.mp3
tpos_1_of_2.mp3
genre_numeric.mp3
```

### 13.5 Salida esperada

1. Informe sobre la muestra real.
2. Lista de **reglas de normalización confirmadas** por los datos.
3. **Tabla de excepciones** inicial (artistas con `&`, `/`, etc.).
4. `internal/id3` + `pkg/normalize` con tests verdes.

---

## 14. Roadmap

| Hito | Entregable | Estimación |
|---|---|---|
| **M0** | `musicapp-sync scan`, informe sobre la muestra, reglas y fixtures | 1–2 sem |
| **M1** | Backend: schema, migraciones, auth multi-usuario, API de ingesta, B2+Cloudflare validado, deploy en Fly | 2–3 sem |
| **M2** | `sync` reanudable, pipeline de normalización, admin de revisión y edición masiva | 2–3 sem |
| **Roku Zolo** | Login, artistas, ediciones, pistas y reproducción streaming (MVP) | implementado; validar en hardware |
| **M3** | Android: login, biblioteca paginada, reproducción background, `ResolvingDataSource` | 2–3 sem |
| **M4a** | Favoritos y listas (API + Android) | implementado |
| **M4b** | Offline (Media3), pulido, métricas | offline implementado; faltan métricas |
| **M4c** | Rediseño de UI: inicio con dos rieles, mini player y navegación inferior | en curso; Buscar/Biblioteca/Ajustes pendientes |
| **M4d** | Escuchas e historial en el servidor (base de populares y similares) | captura y reciente implementados; faltan agregados |

**Total: ~10 semanas a tiempo parcial.**

La subida inicial de ~400 GB se lanza en M2 y corre en paralelo al desarrollo del cliente.

M0 y M1 pueden solaparse parcialmente. **No se empieza el cliente Android hasta que la biblioteca esté limpia**: probar la app sobre datos sucios es frustrante y oculta bugs reales.

---

## 15. Riesgos

| Riesgo | Impacto | Mitigación |
|---|---|---|
| Cloudflare no soporta bien presign de B2 | Alto | Validar en M1; plan B: tokens nativos o Worker con JWT |
| Ingesta de 400 GB interrumpida | Alto | Estado SQLite + reanudabilidad desde M2 |
| `raw_tags` agota el plan free de Neon | Medio | Postgres de pago o mover `raw_tags` a B2 |
| Mojibake / splits de artista irresolubles al 100% | Medio | Revisión humana desde el día uno + confianza por campo |
| URLs firmadas expiran a mitad de track | Medio | `ResolvingDataSource` obligatorio en M3 |
| Complejidad del admin crece sin control | Medio | Jobs asíncronos, tablas virtualizadas, alcance fijo |
| Uso público no autorizado de la instancia | Bajo | Sin registro, invitación manual, TOTP admin, rate limit |
| Pérdida de la DB (la música se puede re-subir) | Medio | Backup diario de Postgres; B2 es la fuente de verdad del audio |

**Nota legal:** al ser una instancia privada de uso personal/familiar no se plantea distribución pública. Mantenerla así (invitación, sin catálogo público).

---

## 16. Estructura del repositorio

```
musicapp/
├─ cmd/
│  ├─ api/main.go          # servidor HTTP
│  ├─ worker/main.go       # procesos River
│  └─ sync/main.go         # CLI (scan + sync)
├─ internal/
│  ├─ config/
│  ├─ db/                  # pgx + sqlc generado
│  ├─ migrations/
│  ├─ id3/                 # parser MP3 + decodificación de encoding
│  ├─ meta/                # normalización, clustering, fuzzy
│  ├─ art/                 # extracción, resize, encode
│  ├─ storage/             # B2 (S3), presign
│  ├─ auth/                # jwt, argon2, sesiones, totp
│  ├─ ingest/              # lógica compartida api + sync
│  ├─ jobs/                # workers River
│  └─ api/                 # handlers, middleware, DTOs
├─ pkg/
│  ├─ manifest/            # tipos compartidos CLI ↔ API
│  └─ normalize/           # reglas puras, testeables
├─ web/                    # React admin
├─ android/                # Kotlin
├─ roku/                   # canal Zolo (BrightScript/SceneGraph)
├─ testdata/mp3/           # fixtures rotos
├─ docs/
│  ├─ PLAN.md              # este documento
│  └─ adr/                 # decisiones de arquitectura
├─ fly.toml
└─ docker-compose.yml      # Postgres + MinIO local para desarrollo
```

**Desarrollo local:** MinIO emula B2 (S3) sin gastar tráfico ni depender de la red. `docker-compose.yml` levanta Postgres + MinIO.

---

## 17. Siguiente paso

1. Conseguir la **muestra de 20–50 MP3** (bloqueo único de M0).
2. Implementar `internal/id3`, `pkg/normalize` y `cmd/sync scan`.
3. Ejecutar el informe, revisar resultados y ajustar reglas.
4. Pasar a M1 (backend).
