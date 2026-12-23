# Runbook operativo — MusicApp

Guía práctica para desplegar, escalar y diagnosticar la API y el worker de
MusicApp. Complementa [`ESCALABILIDAD.md`](ESCALABILIDAD.md).

---

## 1. Orden de despliegue

1. **PostgreSQL**: crear/actualizar la base y hacer backup antes de migrar.
2. **Migraciones**: ejecutar `admin migrate up` (o el `preDeploy` del
   proveedor) con la versión nueva del binario. Verificar que `0008` y `0009`
   terminan correctamente:
   ```bash
   admin migrate status
   ```
3. **PgBouncer** (si aplica): confirmar `pool_mode=transaction`,
   `default_pool_size`, `max_client_conn` y que el modo pgx coincide
   (`MUSICAPP_DB_QUERY_EXEC_MODE=exec` o `simple_protocol`).
4. **Redis**: crear instancia/acceso TLS; definir `MUSICAPP_REDIS_URL`.
5. **Variables de entorno**: aplicar las de `docs/ESCALABILIDAD.md` y
   secretos (`MUSICAPP_JWT_SECRET`, B2, tokens de métricas/pprof si se usan).
6. **Arrancar worker** (`/app/worker`) una sola instancia: al inicio ejecuta
   reconcile, crea particiones futuras y aplica retención. Debe ver el servidor
   `MUSICAPP_WORKER_METRICS_ADDR` (en Railway toma `PORT` automáticamente y
   expone `/healthz` para el healthcheck). En `.railway/railway.ts` está definido
   como el servicio `musicapp-worker`; en el dashboard debe tener
   `MUSICAPP_DATABASE_URL` apuntando a Postgres (referencia) y el mismo
   `MUSICAPP_METRICS_TOKEN` que la API. Redis está definido como el recurso
   `Redis`; en `musicapp-api` define `MUSICAPP_REDIS_URL` con la referencia a
   `Redis.REDIS_URL`.
7. **Arrancar API** (`/app/api`); el healthcheck `/readyz` debe responder 200.
8. **Verificar**: `/healthz`, `/readyz`, login admin con TOTP, `/v1/me`,
   `/metrics` autenticado (si hay token) y una lectura de catálogo/búsqueda.

### Variables mínimas de producción

```dotenv
MUSICAPP_ENV=production
MUSICAPP_JWT_SECRET=<32+ caracteres aleatorios>
MUSICAPP_DATABASE_URL=postgres://...
MUSICAPP_REDIS_URL=rediss://...
MUSICAPP_TRUSTED_PROXIES=<IPs/CIDR de Cloudflare/Railway/Fly>
MUSICAPP_METRICS_ENABLED=true
MUSICAPP_METRICS_TOKEN=<token>
MUSICAPP_PPROF_ENABLED=false
MUSICAPP_DB_QUERY_EXEC_MODE=exec
MUSICAPP_DB_MAX_CONNS=12
MUSICAPP_STATS_CACHE_SECONDS=15
MUSICAPP_READYZ_CACHE_SECONDS=5
MUSICAPP_HISTORY_RETENTION_DAYS=365
MUSICAPP_CDN_BASE_URL=https://media.<dominio>
```

No expongas `/metrics` ni `/debug/pprof/` sin token. Si el proveedor no puede
enviar el token en el scrape, restringe esas rutas por red/firewall.

---

## 2. Migración `0009` (historial particionado)

Qué hace:

- Renombra `play_history` a `play_history_legacy`, libera los nombres de
  índices/constraint antiguos y crea `play_history` particionada por mes
  (`played_at`).
- Crea `play_history_events` (idempotencia global por
  `user_id, client_event_id`), `recording_stats` y `user_recording_history`.
- Copia el historial existente, crea el trigger de rollups y las funciones
  `ensure_play_history_partitions` / `prune_play_history`.

Precauciones:

- Hacer backup antes; en tablas grandes la copia puede tardar.
- Ejecutar con tráfico bajo o en ventana de mantenimiento.
- Tras migrar, arrancar el worker para asegurar particiones futuras; la propia
  migración ya crea mes actual + 2 meses.
- Si hay que revertir (`admin migrate down 1`), la migración Down vuelve a una
  tabla plana con PK e índice único de evento; requiere el mismo cuidado con
  nombres de índices (ya resuelto en la migración) y backup.

---

## 3. Mantenimiento periódico (worker)

El worker ejecuta cada `MUSICAPP_RECONCILE_INTERVAL_MINUTES` (60 por defecto):

1. **reconcile**: vectores de búsqueda, tipos de edición, cola de revisión,
   candidatos.
2. **history_partitions**: `ensure_play_history_partitions(ahead_days)` crea
   particiones mensuales futuras; idempotente.
3. **history_retention**: `prune_play_history(days)` elimina particiones
   antiguas y limpia rollups/eventos por usuario.

Métricas del worker:

- `musicapp_job_runs_total{job="reconcile|history_partitions|history_retention",result="ok|error"}`
- `musicapp_job_duration_seconds{job=...}`

Si el worker no arranca, la API sigue funcionando pero el historial puede
acumularse en la partición `DEFAULT` y no se aplicará retención. Revisar logs
del proceso y `/metrics` en `MUSICAPP_WORKER_METRICS_ADDR`.

---

## 4. Diagnóstico rápido

### 5xx o latencia alta en catálogo/búsqueda

