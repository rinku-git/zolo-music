' MainScene orquesta vistas, sesión, peticiones y reproducción.
sub init()
    m.views = m.top.findNode("views")
    m.toastBox = m.top.findNode("toastBox")
    m.toast = m.top.findNode("toast")
    m.toastTimer = m.top.findNode("toastTimer")
    m.progressTimer = m.top.findNode("progressTimer")
    m.audio = m.top.findNode("audio")

    m.audio.notificationInterval = 1
    m.audio.observeField("state", "onAudioState")
    m.toastTimer.observeField("fire", "onToastTimeout")
    m.progressTimer.observeField("fire", "onProgressTick")
    m.top.backExitsScene = true

    m.stack = []
    m.pending = []
    m.busy = false
    m.worker = invalid
    m.navSeq = 0
    m.playSeq = 0
    m.artistsLoading = false
    m.artistsNext = ""
    m.loginBusy = false
    m.loginUsername = ""
    m.activeRelease = invalid
    m.currentRelease = invalid
    m.queue = invalid
    m.queueIndex = 0
    m.playMode = "release"
    m.pendingSeek = 0.0
    m.applySeek = false
    m.saveTicks = 0
    m.playerView = invalid
    m.artistsView = invalid
    m.loginView = invalid
    m.searchView = invalid
    m.searchQuery = ""
    m.resumeLoading = false
    m.tokens = loadTokens()
    m.resume = loadResume()

    if m.tokens.access_token <> "" then
        showArtists(true)
    else
        showLogin()
    end if
end sub

' --- Navegación -------------------------------------------------------------

function onKeyEvent(key as string, press as boolean) as boolean
    if not press then return false
    if key = "back" then
        if m.top.dialog <> invalid then return false
        return handleBack()
    end if
    if m.currentViewName() = "player" then
        if key = "play" or key = "pause" or key = "playpause" then
            togglePlayback()
            return true
        end if
    end if
    return false
end function

function handleBack() as boolean
    name = m.currentViewName()
    if name = "player" then
        leavePlayer()
        return true
    end if
    if m.stack.Count() > 1 then
        popView()
        return true
    end if
    ' En la pantalla raíz dejamos que Roku cierre el canal.
    return false
end function

sub pushView(view as object, name as string)
    view.observeField("command", "onViewCommand")
    if m.stack.Count() > 0 then
        m.stack[m.stack.Count() - 1].node.visible = false
    end if
    m.views.appendChild(view)
    m.stack.push({ node: view, name: name })
    view.visible = true
    m.navSeq = m.navSeq + 1
    view.setFocus(true)
    view.callFunc("focusDefault")
end sub

function popView() as boolean
    if m.stack.Count() <= 1 then return false
    entry = m.stack.pop()
    m.views.removeChild(entry.node)
    if entry.name = "search" then m.searchView = invalid
    prev = m.stack[m.stack.Count() - 1]
    prev.node.visible = true
    m.navSeq = m.navSeq + 1
    prev.node.callFunc("focusDefault")
    return true
end function

function currentEntry() as object
    if m.stack = invalid or m.stack.Count() = 0 then return invalid
    return m.stack[m.stack.Count() - 1]
end function

function currentViewName() as string
    entry = currentEntry()
    if entry = invalid then return ""
    return entry.name
end function

function topView() as object
    entry = currentEntry()
    if entry = invalid then return invalid
    return entry.node
end function

sub clearStack()
    m.progressTimer.control = "stop"
    stopAudio()
    while m.stack.Count() > 0
        entry = m.stack.pop()
        if entry <> invalid and entry.node <> invalid then
            m.views.removeChild(entry.node)
        end if
    end while
    m.stack = []
    m.artistsView = invalid
    m.playerView = invalid
    m.loginView = invalid
    m.searchView = invalid
end sub

sub showLogin()
    clearStack()
    m.loginBusy = false
    m.artistsNext = ""
    m.artistsLoading = false
    m.activeRelease = invalid
    m.currentRelease = invalid
    m.queue = invalid
    m.queueIndex = 0
    m.searchQuery = ""
    m.resumeLoading = false
    view = CreateObject("roSGNode", "LoginView")
    view.username = m.tokens.username
    m.loginView = view
    pushView(view, "login")
