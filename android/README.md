# Zolo — cliente Android

Cliente móvil de **música pura** para la instancia privada. Comparte la API con
el panel y con el canal Roku. La UI usa Compose + Material 3, el tema es grafito
`#0A0A0A` con oro `#FFD700` y el wordmark sale de `logo.png`.

Estado: **MVP de streaming + offline** en `0.4.0-m4`, en pleno rediseño de
UI. Incluye login, inicio con “Escuchado recientemente” y “Recién agregados”,
mini player, detalle de artista/edición, búsqueda de artistas/ediciones/pistas,
cola reproducible, favoritos, listas propias, reproducción en background con
Media3, renovación de URLs firmadas de B2 y descargas de pistas para escuchar
sin conexión (`DownloadService` + `SimpleCache`). Todas las pestañas tienen su UI
nueva, incluida Ajustes (cuenta y sesiones, descargas por Wi-Fi, almacenamiento,
privacidad y acerca de). Todavía no incluye Room ni Paging 3.

## Stack

- Kotlin 2.0.21 · Jetpack Compose · Material 3
- Hilt (KSP) · Retrofit + kotlinx.serialization
- Media3 1.5.1 (`ExoPlayer`, `MediaSessionService`, `DownloadService`) +
  `media3-database`
- Coil 3 · DataStore Preferences
- `minSdk 26` · `targetSdk 35` · JDK 17

## Compilar

Requisitos: JDK 17 o superior (probado con el JBR 21 de Android Studio) y
Android SDK Platform 35 + Build-Tools 35.0.0.

```powershell
cd android
.\gradlew.bat :app:assembleDebug
```

Si `java` no está en el `PATH`, apunta `JAVA_HOME` al JBR de Android Studio o a
otro JDK 17+:

```powershell
$env:JAVA_HOME = "C:\Program Files\Android\Android Studio\jbr"
.\gradlew.bat :app:assembleDebug
```

Si el SDK no está en la ruta por defecto, crea `android/local.properties`
(ignorado por git):

```properties
sdk.dir=C:/ruta/al/Android/Sdk
```

También sirve `ANDROID_HOME`/`ANDROID_SDK_ROOT`.

La URL de la API se compila en `BuildConfig.API_BASE_URL`. Por defecto apunta a
staging:

```text
https://musicapp-api-production.up.railway.app/
```

Para cambiarla:

```powershell
.\gradlew.bat :app:assembleDebug -PzoloApiBaseUrl=http://10.0.2.2:8080/
```

El manifiesto de `debug` permite HTTP en claro para desarrollo local; `release`
solo permite HTTPS.

Instalar en un dispositivo/emulador:

```powershell
adb install -r app\build\outputs\apk\debug\app-debug.apk
```

## Pantallas

```text
Login (usuario/contraseña, TOTP si la cuenta lo exige)
  └─ Inicio: Escuchado recientemente | Recién agregados
       ├─ Edición → pistas
       └─ MiniPlayer → Reproduciendo (Media3) → Cola
     Buscar (Explorar + resultados) · Biblioteca · Ajustes → Privacidad
```

- **Inicio** muestra “Escuchado recientemente” desde el servidor
  (`GET /v1/history/recent`, máximo 12) y las ediciones dadas de alta más
  recientemente (`sort=newest`). Si el servidor no responde, usa el respaldo
  local de DataStore. Tocar una edición abre su detalle; tocar una reciente
  reproduce el historial desde esa pista.
  El avatar muestra la foto de perfil si existe (o las iniciales sobre el
  degradado Zolo) y abre el menú con **Cerrar sesión**; la campana avisa que
  todavía no hay notificaciones.
- **Atrás** sube un nivel. La reproducción sigue al salir del reproductor.
- **Bottom nav**: al tocar una pestaña se abre siempre su pantalla raíz (se
  descarta el detalle abierto y no se restaura una pantalla profunda); pulsar la
  pestaña activa estando en un detalle también vuelve a su raíz.
