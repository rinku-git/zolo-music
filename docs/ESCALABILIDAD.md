# Escalabilidad — MusicApp

> Objetivo: mantener la API por debajo de los SLO con **~5.000 cuentas
> registradas y ~500 usuarios concurrentes** (~300–500 req/s de pico), con una
> infraestructura razonable: PostgreSQL + PgBouncer, Redis opcional, Cloudflare
> delante de B2 para arte y para el rate limit de borde. El audio **nunca** pasa
> por la API: los clientes siguen recibiendo URLs firmadas o 302 a B2/CDN.

Este documento resume las fases 0–4 aprobadas. El procedimiento operativo está
en [`RUNBOOK.md`](RUNBOOK.md); los scripts de carga en [`loadtest/`](../loadtest/README.md).

---

## 1. SLO y modelo de carga

| Superficie | SLO |
|---|---|
| Catálogo y búsqueda (`/v1/artists`, `/v1/releases`, `/v1/search`, géneros, moods, detalles) | p95 < 200 ms |
| Historial y favoritos (`/v1/history/*`, `/v1/favorites*`, `/v1/playlists*`, `/v1/me`) | p95 < 150 ms |
| Global HTTP | p99 < 500 ms |
| Errores 5xx | < 0,1 % |
| Pool PostgreSQL | sin agotamiento (`musicapp_db_pool_acquire_total{result="empty"}` estable) |

Modelo: lecturas mayoritarias (catálogo/búsqueda), escrituras de historial en
lotes (hasta 200 eventos por petición) y tráfico de administración esporádico.
Las cuentas siguen siendo **privadas**, creadas a mano por invitación; no hay
registro público ni recuperación por email.

---

## 2. Qué se implementó (fases 0–2)

### Fase 0 — Observabilidad y línea base

- **Prometheus** en `cmd/api` y `cmd/worker` (`internal/metrics`), registro
  aislado con colectores de Go, proceso y pool de PostgreSQL.
  - API: `/metrics` (protegido con `MUSICAPP_METRICS_TOKEN` si está definido).
  - Worker: servidor propio en `MUSICAPP_WORKER_METRICS_ADDR` (`:9091`).
  - Métricas clave: `musicapp_http_requests_total`,
    `musicapp_http_request_duration_seconds`,
    `musicapp_http_in_flight_requests`, `musicapp_rate_limit_fallbacks_total`,
    `musicapp_job_runs_total`, `musicapp_job_duration_seconds`,
    `musicapp_argon2_in_flight`,
    `musicapp_db_pool_connections{state=...}`,
    `musicapp_db_pool_acquire_total{result=...}`,
    `musicapp_db_pool_acquire_duration_seconds_total`.
- **`pg_stat_statements`** se intenta habilitar en la migración `0008`; si el
  proveedor no lo permite, la migración continúa y se documenta la limitación.
- **pprof** opcional en la API (`MUSICAPP_PPROF_ENABLED=true`) bajo
  `/debug/pprof/`, con token `MUSICAPP_PPROF_TOKEN` (Bearer, `X-Metrics-Token`
  o `?token=`). Nunca se expone por defecto.
- **Línea base k6**: `loadtest/smoke.js`, `loadtest/load.js` (500 VUs) y
  `loadtest/soak.js`, con umbrales SLO codificados.

### Fase 1 — Autenticación, rate limit y pool

- **Cachés locales de auth** (`internal/auth`):
  - usuario por ID con TTL 10 s y sesión por ID con TTL 5 s;
  - `requireAuth` valida la sesión con `ValidateSession` sin consultar
    `users` en cada petición;
  - las mutaciones (`UpdateUser`, `ResetTOTP`, `SetAvatar`, `RevokeSession`,
    logout/refresh) refrescan o invalidan la caché en el mismo proceso.
  - Con varias réplicas, una revocación hecha en otra réplica se nota como
    máximo tras el TTL de sesión (5 s). Es el compromiso aceptado.
- **Rate limit distribuido** (`internal/api/ratelimit.go`): ventana fija atómica
  en Redis (Lua) por IP/usuario; si Redis falla o no está configurado, cae a
  memoria local y expone `musicapp_rate_limit_fallbacks_total`. IP de cliente
  resuelta solo a través de proxies de confianza (`MUSICAPP_TRUSTED_PROXIES`,
  IPs o CIDR): se aceptan `Fly-Client-IP` y `X-Forwarded-For` únicamente si la
  conexión viene de un proxy confiable. Cloudflare puede añadir además un rate
  limit de borde.
- **Argon2id con semáforo** (`internal/auth/password.go`): limita hashes
  concurrentes (`MUSICAPP_ARGON2_CONCURRENCY`, por defecto 2) para evitar que
  picos de login/reset consuman toda la CPU. El login y refresh están limitados
  por IP y usuario.