end sub

sub showArtists(load as boolean)
    m.artistsNext = ""
    m.artistsLoading = false
    view = CreateObject("roSGNode", "ArtistsView")
    view.loading = load
    view.hasResume = (m.resume <> invalid)
    view.resumeText = resumeButtonText()
    m.artistsView = view
    pushView(view, "artists")
    if load then
        requestArtists("")
    else
        view.loading = false
    end if
end sub

sub showArtist(cmd as object)
    if cmd.id = invalid or cmd.id = "" then return
    view = CreateObject("roSGNode", "ArtistView")
    view.artistName = strVal(cmd.name)
    view.artistArtUrl = strVal(cmd.art_url)
    view.meta = "Cargando ediciones..."
    view.loading = true
    pushView(view, "artist")
    request({
        method: "GET"
        path: "/v1/artists/" + cmd.id
        meta: { kind: "artist", navSeq: m.navSeq, id: cmd.id }
    })
end sub

sub showRelease(cmd as object)
    if cmd.id = invalid or cmd.id = "" then return
    view = CreateObject("roSGNode", "ReleaseView")
    view.title = strVal(cmd.title)
    view.artist = strVal(cmd.artist_name)
    view.meta = releaseMeta(cmd)
    view.coverUrl = strVal(cmd.art_url)
    view.loading = true
    pushView(view, "release")
    m.activeRelease = cmd
    request({
        method: "GET"
        path: "/v1/releases/" + cmd.id
        meta: { kind: "release", navSeq: m.navSeq, id: cmd.id }
    })
end sub

' --- Peticiones --------------------------------------------------------------

sub request(job as object)
    m.pending.push(job)
    if not m.busy then runNext()
end sub

sub runNext()
    if m.busy then return
    if m.pending.Count() = 0 then return

    job = m.pending.shift()
    if job.no_auth <> true then
        job.token = m.tokens.access_token
        job.refresh_token = m.tokens.refresh_token
    end if

    m.busy = true
    worker = CreateObject("roSGNode", "Worker")
    m.worker = worker
    worker.job = job
    worker.observeField("result", "onWorkerResult")
    m.top.appendChild(worker)
    worker.control = "RUN"
end sub

sub onWorkerResult(ev as object)
    worker = m.worker
    if worker = invalid then return
    res = ev.GetData()

    worker.unobserveField("result")
    m.top.removeChild(worker)
    m.worker = invalid
    m.busy = false

    handleResult(res)
    runNext()
end sub

sub handleResult(res as object)
    if res = invalid then
        if m.loginView <> invalid then
            m.loginBusy = false
            m.loginView.busy = false
            m.loginView.errorText = "No se recibió respuesta del servidor."
        end if
        showToast("No se recibió respuesta del servidor.")
        return
    end if

    kind = ""
    if res.meta <> invalid and res.meta.kind <> invalid then kind = res.meta.kind

    ' El logout ya limpió la sesión local; el Worker solo revoca en servidor.
    if kind = "logout" then return

    if res.tokens <> invalid then
        storeTokens(res.tokens.access_token, res.tokens.refresh_token, "")
    end if

    if res.refresh_failed = true or (res.code = 401 and kind <> "login") then
        handleSessionExpired()
        return
    end if

    if kind = "login" then
        handleLogin(res)
    else if kind = "artists" then
        handleArtists(res)
    else if kind = "artist" then
        handleArtist(res)
    else if kind = "release" then
        handleRelease(res)
    else if kind = "playback" then
        handlePlayback(res)
    else if kind = "search" then
        handleSearch(res)
    else if kind = "resume" then
        handleResumeRelease(res)
    end if
end sub

sub handleSessionExpired()
    clearTokens()
    m.pending = []
    m.loginBusy = false
    clearStack()
    showLogin()
    showToast("La sesión expiró. Vuelve a entrar.")
