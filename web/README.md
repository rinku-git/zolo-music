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
$env:VITE_PROXY_TARGET = "https://musicapp-api-jf2c.onrender.com"
npm run dev
```

http://localhost:5173

## Build y despliegue

```bash
npm run build
```

Vite escribe en `../internal/webui/dist`, que **se versiona**: Render compila
solo Go y el panel viaja dentro del binario. Después:

```bash
cd ..
go run ./cmd/api      # http://localhost:8080/admin/
```

Si cambias la UI, vuelve a ejecutar `npm run build` y commitea `internal/webui/dist`.

## Vistas

- **Resumen**: contadores, almacenamiento y reconciliación manual.
- **Cola de revisión**: tags problemáticos, posiciones duplicadas y duraciones;
  permite corregir título de grabación/edición, año y tipo de edición.
- **Duplicados**: candidatos de grabaciones parecidas con fusión o rechazo.
- **Edición masiva**: compositor/género por artista o edición (máx. 5000).
- **Usuarios**: alta, desactivar, reset de contraseña, reset de TOTP y sesiones.

## Sesión

- Login con usuario, contraseña y TOTP.
- El access token y el refresh token se guardan en `localStorage` y el cliente
  renueva el access token al recibir 401.
- Al cerrar sesión se llama `/v1/auth/logout` y se limpia el almacenamiento local.

## Pendiente

Subida drag-and-drop, merge de artistas/ediciones, lotes de ingesta, carátulas y
curaduría (listas destacadas). El diseño completo está en
[`../docs/PLAN.md`](../docs/PLAN.md) §11.
