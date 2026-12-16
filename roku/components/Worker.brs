' Worker: ejecuta una petición HTTP en su propio hilo para no bloquear la UI.
' MainScene coloca el trabajo en job y recibe el código, el JSON y los tokens
' renovados (si los hubo) en result.
sub init()
    m.top.functionName = "performJob"
end sub

function apiBase() as string
    return "https://musicapp-api-production.up.railway.app"
end function

function apiTimeoutMs() as integer
    return 60000
end function

sub performJob()
    job = m.top.job
    if job = invalid then
        m.top.result = { code: 0, error: "trabajo vacío", meta: invalid }
        return
    end if

    res = perform(job)
    res.meta = job.meta
    m.top.result = res
end sub

function perform(job as object) as object
    res = send(job)

    ' Access token vencido: renovar una vez y repetir.
    if res.code = 401 and job.token <> invalid and job.token <> "" and job.refresh_token <> invalid and job.refresh_token <> "" then
        tokens = refreshTokens(job.refresh_token)
        if tokens = invalid then
            res.refresh_failed = true
        else
            job.token = tokens.access_token
            res = send(job)
            res.tokens = tokens
            res.refreshed = true
        end if
    end if

    return res
end function

function refreshTokens(refreshToken as string) as object
    res = send({
        method: "POST"
        path: "/v1/auth/refresh"
        token: ""
        refresh_token: ""
        body: { refresh_token: refreshToken, device_name: "Zolo Roku", platform: "roku" }
    })
    if res.code >= 200 and res.code < 300 and res.body <> invalid then
        access = res.body.access_token
        refresh = res.body.refresh_token
        if access <> invalid and refresh <> invalid then
            return { access_token: access, refresh_token: refresh }
        end if
    end if
    return invalid
end function

function send(job as object) as object
    url = apiBase() + job.path
    xfer = CreateObject("roUrlTransfer")
    xfer.SetCertificatesFile("common:/certs/ca-bundle.crt")
    xfer.InitClientCertificates()
    xfer.SetUrl(url)
    xfer.AddHeader("Accept", "application/json")
    xfer.EnableEncodings(true)
    if job.token <> invalid and job.token <> "" then
        xfer.AddHeader("Authorization", "Bearer " + job.token)
    end if

    port = CreateObject("roMessagePort")
    xfer.SetMessagePort(port)

    started = false
    if job.method = "POST" then
        payload = ""
        if job.body <> invalid then
            payload = FormatJson(job.body)
            xfer.AddHeader("Content-Type", "application/json")
        end if
        started = xfer.AsyncPostFromString(payload)
    else
        started = xfer.AsyncGetToString()
    end if

    if not started then
        return { code: 0, error: "no se pudo iniciar la petición" }
    end if

    msg = wait(apiTimeoutMs(), port)
    if msg = invalid then
        return { code: 0, error: "tiempo de espera agotado" }
    end if
    if type(msg) <> "roUrlEvent" then
        return { code: 0, error: "respuesta inesperada" }
    end if

    code = msg.GetResponseCode()
    raw = msg.GetString()
    out = { code: code, body: invalid }
    if raw <> "" and raw <> invalid then
        parsed = ParseJson(raw)
        if parsed <> invalid then
            out.body = parsed
        end if
    end if
    reason = msg.GetFailureReason()
    if reason <> "" and reason <> invalid then
        out.error = reason
    end if
    return out
end function