- **Pool y timeouts configurables** (`internal/config`, `internal/db`): tamaño
  máximo/mínimo, idle, lifetime, `statement_timeout` por startup packet,
  `application_name` y modo de ejecución de pgx. El valor por defecto `exec`
  evita sentencias preparadas con nombre y es seguro con **PgBouncer en
  transaction pooling**; alternativas válidas: `simple_protocol`,
  `cache_describe`, `describe_exec`, `cache_statement` (esta última solo si
  PgBouncer tiene `max_prepared_statements` o no se usa transaction pooling).
- **`/readyz` cacheado** (`MUSICAPP_READYZ_CACHE_SECONDS`, 5 s por defecto):
  evita que cada scrape de Railway/Cloudflare pingue PostgreSQL y B2. Un fallo
  también se cachea durante el TTL; con `-1` se desactiva.
- **Límites y logging**: cuerpo JSON máximo configurable
  (`MUSICAPP_MAX_BODY_BYTES`), logs de acceso desactivables
  (`MUSICAPP_ACCESS_LOG=false`) o dejados en JSON estructurado.
- **Cliente del CLI** (`internal/apiclient`): `http.Transport` explícito con
  `MaxIdleConns=100`, `MaxIdleConnsPerHost=32`, idle 90 s,
  `TLSHandshakeTimeout=10s`, `ResponseHeaderTimeout=60s`. El sincronizador
  agrupa llamadas `Check` por lotes (`checkBatcher`, ventana 15 ms, hasta 200
  hashes) y protege el estado del runner con mutex.

### Fase 2 — Esquema, historial y catálogo

- **Historial en lotes**: `history.Record` hace un único SQL con
  `unnest`/CTE:
  1. deduplica `client_event_id` dentro del lote (conserva el primer
     `played_at`/`recording_id`, acumula `ms_played` y `completed`);
  2. valida que las grabaciones existan y no estén borradas;
  3. reclama la idempotencia global en `play_history_events(user_id,
     client_event_id)`;
  4. inserta escuchas nuevas o actualiza las existentes;
  5. cuenta solo las nuevas como `accepted` (contrato existente).
- **Particionado mensual de `play_history`** (`0009`): rango por `played_at`,
  particiones del mes actual + 2 meses (configurable con
  `MUSICAPP_HISTORY_PARTITION_AHEAD_DAYS`), partición `DEFAULT` para fechas
  antiguas/futuras de clientes offline, función
  `ensure_play_history_partitions(ahead_days)` y retención
  `prune_play_history(retention_days)` (365 días por defecto, alineado con
  `docs/PRIVACIDAD.md`). El worker crea particiones y aplica retención en cada
  pasada; usa `pg_advisory_xact_lock` (seguro en transaction pooling).
  La retención elimina particiones antiguas y limpia rollups por usuario; los
  contadores globales de `recording_stats` son acumulados y no se decrementan.
- **Rollups**:
  - `recording_stats(recording_id, plays, last_played_at)` para populares y
    ordenación de géneros/moods;
  - `user_recording_history(user_id, recording_id, last_played_at)` para
    `/v1/history/recent` sin escanear todo el historial;
  - trigger `play_history_rollup` tras insertar en `play_history`.
  - `Recent` lee el rollup y conserva la forma de respuesta.
- **Búsqueda y catálogo**:
  - `Search` combina FTS (`websearch_to_tsquery('simple', unaccent(...))`
    contra `recordings.search_vector`, índice GIN) con ramas `UNION`
    indexadas por trigram sobre `title_norm` y artista principal; se eliminó el
    `OR` que impedía usar índices.
  - `searchReleases` usa `UNION` por título o artista del álbum.
  - `ArtistPopular` y `recordingsByGenres` leen `recording_stats`.
- **Índices compuestos** (`0008`) para tracks de edición, archivos, releases por
  artista, grabaciones por género, artistas/géneros de grabación, favoritos,
  playlists y sesiones. Los índices trigram/GIN de búsqueda ya existían en
  `0001`/`0002` y no se duplican.
- **Caché de estadísticas admin** (`/v1/admin/stats`): TTL configurable
  (`MUSICAPP_STATS_CACHE_SECONDS`, 15 s; `-1` la desactiva) e invalidación
  inmediata en cada mutación de la API admin (revisión, candidatos, edición
  masiva, overrides, reconcile, subida/ingesta completada, arte de artista).
  Un worker que reconcilia en otro proceso puede tardar como máximo el TTL en
  verse reflejado.