end sub

' --- Autenticación -----------------------------------------------------------

sub onLoginCommand(cmd as object)
    if m.loginBusy then return
    m.loginBusy = true
    m.loginUsername = strVal(cmd.username)
    if m.loginView <> invalid then m.loginView.busy = true

    request({
        method: "POST"
        path: "/v1/auth/login"
        no_auth: true
        body: {
            username: strVal(cmd.username)
            password: strVal(cmd.password)
            totp_code: strVal(cmd.totp)
            device_name: "Zolo Roku"
            platform: "roku"
        }
        meta: { kind: "login" }
    })
end sub

sub handleLogin(res as object)
    if m.loginView = invalid then return
    m.loginBusy = false

    if res.code >= 200 and res.code < 300 and res.body <> invalid then
        username = m.loginUsername
        user = res.body.user
        if user <> invalid and user.username <> invalid then username = user.username
        storeTokens(res.body.access_token, res.body.refresh_token, username)
        m.loginView = invalid
        clearStack()
        showArtists(true)
        return
    end if

    code = ""
    if res.body <> invalid and res.body.code <> invalid then code = res.body.code
    if code = "totp_required" or code = "invalid_totp" then
        m.loginView.needTOTP = true
    end if

    m.loginView.busy = false
    m.loginView.errorText = errorMessage(res)
    m.loginView.callFunc("focusDefault")
end sub

' --- Catálogo ----------------------------------------------------------------

sub requestArtists(after as string)
    if m.artistsLoading then return
    m.artistsLoading = true
    if m.artistsView <> invalid then
        m.artistsView.loading = true
        m.artistsView.message = ""
    end if

    initial = (after = "")
    path = "/v1/artists?limit=100&with_releases=1"
    if after <> "" then path = path + "&after=" + after
    request({
        method: "GET"
        path: path
        meta: { kind: "artists", after: after, initial: initial }
    })
end sub

sub handleArtists(res as object)
    m.artistsLoading = false
    if m.artistsView = invalid then return
    m.artistsView.loading = false

    if res.code < 200 or res.code >= 300 or res.body = invalid then
        message = errorMessage(res)
        m.artistsView.message = message
        showToast(message)
        return
    end if

    artists = []
    if res.body.artists <> invalid then artists = res.body.artists

    if res.meta <> invalid and res.meta.initial = true then
        m.artistsView.artists = artists
    else
        m.artistsView.more_artists = artists
    end if

    m.artistsNext = ""
    if res.body.next_after <> invalid then m.artistsNext = res.body.next_after
    m.artistsView.nextAfter = m.artistsNext
    m.artistsView.message = ""

    if m.currentViewName() = "artists" then m.artistsView.callFunc("focusDefault")
end sub

sub handleArtist(res as object)
    if res.meta = invalid or res.meta.navSeq <> m.navSeq then return
    if m.currentViewName() <> "artist" then return
    view = topView()
    if view = invalid then return

    if res.code < 200 or res.code >= 300 or res.body = invalid then
        view.loading = false
        view.message = errorMessage(res)
        showToast(view.message)
        return
    end if

    body = res.body
    count = 0
    if body.releases <> invalid then count = body.releases.Count()

    view.artistName = strVal(body.name)
    view.artistArtUrl = strVal(body.art_url)
    if count = 1 then
        view.meta = "1 edición"
    else
        view.meta = count.ToStr() + " ediciones"
    end if
    if body.releases <> invalid then view.releases = body.releases else view.releases = []
    view.loading = false
    view.message = ""
    view.callFunc("focusDefault")
end sub

sub handleRelease(res as object)
    if res.meta = invalid or res.meta.navSeq <> m.navSeq then return
    if m.currentViewName() <> "release" then return
    view = topView()
    if view = invalid then return

    if res.code < 200 or res.code >= 300 or res.body = invalid then
        view.loading = false
        view.message = errorMessage(res)
        showToast(view.message)
        return
    end if

    body = res.body
    m.activeRelease = body
    view.title = strVal(body.title)
    view.artist = albumArtistName(body)
    view.meta = releaseMeta(body)
    view.coverUrl = strVal(body.art_url)
    if body.tracks <> invalid then view.tracks = body.tracks else view.tracks = []
    view.loading = false
    view.message = ""
    view.callFunc("focusDefault")
