# Panel admin (React)

Panel privado de curaduría. Se compila con Vite y se embebe en el binario de Go:
la API lo sirve en `/admin/`, en el mismo origen que `/v1`.

## Stack

- Vite 7 + React 19 + TypeScript
- TanStack Query para datos y caché
- React Router 7
- Tailwind CSS 4
- Componentes propios en `src/ui.tsx` (sin shadcn/ui todavía)

## Desarrollo

```bash
npm install
npm run dev
```

El proxy de Vite manda `/v1` a `http://localhost:8080`. Para usar staging:

```powershell
$env:VITE_PROXY_TARGET = "https://musicapp-api-production.up.railway.app"
npm run dev
```

http://localhost:5173

## Build y despliegue

```bash
npm run build
```

Vite escribe en `../internal/webui/dist`, que **se versiona**: el `Dockerfile`
compila solo Go y el panel viaja dentro del binario. Después:

```bash
cd ..
go run ./cmd/api      # http://localhost:8080/admin/
```

Si cambias la UI, vuelve a ejecutar `npm run build` y commitea `internal/webui/dist`.

## Vistas

- **Resumen**: contadores, almacenamiento y reconciliación manual.
- **Biblioteca**: artistas con búsqueda, filtros “solo sin imagen” y “solo con
  ediciones”, y ediciones del artista;
  permite subir o reemplazar la foto del artista y usa un marcador con iniciales
  cuando no hay imagen.
- **Subir música**: arrastrar o elegir MP3; SHA-256 en el navegador, subida directa a B2 y registro del catálogo en el servidor.
- **Cola de revisión**: tags problemáticos, posiciones duplicadas y duraciones;
  permite corregir título de grabación/edición, año y tipo de edición.
- **Duplicados**: candidatos de grabaciones parecidas con fusión o rechazo.
- **Edición masiva**: compositor/género por artista o edición (máx. 5000).
- **Usuarios**: alta, desactivar, reset de contraseña, reset de TOTP y sesiones.

## Subida directa a B2

El audio no pasa por la API: el panel pide `/v1/ingest/presign`, hace un `PUT`
a B2 con progreso y luego `/v1/admin/uploads/complete`. El servidor descarga el
objeto, comprueba el SHA-256, lee etiquetas y carátula, y registra el catálogo.

Para que funcione en otro origen:

- El bucket necesita una regla CORS con ese origen:
  `go run ./cmd/admin set-cors --origins https://tu-panel.example.com`
- La CSP del panel autoriza el origen de `MUSICAPP_B2_ENDPOINT`; si cambias de
  endpoint, reconstruye el binario.

## Imágenes de artista

La foto se sube por multipart a `POST /v1/admin/artists/{id}/art` (máx. 10 MB,
JPEG/PNG/WebP). El servidor recorta el centro en cuadrado, genera 320 y 1080 px
y guarda ambas variantes en B2 bajo `art/artists/<id>/<sha>-<tamaño>.jpg`.
`DELETE` vuelve al marcador de iniciales.

El panel pide la imagen con `fetch` autenticado y la muestra con una URL `blob:`
(por eso la CSP incluye `img-src blob:`); la respuesta lleva caché inmutable por
sha. El bucket no necesita CORS para estas imágenes porque pasan por la API.

## Sesión

- Login con usuario, contraseña y TOTP.
- El access token y el refresh token se guardan en `localStorage` y el cliente
  renueva el access token al recibir 401.
- Al cerrar sesión se llama `/v1/auth/logout` y se limpia el almacenamiento local.

## Pendiente

Merge de artistas/ediciones, lotes de ingesta con job y curaduría (listas
destacadas). El diseño completo está en
[`../docs/PLAN.md`](../docs/PLAN.md) §11.