- **Imágenes y rendimiento**: todas las imágenes usan `AsyncImage` con una
  **clave de disco estable** (la ruta sin la query firmada), de modo que una
  portada se descarga una vez y se reutiliza entre pantallas y firmas nuevas. El
  `ImageLoader` de `ZoloApplication` tiene caché de memoria (30 %) y disco
  (256 MB). Los placeholders son bloques uniformes sin iniciales: skeleton liso
  al cargar y onda Zolo tenue si no hay imagen. Las pantallas derivan solo los
  campos de reproducción que necesitan (`derivedStateOf`) para que el tick de
  posición de 500 ms no recomponga listas, y las cuadrículas se memorizan.
- **Biblioteca** (`LibraryScreen`): título “Tu biblioteca” con botón `+` para crear
  una lista; chips `Listas · Álbumes · Artistas`. En **Listas** aparecen arriba
  las dos tarjetas fijas (**Canciones que te gustan** y **Descargas**), que no se
  muestran en Álbumes ni en Artistas. Listas en cuadrícula de 2
  columnas con portada de la primera pista (o degradado Zolo con la onda) y
  “N pistas”; álbumes guardados (`GET /v1/favorites/releases`) en cuadrícula con
  portada, título y “Artista · Año · Tipo”; artistas seguidos
  (`GET /v1/library/artists`) en filas con avatar circular. Estados vacíos,
  error con reintento y recarga silenciosa al volver a la pestaña o de un
  detalle (los skeletons solo aparecen si la primera carga tarda más de 300 ms;
  las recargas de una sección ya cargada, aunque esté vacía, no parpadean). El
  detalle de artista tiene un corazón para **seguir / dejar de
  seguir** (`PUT/DELETE /v1/artists/{id}/follow`) que alimenta la sección de
  artistas.
- **Favoritos** (`FavoritesScreen`, ruta `library/favorites`): etiqueta “TUS
  FAVORITOS”, título “Canciones que te gustan”, contador, play/pausa y
  aleatorio, y lista de pistas con portada y menú completo; quitar el corazón
  actualiza la lista al instante.
- **Descargas** (`DownloadsScreen`, ruta `library/downloads`): resumen
  “N pistas · tamaño”, reproducir todas, pausar/reanudar, borrar todas con
  confirmación, secciones “En curso” (progreso, reintentar) y “Disponibles sin
  conexión” (reproducir, quitar).
- **Detalle de artista** (`ArtistScreen`): barra superior sin título (solo `←` y
  `…`); el nombre del artista aparece en la barra al hacer scroll y salir del
  hero. El hero muestra la foto circular grande con anillo dorado y resplandor
  (variante `art_url_full`, con iniciales si no hay imagen), el nombre y
  “N canciones · N lanzamientos”. Acciones: play/pausa dorado de 48 dp a la
  izquierda y aleatorio a la derecha; el menú `…` tiene “Agregar todo a la fila”
  y “Aleatorio”. **Populares** lista hasta 5 pistas numeradas
  (`GET /v1/artists/{id}/popular`, ordenadas por escuchas reales de
  `play_history` y rellenadas con los lanzamientos más recientes; solo pistas con
  archivo) con menú completo por pista (reproducir, favorito, descarga, fila y
  lista); tocar una reproduce esa cola. **Discografía** muestra filtros por tipo
  (Todo, Álbum, Sencillo, EP…) y una cuadrícula de 2 columnas con portada, título
  y “año · Tipo”, de más reciente a más antigua. La barra inferior y el
  mini-player siguen visibles.
- **Detalle de álbum/sencillo/EP** (`ReleaseScreen`): la cabecera muestra el tipo
  (Álbum, Sencillo, EP…), el año, el número de discos si es multi-disco y el total
  de pistas; reproduce, aleatorio (reemplaza la cola con el álbum mezclado),
  guardar en la biblioteca (favorito del álbum, `PUT/DELETE
  /v1/releases/{id}/favorite`), descargar con toggle, y el menú `…` con agregar a
  la fila, agregar a una lista e ir al artista. Si la edición tiene varios discos,
  las pistas se agrupan bajo encabezados “Disco 1”, “Disco 2”… El backend calcula
  `disc_count` a partir de los `disc_no` de las pistas. Cada pista tiene su menú
  con favorito, descarga, fila y lista. La barra inferior y el mini-player siempre
  están visibles salvo en el reproductor y la cola.
