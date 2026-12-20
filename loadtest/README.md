# Pruebas de carga (k6)

Scripts para validar los SLO de `docs/ESCALABILIDAD.md` contra un entorno con
catálogo realista (mínimo unos miles de pistas) y Redis/PgBouncer configurados
como en producción. **Ningún script descarga audio**: todo el tráfico pasa por la
API JSON y las URLs de arte no se piden a B2.

## Requisitos

- [k6](https://k6.io/docs/get-started/installation/) (v0.50+).
- Una cuenta **listener** de prueba con contraseña conocida (no usa TOTP). No
  uses la cuenta admin: el flujo de login admin exige TOTP.
- La API arrancada y accesible desde la máquina que ejecuta k6.

## Variables

| Variable | Por defecto | Uso |
|---|---|---|
| `K6_BASE_URL` | `http://localhost:8080` | URL base de la API |
| `K6_USERNAME` | — | Usuario listener de prueba (obligatorio) |
| `K6_PASSWORD` | — | Contraseña del usuario (obligatorio) |
| `K6_VUS` | `500` | Usuarios virtuales en `load.js`/`soak.js`; usa `1000` para 2× |
| `K6_RAMP` | `2m` / `3m` | Duración de la rampa |
| `K6_HOLD` | `10m` | Meseta de `load.js` |
| `K6_SOAK_DURATION` | `45m` | Meseta de `soak.js` |
| `K6_DURATION` | `30s` | Duración de `smoke.js` |
| `K6_SLEEP` | `2` | Pausa entre iteraciones (calibra el RPS) |
| `K6_SEARCH_TERMS` | `amor,luna,sol,...` | Términos de búsqueda separados por coma |

## Ejecución

```bash
# 1) Humo funcional
K6_USERNAME=loadtest K6_PASSWORD='...' k6 run loadtest/smoke.js

# 2) Carga objetivo 500 concurrentes
K6_USERNAME=loadtest K6_PASSWORD='...' k6 run loadtest/load.js

# 3) 2x (1000 concurrentes) para margen de crecimiento
K6_USERNAME=loadtest K6_PASSWORD='...' K6_VUS=1000 k6 run loadtest/load.js

# 4) Soak de 45 min a 500 concurrentes
K6_USERNAME=loadtest K6_PASSWORD='...' k6 run loadtest/soak.js
```

Salida a JSON (opcional):

```bash
K6_USERNAME=loadtest K6_PASSWORD='...' k6 run --summary-export=loadtest/result.json loadtest/load.js
```

## SLO verificados por los umbrales

- `catalog_latency p(95) < 200 ms`: artistas, ediciones, géneros, moods,
  búsqueda y detalle.
- `history_latency p(95) < 150 ms`: historial reciente, favoritos, listas y
  registro de escuchas.
- `http_req_duration p(99) < 500 ms`.
- `http_req_failed < 0.1 %` y `checks > 99.9 %`.

El login se ejecuta una sola vez en `setup()`. Si el soak dura más que
`MUSICAPP_ACCESS_TTL_MINUTES` (15 min por defecto), sube temporalmente ese TTL
en el entorno de pruebas (por ejemplo `120`) y restáuralo después.