end sub

' --- Comandos de las vistas --------------------------------------------------

sub onViewCommand(ev as object)
    cmd = ev.GetData()
    if cmd = invalid or cmd.type = invalid then return
    kind = cmd.type

    if kind = "login" then
        onLoginCommand(cmd)
    else if kind = "loadMore" then
        if m.currentViewName() = "artists" and m.artistsNext <> "" then requestArtists(m.artistsNext)
    else if kind = "openArtist" then
        showArtist(cmd)
    else if kind = "openRelease" then
        showRelease(cmd)
    else if kind = "play" then
        onPlayCommand(cmd)
    else if kind = "toggle" then
        togglePlayback()
    else if kind = "next" then
        nextTrack()
    else if kind = "prev" then
        prevTrack()
    end if
end sub

sub onPlayCommand(cmd as object)
    if m.activeRelease = invalid then return
    tracks = m.activeRelease.tracks
    if tracks = invalid or tracks.Count() = 0 then
        showToast("Las pistas aún se están cargando.")
        return
    end if
    index = cmd.index
    if index = invalid or index < 0 or index >= tracks.Count() then return
    startPlayback(m.activeRelease, index)
end sub

' --- Reproducción ------------------------------------------------------------

sub startPlayback(release as object, index as integer)
    if release = invalid or release.tracks = invalid then return
    if index < 0 or index >= release.tracks.Count() then return
    m.currentRelease = release
    m.queue = release.tracks
    m.queueIndex = index
    m.playSeq = m.playSeq + 1
    ensurePlayer()
    populatePlayer()
    requestPlayback()
end sub

sub ensurePlayer()
    if m.currentViewName() = "player" then return
    view = CreateObject("roSGNode", "NowPlayingView")
    m.playerView = view
    pushView(view, "player")
end sub

sub populatePlayer()
    if m.playerView = invalid or m.queue = invalid then return
    if m.queueIndex < 0 or m.queueIndex >= m.queue.Count() then return

    track = m.queue[m.queueIndex]
    rel = m.currentRelease
    album = strVal(rel.title)
    artistName = albumArtistName(rel)
    if artistName <> "" then album = album + " · " + artistName

    m.playerView.title = strVal(track.title)
    m.playerView.artist = trackArtists(track, rel)
    m.playerView.album = album
    m.playerView.coverUrl = strVal(rel.art_url)
    m.playerView.duration = trackDurationSeconds(track)
    m.playerView.position = 0
    m.playerView.queueIndex = m.queueIndex + 1
    m.playerView.queueCount = m.queue.Count()
    m.playerView.loading = true
    m.playerView.isPlaying = false
    m.playerView.state = "Cargando"
end sub

sub requestPlayback()
    if m.queue = invalid or m.queueIndex < 0 or m.queueIndex >= m.queue.Count() then return
    if m.playerView = invalid then return

    track = m.queue[m.queueIndex]
    if track.has_file <> true then
        m.playerView.loading = false
        m.playerView.state = "Sin archivo"
        showToast("Esta pista no tiene un archivo disponible.")
        return
    end if

    recordingID = strVal(track.recording_id)
    if recordingID = "" then
        m.playerView.loading = false
        m.playerView.state = "Sin archivo"
        showToast("Esta pista no tiene una grabación reproducible.")
        return
    end if

    m.playSeq = m.playSeq + 1
    m.playerView.loading = true
    m.playerView.state = "Cargando"
    request({
        method: "GET"
        path: "/v1/recordings/" + recordingID + "/playback"
        meta: { kind: "playback", playSeq: m.playSeq }
    })
end sub