- **Reproductor** (`PlayerScreen`, pantalla completa): chevron abajo para cerrar,
  cabecera “REPRODUCIENDO DESDE” con el origen de la cola (`Álbum · X`,
  `EP · X`, `Artista · X`, `Género · X`, `Estado de ánimo · X`, `Lista · X`,
  `Favoritos`, `Descargas`, `Escuchado recientemente`, `Resultados de búsqueda`;
  `Tu música` si no hay contexto) y menú `…` (agregar a una lista, descargar /
  cancelar / quitar descarga). Reproductor y cola son **overlays** sobre la
  pantalla de origen (que sigue montada detrás con su mini player y barra), así
  al abrir el reproductor sube deslizándose y al minimizarlo baja (~280 ms)
  revelando la pantalla anterior ya colocada, sin saltos ni parpadeo. Fondo con
  **solo el degradado del color dominante** de la portada (saturado y oscurecido
  para mantener contraste) cayendo a grafito, animado al cambiar de pista; sin
  portada de fondo ni resplandor dorado. Portada grande cercana a la barra
  superior con crossfade; título, artista y corazón de favorito. Barra de progreso fina dorada con arrastre manual, tiempo
  transcurrido y restante (`-mm:ss`). Controles: aleatorio, anterior, play/pausa
  dorado de 72 dp (con spinner al cargar), siguiente y repetir (apagado →
  repetir todo → repetir una). Debajo de los controles, a la derecha, el icono
  de **cola**. Estados vacíos y de error con estilo Zolo.
- **Shuffle del reproductor** alterna el orden aleatorio sobre la cola actual sin
  cortar la pista; al activarlo se rebaraja el resto empezando por la pista actual
  (que queda primera en la cola) y el botón está desactivado con menos de dos
  pistas. El orden aleatorio es propio (`ZoloShuffleOrder`): la pista inicial
  siempre queda en la primera posición y el resto se mezcla; se aplica al
  ExoPlayer del servicio con el comando de sesión `SET_SHUFFLE_ORDER`. Así, el
  aleatorio de álbum/colección/artista/favoritos arranca en una pista al azar que
  queda arriba de la cola, sin pistas atenuadas encima; tocar una pista o
  “Reproducir todo” conserva el aleatorio si estaba activo (con la pista tocada
  arriba) y lo apaga si no. La cola muestra el orden de reproducción y marca
  “Aleatorio” (y el modo de repetición) en la cabecera.
- El mini-player ocupa todo el ancho sin esquinas redondeadas y queda pegado a
  la barra inferior; su barra de progreso dorada hace de división entre ambos.
  Incluye portada, título/artista, play/pausa, siguiente y toque para abrir el
  reproductor completo.
- Las pistas sin archivo (`has_file=false`) se muestran deshabilitadas.
- **Buscar** (pestaña): cabecera fija con título “Buscar” y barra tipo píldora
  (“¿Qué quieres escuchar?”), sin abrir el teclado al entrar. Sin consulta
  muestra **Explorar**: cuadrícula de 2 columnas de **Géneros**
  (`GET /v1/genres`, tarjeta con portada de fondo, degradado y “N canciones”) y
  un riel de **Estados de ánimo** (`GET /v1/moods`, derivados de las etiquetas
  de género con un mapa curado en el backend; solo aparecen los que tienen
  pistas). Al escribir, debounce de 350 ms, chips `Todo · Artistas · Álbumes ·
  Pistas` y resultados: artistas en riel de avatares circulares, álbumes en riel
  de tarjetas y pistas con portada y menú completo (reproducir, favorito,
  descarga, fila y lista); tocar una pista reproduce el resto de resultados como
  cola. El filtro `Álbumes` usa cuadrícula de 2 columnas. La consulta se conserva
  al volver de un detalle.
- **Colección** (`CollectionScreen`, rutas `collection/{kind}/{id}`): pantalla de
  un género o estado de ánimo con barra superior que muestra el título al hacer
  scroll, etiqueta Género/Estado de ánimo, título, “N canciones”, play/pausa
  dorado y aleatorio, y lista de pistas con portada y menú completo
  (`GET /v1/genres/{id}` o `GET /v1/moods/{id}`). La barra inferior sigue
  resaltando Buscar y el mini-player permanece visible.
