# Zolo — cliente Roku

Canal privado de **música pura** para Roku. Comparte la misma API y biblioteca
que el panel y el futuro cliente Android. El nombre del canal es **Zolo** y usa
el wordmark dorado de `logo.png`.

Estado: **MVP de streaming**. Incluye login, artistas paginados, ediciones,
pistas y reproducción con el nodo `Audio`. Todavía no incluye búsqueda, cola
persistente, descargas ni reanudación entre sesiones.

## Pantallas

```
Login → Artistas (MarkupGrid + after)
      → Artista (ediciones)
      → Edición (pistas)
      → Reproducción (Audio + controles)
```

- **Atrás** sube un nivel; en la pantalla raíz sale del canal.
- En el reproductor, **OK** sobre el botón central pausa/reanuda; las flechas
  mueven el foco entre anterior, reproducir/pausa y siguiente.
- El botón físico de play/pausa también funciona en el reproductor.

## Autenticación

- `POST /v1/auth/login` con `username`, `password`, `totp_code`,
  `device_name` y `platform`.
- El TOTP solo se pide si la cuenta lo exige (los administradores siempre lo
  exigen). Si la API responde `totp_required` o `invalid_totp`, la vista de login
  muestra el campo y vuelve a enfocarlo.
- Los tokens se guardan en `roRegistrySection("zolo")`. El access token dura
  15 minutos; `Worker.brs` intenta renovarlo una vez con el refresh token cuando
  recibe un `401`.
- Si la renovación falla, se borran los tokens y se vuelve al login.

La URL de la API está en `components/Worker.brs` (`apiBase()`). Apunta a staging
(`https://musicapp-api-production.up.railway.app`); cámbiala para producción.

## API utilizada

```
POST /v1/auth/login
POST /v1/auth/refresh
GET  /v1/artists?limit=100&with_releases=1[&after=...]
GET  /v1/artists/{id}
GET  /v1/releases/{id}
GET  /v1/recordings/{id}/playback
```

`art_url` y `playback.url` son URLs firmadas de B2. Los nodos `Poster` y `Audio`
las cargan directo, sin cabecera `Authorization`; B2 rechaza una URL firmada que
lleve `Authorization`. Por eso el canal no usa los endpoints `/art` con
redirección para las portadas.

## Branding

El logo fuente es `logo.png` en la raíz del repositorio. Las imágenes del canal
se generan de forma reproducible:

```powershell
powershell -ExecutionPolicy Bypass -File .\roku\tools\make-images.ps1
```

El script escribe en `roku/images/`:

- pósters de canal HD/FHD y splash;
- fondo del login;
- placeholder de portada;
- fondos de foco de botones;
- marcos de foco para rejillas y listas;
- copia del wordmark para la UI.

Los PNG generados se versionan para que el paquete del canal no dependa de
PowerShell en tiempo de build. El color de marca es oro `#FFD700` sobre grafito
`#0A0A0A`.

## Estructura

```
roku/
├─ manifest                    # metadatos del canal, ui_resolutions=hd
├─ source/main.brs             # entrada roSGScreen
├─ components/
│  ├─ MainScene.xml/.brs       # navegación, sesión, peticiones, audio
│  ├─ Worker.xml/.brs          # Task HTTP + refresh de tokens
│  ├─ LoginView, ArtistsView, ArtistView, ReleaseView, NowPlayingView
│  ├─ ArtistItem, ReleaseItem, TrackItem
│  └─ ArtistContent, ReleaseContent, TrackContent
├─ images/                     # branding generado
└─ tools/
   ├─ make-images.ps1          # branding reproducible
   └─ package.ps1              # validación + zip para sideload
```

Los componentes de datos extienden `ContentNode` y declaran sus campos. Así se
pueden asignar con notación de punto y las rejillas reciben nodos tipados en
lugar de depender de campos arbitrarios.

## Empaquetar y probar en un Roku

Requisitos: Node 20+ y un Roku con modo desarrollador.

1. Activa el modo desarrollador en el Roku y anota la IP y la contraseña
   ([guía de Roku](https://developer.roku.com/docs/developer-program/getting-started/developer-setup.md)).
2. Genera el paquete:

   ```powershell
   powershell -ExecutionPolicy Bypass -File .\roku\tools\package.ps1
   ```

   El ZIP queda en `roku/out/zolo-roku.zip`. El script ejecuta BrighterScript
   (validación + empaquetado) y falla si hay errores.
3. Sube el ZIP desde el instalador web del Roku (`http://<ip-del-roku>`) o con
   la extensión BrightScript de VS Code.
4. Instala y abre **Zolo**. La primera vez pedirá usuario y contraseña; el TOTP
   aparece solo si la cuenta lo necesita.

También puedes validar sin crear el ZIP:

```powershell
npx --yes brighterscript@latest --no-project --root-dir .\roku `
  --files "manifest" "components/**/*" "source/**/*" "images/**/*" `
  --create-package false --copy-to-staging false --diagnostic-level warn
```

## Limitaciones conocidas

- Solo streaming; no hay descarga offline en Roku.
- Sin búsqueda ni listas todavía.
- La cola vive en memoria mientras el canal está abierto.
- El servidor puede tardar en despertar tras un despliegue; el cliente espera hasta
  60 segundos por petición.
- Las URLs firmadas caducan a los 60 minutos. Cada pista pide una nueva al
  empezar; si una pista queda pausada más de ese tiempo, al reanudar puede
  fallar y hay que volver a elegirla.