- **Paginación opcional**: `limit` y `offset` en
  `/v1/admin/users`, `/v1/admin/sessions`, `/v1/favorites` y `/v1/playlists`.
  Sin parámetros se conserva el comportamiento anterior (lista completa; las
  sesiones mantienen su tope histórico de 500). Con parámetros: `limit` por
  defecto 200 (máx. 1000; sesiones 100/máx. 500), `offset` no negativo;
  respuesta 400 `invalid_pagination` si son inválidos.
- **River / jobs**: la integración de River sobre PostgreSQL se mantiene
  **diferida** en esta fase. El worker actual expone métricas de ejecución y
  ejecuta reconciliación, particiones y retención de forma idempotente; los
  handlers de reconciliación/edición masiva siguen siendo síncronos y acotados
  (ver `internal/jobs/doc.go`). Motivo: no se pudo verificar la API de River
  contra PostgreSQL real en este entorno (sin Docker/psql) y no se quiere
  introducir una cola sin probar la compatibilidad de versiones. La puerta de
  entrada está aislada en `internal/jobs` para adoptarla más adelante.

---

## 3. Variables de entorno nuevas

Todas son opcionales y conservan el comportamiento previo si no se definen.
`0` en un TTL/entero suele significar “usar el valor por defecto”; para
desactivar las cachés de `readyz`/estadísticas usa `-1`.

| Variable | Defecto | Descripción |
|---|---|---|
| `MUSICAPP_DB_MAX_CONNS` | `10` | Máximo de conexiones del pool por proceso |
| `MUSICAPP_DB_MIN_CONNS` | `1` | Mínimo de conexiones del pool |
| `MUSICAPP_DB_MAX_CONN_IDLE_SECONDS` | `300` | Tiempo máximo inactivo de una conexión |
| `MUSICAPP_DB_MAX_CONN_LIFETIME_SECONDS` | `3600` | Vida máxima de una conexión |
| `MUSICAPP_DB_STATEMENT_TIMEOUT_MS` | `5000` | `statement_timeout` por conexión |
| `MUSICAPP_DB_QUERY_EXEC_MODE` | `exec` | Modo pgx: `exec`, `simple_protocol`, `cache_describe`, `describe_exec`, `cache_statement` |
| `MUSICAPP_REDIS_URL` | vacío | Si se define, activa rate limit distribuido; `redis://...` o `rediss://...` |
| `MUSICAPP_TRUSTED_PROXIES` | vacío | Lista separada por comas de IPs/CIDR de proxies confiables |
| `MUSICAPP_READYZ_CACHE_SECONDS` | `5` | TTL de la caché de `/readyz` (`-1` desactiva) |
| `MUSICAPP_ACCESS_LOG` | `true` | `false` desactiva el log por petición |
| `MUSICAPP_MAX_BODY_BYTES` | `2097152` | Tamaño máximo de cuerpos JSON |
| `MUSICAPP_ARGON2_CONCURRENCY` | `2` | Hashes Argon2id concurrentes por proceso |
| `MUSICAPP_METRICS_ENABLED` | `true` | Activa métricas Prometheus en API y worker |
| `MUSICAPP_METRICS_TOKEN` | vacío | Si se define, protege `/metrics` en API y worker |
| `MUSICAPP_PPROF_ENABLED` | `false` | Habilita `/debug/pprof/` en la API |
| `MUSICAPP_PPROF_TOKEN` | vacío | Token para pprof |
| `MUSICAPP_WORKER_METRICS_ADDR` | `:9091` (`:PORT` si está definido) | Dirección del servidor de métricas del worker; en Railway usa `PORT` para que `/healthz` funcione |
| `MUSICAPP_RECONCILE_INTERVAL_MINUTES` | `60` | Intervalo del worker (reconcile + mantenimiento) |
| `MUSICAPP_HISTORY_RETENTION_DAYS` | `365` | Retención del historial de escuchas |
| `MUSICAPP_HISTORY_PARTITION_AHEAD_DAYS` | `62` | Días de particiones futuras a crear |
| `MUSICAPP_STATS_CACHE_SECONDS` | `15` | TTL de `/v1/admin/stats` (`-1` desactiva) |
| `MUSICAPP_CDN_BASE_URL` | vacío | Base pública/CDN para URLs de arte (fase 3) |

Las variables de pool/timeouts se aplican en `cmd/api`, `cmd/worker` y
`cmd/admin`; Argon2 se configura en API y admin.

---

## 4. Infraestructura recomendada

### PostgreSQL + PgBouncer