- **Favoritos** lista las grabaciones marcadas; tocar una reproduce el resto
  como cola y el corazón de la fila la quita.
- **Listas** permite crear listas, abrirlas, renombrarlas, borrarlas y quitar
  pistas. Una lista se reproduce completa desde su cabecera.
- **Descargas** muestra el progreso, el tamaño total y las pistas disponibles
  sin conexión; permite pausar/reanudar la cola, reproducirlas y borrarlas. El
  icono de descarga también aparece en favoritos, listas, búsqueda y ediciones.
- **Cola** (`QueueScreen`, pantalla completa): filas con portada, título, artista y
  duración; la pista actual se resalta en una tarjeta con borde y texto dorados y
  ecualizador, las ya reproducidas se atenúan y las siguientes se ven normales.
  Tocar una fila salta a esa pista; el menú `…` de cada fila no actual permite
  reproducir o **quitar de la cola**; **Vaciar** pide confirmación. Estado vacío
  con la onda de Zolo. Vive en el `MediaSessionService` mientras el proceso siga
  vivo.
- **Ajustes** (`SettingsScreen`): tarjetas por sección con la identidad Zolo.
  **Cuenta** muestra usuario, rol, estado de TOTP y la foto de perfil (o
  iniciales); **Cambiar foto** abre el Photo Picker de Android (solo galería, sin
  permisos) y sube la imagen a `PUT /v1/me/avatar` con indicador de progreso, y
  **Quitar foto** la elimina con confirmación (`DELETE /v1/me/avatar`). La foto
  se muestra también en el avatar de Inicio y se actualiza al instante; al
  arrancar se refresca el perfil con `GET /v1/me` para renovar la URL firmada.
  **Cerrar sesión** pide confirmación. **Reproducción** permite activar “Descargar solo por Wi-Fi”
  (preferencia en DataStore `zolo_settings`; con datos móviles se avisa y no se
  encola la descarga), indica la calidad “Original (MP3)” y muestra las escuchas
  pendientes de envío con botón “Reintentar” (`HistoryRepository.flush`).
  **Almacenamiento** resume descargas (pistas y tamaño, con acceso a Descargas),
  borrar todas las descargas y la caché de imágenes (memoria y disco de Coil +
  paleta en memoria), y borrar el historial local de “Escuchado recientemente”
  sin tocar el servidor; todo con confirmación. **Dispositivos conectados**
  lista las sesiones activas propias (`GET /v1/me/sessions`), marca “Este
  dispositivo”, permite revocar una sesión (`DELETE /v1/me/sessions/{id}`) o
  cerrar todas las demás (`POST /v1/me/sessions/revoke-others`). **Privacidad**
  abre la política in-app (ruta `settings/privacy`). **Acerca de** muestra
  versión, servidor y estado del servidor (`GET /v1/ping`) con reintento.

## Autenticación

- `POST /v1/auth/login` con `username`, `password`, `totp_code` opcional,
  `device_name` y `platform=android`.
- Si la API responde `totp_required` o `invalid_totp`, la pantalla muestra el
  campo TOTP y lo enfoca. Los administradores siempre lo necesitan.
- Access token de 15 min; refresh rotativo. `AuthInterceptor` añade el Bearer y
  `TokenAuthenticator` renueva una vez ante `401`, incluso para las peticiones
  síncronas del reproductor.
- Los tokens y el usuario se guardan en DataStore (`zolo_session`). Si el
  refresh falla, se borran y la app vuelve al login.
- **Pendiente de producción:** DataStore no cifra los tokens. Antes de salir de
  la instancia de prueba hay que moverlos a Keystore/EncryptedDataStore.

## Reproducción y URLs firmadas

Media3 reproduce MP3 originales; no hay transcodificación. La app no manda el
Bearer a B2.

1. Cada pista se encola con URI interna `zolo://recording/{recording_id}`.
2. `PlaybackUriResolver` pide `GET /v1/recordings/{id}/playback` y sustituye la
   URI por la URL firmada (TTL 60 min).
