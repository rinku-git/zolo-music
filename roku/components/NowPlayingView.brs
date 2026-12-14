' Pantalla de reproducción: portada, datos de la pista y controles.
sub init()
    m.titleLabel = m.top.findNode("titleLabel")
    m.artistLabel = m.top.findNode("artistLabel")
    m.albumLabel = m.top.findNode("albumLabel")
    m.stateLabel = m.top.findNode("stateLabel")
    m.queueLabel = m.top.findNode("queueLabel")
    m.positionLabel = m.top.findNode("positionLabel")
    m.durationLabel = m.top.findNode("durationLabel")
    m.art = m.top.findNode("art")
    m.fill = m.top.findNode("progressFill")
    m.prevButton = m.top.findNode("prevButton")
    m.playButton = m.top.findNode("playButton")
    m.nextButton = m.top.findNode("nextButton")

    m.prevButton.observeField("buttonSelected", "onPrev")
    m.playButton.observeField("buttonSelected", "onToggle")
    m.nextButton.observeField("buttonSelected", "onNext")

    refresh()
end sub

sub focusDefault()
    if m.playButton <> invalid then m.playButton.setFocus(true)
end sub

sub onPrev()
    m.top.command = { type: "prev" }
end sub

sub onToggle()
    m.top.command = { type: "toggle" }
end sub

sub onNext()
    m.top.command = { type: "next" }
end sub

sub refresh()
    m.titleLabel.text = strVal(m.top.title)
    m.artistLabel.text = strVal(m.top.artist)
    m.albumLabel.text = strVal(m.top.album)

    url = strVal(m.top.coverUrl)
    if url = "" then
        m.art.visible = false
    else
        m.art.uri = url
        m.art.visible = true
    end if

    if m.top.loading then
        m.playButton.text = "Cargando"
    else if m.top.isPlaying then
        m.playButton.text = "Pausa"
    else
        m.playButton.text = "Reproducir"
    end if

    state = strVal(m.top.state)
    m.stateLabel.text = state
    m.stateLabel.visible = (state <> "")

    if m.top.queueIndex > 0 and m.top.queueCount > 0 then
        m.queueLabel.text = m.top.queueIndex.ToStr() + " de " + m.top.queueCount.ToStr()
    else
        m.queueLabel.text = ""
    end if

    updateProgress()
end sub

sub updateProgress()
    duration = m.top.duration
    if duration = invalid or duration < 0 then duration = 0

    position = m.top.position
    if position = invalid or position < 0 then position = 0
    if duration > 0 and position > duration then position = duration

    ratio = 0.0
    if duration > 0 then ratio = position / duration
    m.fill.width = 780 * ratio

    m.positionLabel.text = formatTime(position)
    m.durationLabel.text = formatTime(duration)
end sub

function formatTime(seconds as float) as string
    if seconds = invalid or seconds < 0 then seconds = 0
    total = Int(seconds)
    minutes = Int(total / 60)
    rest = total - minutes * 60

    out = minutes.ToStr() + ":"
    if rest < 10 then out = out + "0"
    return out + rest.ToStr()
end function

function strVal(value) as string
    if value = invalid then return ""
    if type(value) = "String" then return value
    return value.ToStr()
end function