sub handlePlayback(res as object)
    if res.meta = invalid or res.meta.playSeq <> m.playSeq then return
    if m.currentViewName() <> "player" or m.playerView = invalid then return

    if res.code < 200 or res.code >= 300 or res.body = invalid or res.body.url = invalid then
        m.playerView.loading = false
        m.playerView.isPlaying = false
        m.playerView.state = "Error"
        showToast(errorMessage(res))
        return
    end if

    if m.queue = invalid or m.queueIndex < 0 or m.queueIndex >= m.queue.Count() then return
    track = m.queue[m.queueIndex]

    m.playerView.loading = false
    m.playerView.isPlaying = true
    m.playerView.state = "Reproduciendo"
    m.playerView.duration = trackDurationSeconds(track)

    content = CreateObject("roSGNode", "ContentNode")
    content.url = res.body.url
    content.streamFormat = "mp3"
    content.title = strVal(track.title)
    content.artist = m.playerView.artist
    content.album = m.playerView.album
    content.HttpCertificatesFile = "common:/certs/ca-bundle.crt"
    m.audio.content = content
    m.audio.control = "play"
    m.progressTimer.control = "start"
end sub

sub onAudioState()
    if m.currentViewName() <> "player" or m.playerView = invalid then return
    state = m.audio.state

    if state = "playing" then
        m.playerView.isPlaying = true
        m.playerView.loading = false
        m.playerView.state = "Reproduciendo"
        m.progressTimer.control = "start"
    else if state = "buffering" then
        m.playerView.loading = true
        m.playerView.state = "Cargando"
    else if state = "paused" then
        m.playerView.isPlaying = false
        m.playerView.loading = false
        m.playerView.state = "En pausa"
        m.progressTimer.control = "stop"
    else if state = "stopped" then
        m.playerView.isPlaying = false
        m.playerView.loading = false
        m.progressTimer.control = "stop"
    else if state = "finished" then
        m.playerView.isPlaying = false
        m.progressTimer.control = "stop"
        if m.queue <> invalid and m.queueIndex < m.queue.Count() - 1 then
            m.queueIndex = m.queueIndex + 1
            populatePlayer()
            requestPlayback()
        else
            m.playerView.state = "Fin"
            m.playerView.position = m.playerView.duration
        end if
    else if state = "error" then
        m.playerView.loading = false
        m.playerView.isPlaying = false
        m.playerView.state = "Error"
        m.progressTimer.control = "stop"
        showToast("No se pudo reproducir: " + strVal(m.audio.errorMsg))
    end if
end sub

sub onProgressTick()
    if m.currentViewName() <> "player" or m.playerView = invalid then
        m.progressTimer.control = "stop"
        return
    end if
    currentPosition = m.audio.position
    dur = m.audio.duration
    if currentPosition <> invalid then m.playerView.position = currentPosition
    if dur <> invalid and dur > 0 then m.playerView.duration = dur
end sub

sub togglePlayback()
    if m.playerView = invalid or m.playerView.loading then return
    state = m.audio.state
    if state = "playing" then
        m.audio.control = "pause"
    else if state = "paused" then
        m.audio.control = "resume"
    else
        requestPlayback()
    end if
end sub

sub nextTrack()
    if m.queue = invalid or m.queue.Count() = 0 then return
    if m.queueIndex < m.queue.Count() - 1 then
        m.queueIndex = m.queueIndex + 1
    else
        m.queueIndex = 0
    end if
    populatePlayer()
    requestPlayback()
end sub

sub prevTrack()
    if m.queue = invalid or m.queue.Count() = 0 then return
    positionSeconds = m.audio.position
    if positionSeconds <> invalid and positionSeconds > 5 then
        m.audio.seek = 0
        if m.playerView <> invalid then m.playerView.position = 0
        return
    end if
    if m.queueIndex > 0 then
        m.queueIndex = m.queueIndex - 1
    else
        m.queueIndex = m.queue.Count() - 1
    end if
    populatePlayer()
    requestPlayback()
end sub

sub leavePlayer()
    m.playSeq = m.playSeq + 1
    stopAudio()
    if m.currentViewName() = "player" then popView()
    m.playerView = invalid
end sub