3. `RefreshingDataSource` envuelve `ResolvingDataSource`. Si B2 responde
   `401/403` a mitad de pista, invalida la URL y reintenta el mismo `DataSpec`
   (mismo `Range`), como exige `docs/PLAN.md` §12.4.
4. `PlaybackService` pasa por `CacheDataSource` sobre el `SimpleCache` de las
   descargas. Si la pista está descargada, suena sin pedir URL firmada; el
   streaming normal no escribe en ese caché (solo lo llenan las descargas).

Las descargas usan `DownloadManager` + `SimpleCache` con
`NoOpCacheEvictor`; el audio vive en `filesDir/downloads` y el índice de
descargas en SQLite vía `media3-database`. `ZoloDownloadService` es un servicio
en primer plano con notificación de progreso, así que siguen al bloquear el
teléfono o salir de la app. La clave de caché de descarga coincide con la de
reproducción (`zolo://recording/{id}`).

El `MediaSessionService` mantiene la reproducción en background, la notificación
y los controles de auriculares/Bluetooth. Para Android 13+ se pide el permiso de
notificaciones al abrir la app.

## Estructura

```text
android/
├─ app/src/main/java/com/zolo/music/
│  ├─ data/
│  │  ├─ api/            # DTOs y ZoloApi (Retrofit)
│  │  ├─ AuthRepository  # login, restore, logout
│  │  ├─ AuthInterceptor / TokenAuthenticator
│  │  ├─ CatalogRepository
│  │  ├─ LibraryRepository # favoritos y listas
│  │  ├─ OfflineRepository # índice de descargas y estado para Compose
│  │  ├─ RecentRepository  # respaldo local de escuchas (DataStore)
│  │  ├─ SettingsRepository # preferencias locales (Wi-Fi-only)
│  │  └─ TokenStore      # DataStore
│  ├─ playback/
│  │  ├─ PlaybackService      # MediaSessionService + ExoPlayer
│  │  ├─ ZoloDownloadService  # DownloadService en primer plano
│  │  ├─ PlaybackController   # MediaController y estado para Compose
│  │  ├─ PlaybackUrlProvider  # playback JSON + caché
│  │  └─ PlaybackDataSource   # ResolvingDataSource + reintento 401/403
│  ├─ ui/
│  │  ├─ HomeScreen, LoginScreen, PlaceholderScreen, Brand
│  │  ├─ LibraryScreen, FavoritesScreen, DownloadsScreen, SearchScreen,
│  │  │  CollectionScreen, ArtistScreen, ReleaseScreen, PlayerScreen,
│  │  │  QueueScreen, PlaylistScreen, SettingsScreen, PrivacyScreen
│  │  ├─ AddToPlaylistSheet   # favorito + lista desde una pista
│  │  ├─ Components.kt        # top bar, portada, filas de pista, mini-player
│  │  └─ viewmodel/           # Hilt ViewModels (home, search, library, playlist…)
│  └─ di/NetworkModule.kt, OfflineModule.kt
└─ gradle/libs.versions.toml
```

## API usada

```text
POST /v1/auth/login
POST /v1/auth/refresh
POST /v1/auth/logout
GET  /v1/ping
GET  /v1/me
PUT  /v1/me/avatar
DELETE /v1/me/avatar
GET  /v1/me/sessions
DELETE /v1/me/sessions/{id}
POST /v1/me/sessions/revoke-others
GET  /v1/artists?limit=50&with_releases=1[&after=...]
GET  /v1/artists/{id}
GET  /v1/artists/{id}/popular?limit=5
GET  /v1/genres
GET  /v1/genres/{id}
GET  /v1/moods
GET  /v1/moods/{id}
GET  /v1/releases?limit=50[&after=...][&sort=newest]
GET  /v1/releases/{id}
GET  /v1/search?q=&limit=50
GET  /v1/recordings/{id}/playback
GET  /v1/favorites
GET  /v1/favorites/releases
PUT  /v1/favorites/{recordingId}
DELETE /v1/favorites/{recordingId}
GET  /v1/library/artists
PUT  /v1/artists/{id}/follow
DELETE /v1/artists/{id}/follow
GET  /v1/playlists
POST /v1/playlists
GET  /v1/playlists/{id}
PATCH /v1/playlists/{id}
DELETE /v1/playlists/{id}
POST /v1/playlists/{id}/items
DELETE /v1/playlists/{id}/items/{itemId}
```