1. Mirar p95/p99 por ruta en `musicapp_http_request_duration_seconds`.
2. Revisar CPU/GC (`process_cpu_seconds_total`, `go_gc_duration_seconds`) y
   pool (`musicapp_db_pool_connections`, `musicapp_db_pool_acquire_total{result="empty"}`).
3. Si el pool está saturado:
   - comprobar consultas lentas con `pg_stat_statements` (si está habilitado)
     y logs de PostgreSQL;
   - revisar `MUSICAPP_DB_STATEMENT_TIMEOUT_MS`;
   - reducir `MUSICAPP_DB_MAX_CONNS` por réplica o ampliar PgBouncer;
   - verificar que no hay un `OR`/scan nuevo en búsqueda o listados.
4. Comprobar que las migraciones `0008`/`0009` están aplicadas y que
   `recording_stats`/`user_recording_history` tienen datos.

### Historial lento o `/v1/history/recent` devuelve de menos

- Verificar trigger `play_history_rollup` y filas en
  `user_recording_history` para el usuario.
- Comprobar que el worker está creando particiones; inserts con fechas fuera de
  rango caen en `play_history_default` y no fallan, pero conviene tener
  particiones al día.
- Si se acaba de aplicar retención, es esperado que desaparezcan escuchas
  antiguas y rollups por usuario con `last_played_at` anterior al corte.

### 429 / rate limit

- `429 too_many_attempts` en login: límite por IP (20/min) y usuario (8/min).
  Es esperado bajo ataque de fuerza bruta; con proxy mal configurado todos los
  clientes comparten IP: revisar `MUSICAPP_TRUSTED_PROXIES` y cabeceras
  `Fly-Client-IP`/`X-Forwarded-For`.
- `429 rate_limited` en refresh: comprobar reloj/cliente que reintenta en
  bucle.
- Si `musicapp_rate_limit_fallbacks_total` sube: Redis inaccesible o timeout
  (300 ms). Revisar red/TLS/credenciales de Redis; la API sigue limitando en
  memoria por réplica mientras tanto.

### CPU alta en picos de login/reset

- `musicapp_argon2_in_flight` debería acercarse como máximo a
  `MUSICAPP_ARGON2_CONCURRENCY` (2 por defecto). Si hay many logins legítimos,
  subir el valor con cuidado según núcleos disponibles (Argon2id es costoso en
  CPU/memoria).
- Confirmar que el rate limit de login está activo (Redis o memoria).

### Estadísticas admin desactualizadas

- `/v1/admin/stats` se cachea `MUSICAPP_STATS_CACHE_SECONDS` (15 s) y se
  invalida en mutaciones hechas por la API. Si reconcilia otro proceso, esperar
  el TTL o poner `MUSICAPP_STATS_CACHE_SECONDS=-1`.
- Tras desplegar una réplica nueva, su caché arranca vacía; no hay caché
  compartida entre réplicas.

### Sesión revocada que sigue funcionando unos segundos

- Es la caché local de sesión (TTL 5 s). En una sola réplica la revocación
  invalida al instante; con varias réplicas el máximo es el TTL. Si se requiere
  revocación inmediata global, reducir/desactivar la caché o centralizarla.

### `/readyz` en 503

- La caché de `readyz` (5 s) puede tardar ese tiempo en reflejar recuperación
  o caída. Para diagnosticar, revisar logs de la API (PostgreSQL/B2) y probar
  de nuevo; `MUSICAPP_READYZ_CACHE_SECONDS=-1` desactiva la caché en
  emergencia (más carga sobre B2/PostgreSQL).

---

## 5. Procedimiento de prueba de carga

1. Preparar entorno de staging con datos y Redis/PgBouncer equivalentes a
   producción.
2. Crear cuenta listener `loadtest` con contraseña conocida.
3. Ejecutar:
   ```bash
   K6_BASE_URL=https://staging.example.com \
   K6_USERNAME=loadtest K6_PASSWORD='...' \
   k6 run loadtest/smoke.js
   ```
4. Luego `loadtest/load.js` (500 VUs), `K6_VUS=1000` (2×) y `loadtest/soak.js`.
   Para soak superior a 15 min, subir `MUSICAPP_ACCESS_TTL_MINUTES` en staging
   o usar tramos.
5. Guardar resultados y correlacionar con métricas Prometheus del mismo
   intervalo. Criterio de salida en `docs/ESCALABILIDAD.md` §5.

---

## 6. Rollback

- **Aplicación**: volver a la imagen anterior; las migraciones son
  compatibles hacia atrás salvo que se ejecute `down`. No revertir `0009` sin
  backup y sin parar tráfico de escritura de historial.
- **Configuración**: las variables nuevas tienen valores por defecto seguros;
  quitar `MUSICAPP_REDIS_URL` hace que la API use rate limit en memoria sin
  romper el servicio.
- **Rate limit**: si Redis falla, no es necesario rollback; la API cae a
  memoria automáticamente y lo reporta en métricas/logs.

---

## 7. Tests antes de desplegar

```bash
go test ./...
```

Integración con PostgreSQL real (sin Docker/psql local no se puede ejecutar en
esta máquina; usar la base de staging/CI):

```bash
export MUSICAPP_TEST_DATABASE_URL="postgres://.../musicapp_test?sslmode=disable"
go test -tags=integration ./internal/integration -v
```

Verificar especialmente: migraciones desde cero, `AdminCatalogEndToEnd`
(stats tras resolver/reconcile), `history` (lotes, idempotencia, `Recent`) y
`catalog`/`explore` (búsqueda, populares, géneros).