- PgBouncer en modo **transaction pooling** delante de PostgreSQL.
- `MUSICAPP_DB_MAX_CONNS` por réplica debe dimensionarse junto con el pool de
  PgBouncer (`default_pool_size`), no contra `max_connections` directamente.
  Ejemplo inicial para 2 réplicas API + 1 worker: `10–15` conexiones por
  proceso, PgBouncer `pool_mode=transaction`, `max_client_conn` holgado.
- Mantener `MUSICAPP_DB_QUERY_EXEC_MODE=exec` (defecto) o `simple_protocol`.
  Evitar `cache_statement` con PgBouncer sin `max_prepared_statements`.
- Las funciones de particiones usan `pg_advisory_xact_lock`, nunca locks de
  sesión, para ser seguras en transaction pooling.
- `statement_timeout` viaja en el startup packet; PgBouncer lo respeta por
  backend y evita consultas colgadas que agoten el pool.
- Aplicar migraciones **antes** de arrancar la nueva versión (`admin migrate up`).
  La migración `0009` reescribe `play_history`; conviene ejecutarla en ventana
  de mantenimiento o con tráfico bajo y hacer backup previo.

### Redis

- Opcional pero recomendado con más de una réplica: si no hay Redis, cada
  réplica limita en memoria (el límite efectivo se multiplica por réplicas).
- La API comprueba Redis al arrancar; si falla, sigue con memoria local y emite
  logs/métrica de fallback. En producción usa `rediss://` y contraseña/ACL.
- El rate limit de borde en Cloudflare es una capa adicional; no sustituye el
  de la API para endpoints autenticados.

### B2 / Cloudflare (fase 3)

- Configura `MUSICAPP_CDN_BASE_URL=https://media.tu-dominio` para que el arte
  se sirva con URLs públicas inmutables (la clave incluye SHA-256) y Cloudflare
  las cachee durante mucho tiempo (`Cache-Control: immutable`). El audio sigue
  con URLs firmadas/302; no se cachea audio en la CDN sin diseño explícito de
  autorización.
- El panel y la API pueden desplegarse tras Cloudflare; configura
  `MUSICAPP_TRUSTED_PROXIES` con los rangos de Cloudflare/Fly/Railway que
  correspondan para que el rate limit use la IP real del cliente.

### Réplicas (fase 4)

- La API es sin estado salvo las cachés locales de auth/estadísticas/readyz y
  el rate limit en memoria de respaldo: se puede escalar horizontalmente
  detrás de un balanceador/Cloudflare.
- El **worker debe ejecutarse con una sola réplica activa** (o coordinar sus
  pasadas); las funciones de particiones son idempotentes y usan advisory lock
  transaccional, pero reconcile es más seguro con una instancia.
- Escala primero réplicas API y conexiones PgBouncer; monitoriza p95/p99,
  `http_in_flight_requests`, CPU/GC, pool `acquired/max`, `acquire_duration`,
  fallbacks de Redis y errores 5xx.

---

## 5. Pruebas de carga y criterios de salida

1. Aplica migraciones en el entorno de staging con un catálogo representativo
   (miles de grabaciones, varios géneros, historial y favoritos poblados).
2. Ejecuta `loadtest/smoke.js`.
3. Ejecuta `loadtest/load.js` a 500 VUs (y luego con `K6_VUS=1000` como 2×).
4. Ejecuta `loadtest/soak.js` durante 45 min a 500 VUs.
5. Criterio de aceptación: todos los umbrales de `loadtest/lib.js` en verde,
   sin `acquire_total{result="empty"}` creciente, sin fugas de conexiones y con
   logs sin errores 5xx.

Ver [`loadtest/README.md`](../loadtest/README.md) para variables y comandos.

---

## 6. Riesgos y decisiones abiertas

- **River diferido**: los trabajos son síncronos en los endpoints admin y el
  worker usa ticker. Si el volumen de reconciliación/edición masiva crece, la
  adopción de River debe hacerse con una prueba de integración real contra
  PostgreSQL y PgBouncer antes de desplegar.
- **Caché de estadísticas**: si hay un worker externo reconciliando, el panel
  admin puede ver hasta `MUSICAPP_STATS_CACHE_SECONDS` de retraso; usar `-1`
  para desactivarla si se prefiere frescura total.
- **Retención y contadores**: `recording_stats.plays` es acumulado histórico;
  al borrar particiones antiguas no se recalcula hacia abajo. `user_recording_history`
  y `play_history_events` sí se limpian por retención.
- **Revocación entre réplicas**: la caché de sesión de 5 s implica una ventana
  corta de aceptación de un token revocado en otra réplica; es coherente con el
  TTL del access token y se puede reducir o desactivar en `auth.SetCacheTTL`.
- **Backups**: la migración `0009` transforma la tabla de historial; hacer
  backup lógico antes de aplicarla en producción.