## Limitaciones conocidas

- Sin Room/Paging 3: la paginación es por cursor en memoria; al reiniciar se
  vuelve a pedir la primera página.
- Descargas solo por pista: no hay acción para bajar una lista completa; en la
  cabecera de una edición sí hay un botón para descargar todas sus pistas.
  Tampoco hay selector WiFi-only ni `Scheduler` para reintentar al recuperar
  red. La pausa se mantiene mientras el proceso sigue vivo; al reabrir la app,
  las descargas pendientes se reanudan solas.
- Las escuchas se envían al servidor (`POST /v1/history/plays`) en lotes
  idempotentes desde una cola persistente. Cuenta una escucha a partir de 30 s o
  de la mitad de la pista: en ese momento se envía, y al terminar se actualiza con
  la posición final usando el mismo `client_event_id`, así que no se duplica. El
  registro queda siempre activo y se informa en la política de privacidad. El
  historial local de DataStore solo actúa como respaldo cuando la API no responde.
- Las notificaciones del icono de campana todavía no existen y la pestaña
  Ajustes está en construcción. La Biblioteca ya no incluye las listas de todo
  el catálogo (todos los artistas y ediciones): se centra en contenido
  guardado/seguido y el descubrimiento queda en Inicio, Buscar y la búsqueda.
- Los estados de ánimo son heurísticos: se derivan del nombre de los géneros
  etiquetados en los MP3 (no hay metadato de mood); si faltan etiquetas de
  género, pueden aparecer menos moods o compartir pistas entre varios.
- Las descargas no se cifran y viven en el almacenamiento privado de la app;
  no hay límite ni expulsión automática (`NoOpCacheEvictor`): se borran a mano.
- Favoritos y listas siguen requiriendo conexión; no hay caché local de la
  biblioteca.
- La cola no se guarda entre reinicios: si el proceso muere, se pierde.
- No se pueden añadir pistas a una lista desde la cola; sí desde el menú de
  cada pista en ediciones, artistas, búsqueda, colecciones y desde el menú del
  reproductor para la pista actual. El orden de la cola no se puede reordenar
  arrastrando; sí quitar pistas individuales.
- Las portadas usan `art_url` firmada de 60 min. Si una pantalla queda abierta
  más tiempo, Coil puede mostrar el placeholder hasta recargar.
- El servidor puede tardar en despertar tras un despliegue; los timeouts son
  75 s de lectura y 120 s por llamada.
- No hay UI para cambiar servidor, cerrar todas las sesiones ni configurar TOTP.
- El APK de release no está firmado para distribución; es una instancia privada.

## Probar en dispositivo

1. Compila e instala el APK.
2. Entra con un usuario de staging (los admins piden TOTP).
3. Abre **Artistas**, baja hasta cargar más de una página y entra a un artista.
4. Usa **Buscar**, toca una pista y comprueba que el mini-player aparece con la
   cola de resultados.
5. En una pista de la búsqueda, abre el icono de lista: marca el corazón y
   comprueba que aparece en **Favoritos**. Agrega la misma pista a una lista
   nueva y ábrela desde **Listas**.
6. Renombra la lista, quita una pista, reproduce la lista y bórrala.
7. Pulsa el icono de descarga en una pista de **Favoritos** o de una edición;
   comprueba la notificación de progreso y que aparece en **Descargas** con su
   tamaño. Repite con la descarga de una edición completa.
8. Activa modo avión, abre **Descargas** y reproduce una pista descargada: debe
   sonar sin red. Después quítala y verifica que desaparece y libera espacio.
9. Abre la cola desde el reproductor y salta a otra pista.
10. Bloquea el teléfono: la reproducción y las descargas en curso deben seguir
    con notificación.
11. Deja una pista pausada más de 60 min y reanuda: el reintento firmado debe
    renovar la URL sin cortar el audio.