sub stopAudio()
    m.progressTimer.control = "stop"
    if m.audio <> invalid then
        m.audio.control = "stop"
        m.audio.content = invalid
    end if
end sub

' --- Tokens ------------------------------------------------------------------

function loadTokens() as object
    reg = CreateObject("roRegistrySection", "zolo")
    access = reg.Read("access_token")
    refresh = reg.Read("refresh_token")
    username = reg.Read("username")
    if access = invalid then access = ""
    if refresh = invalid then refresh = ""
    if username = invalid then username = ""
    return { access_token: access, refresh_token: refresh, username: username }
end function

sub storeTokens(access, refresh, username)
    a = ""
    r = ""
    if access <> invalid then a = access
    if refresh <> invalid then r = refresh

    reg = CreateObject("roRegistrySection", "zolo")
    reg.Write("access_token", a)
    reg.Write("refresh_token", r)
    if username <> invalid and username <> "" then
        reg.Write("username", username)
        m.tokens.username = username
    end if
    reg.Flush()

    m.tokens.access_token = a
    m.tokens.refresh_token = r
end sub

sub clearTokens()
    reg = CreateObject("roRegistrySection", "zolo")
    reg.Delete("access_token")
    reg.Delete("refresh_token")
    reg.Flush()
    m.tokens.access_token = ""
    m.tokens.refresh_token = ""
end sub

' --- Utilidades --------------------------------------------------------------

sub showToast(text as string)
    if text = "" then return
    m.toast.text = text
    m.toastBox.visible = true
    m.toastTimer.control = "start"
end sub

sub onToastTimeout()
    m.toastBox.visible = false
end sub

function errorMessage(res as object) as string
    if res = invalid then return "No se recibió respuesta del servidor."
    if res.body <> invalid then
        if res.body.detail <> invalid and res.body.detail <> "" then return res.body.detail
        if res.body.error <> invalid and res.body.error <> "" then return res.body.error
    end if
    if res.error <> invalid and res.error <> "" then return res.error
    if res.code = 0 then return "No se pudo conectar. Revisa la red del Roku."
    return "Error del servidor (" + res.code.ToStr() + ")."
end function

function strVal(v) as string
    if v = invalid then return ""
    if type(v) = "String" then return v
    return v.ToStr()
end function

function joinStrings(items as object, sep as string) as string
    out = ""
    if items = invalid then return out
    for i = 0 to items.Count() - 1
        if i > 0 then out = out + sep
        out = out + strVal(items[i])
    end for
    return out
end function

function trackArtists(track as object, release as object) as string
    if track <> invalid and track.artists <> invalid and track.artists.Count() > 0 then
        return joinStrings(track.artists, ", ")
    end if
    return albumArtistName(release)
end function

function albumArtistName(rel as object) as string
    if rel = invalid then return ""
    aa = rel.album_artist
    if aa <> invalid and aa.name <> invalid then return aa.name
    return ""
end function

function trackDurationSeconds(track as object) as float
    if track = invalid or track.duration_ms = invalid then return 0.0
    return track.duration_ms / 1000.0
end function

function releaseMeta(rel as object) as string
    if rel = invalid then return ""
    parts = []
    if rel.year <> invalid then parts.push(rel.year.ToStr())
    label = typeLabel(strVal(rel.type))
    if label <> "" then parts.push(label)
    count = rel.track_count
    if (count = invalid or count = 0) and rel.tracks <> invalid then count = rel.tracks.Count()
    if count <> invalid and count > 0 then
        if count = 1 then
            parts.push("1 pista")
        else
            parts.push(count.ToStr() + " pistas")
        end if
    end if
    return joinStrings(parts, " · ")
end function

function typeLabel(t as string) as string
    if t = "album" then return "Álbum"
    if t = "single" then return "Sencillo"
    if t = "ep" then return "EP"
    if t = "compilation" then return "Recopilatorio"
    if t = "soundtrack" then return "Banda sonora"
    if t = "live" then return "En directo"
    if t = "other" then return "Otro"
    return t
end function
