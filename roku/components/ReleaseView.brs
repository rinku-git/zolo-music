' Detalle de una edición: portada y lista de pistas.
sub init()
    m.titleLabel = m.top.findNode("releaseTitle")
    m.artistLabel = m.top.findNode("artist")
    m.metaLabel = m.top.findNode("meta")
    m.art = m.top.findNode("art")
    m.list = m.top.findNode("list")
    m.status = m.top.findNode("status")

    m.content = invalid
    m.list.observeField("itemSelected", "onItemSelected")

    m.top.loading = false
    refresh()
    updateStatus()
end sub

sub focusDefault()
    if m.list <> invalid then m.list.setFocus(true)
end sub

sub onHeaderChanged()
    refresh()
end sub

sub onStateChanged()
    updateStatus()
end sub

sub refresh()
    m.titleLabel.text = strVal(m.top.title)
    m.artistLabel.text = strVal(m.top.artist)
    m.metaLabel.text = strVal(m.top.meta)

    url = strVal(m.top.coverUrl)
    if url = "" then
        m.art.visible = false
    else
        m.art.uri = url
        m.art.visible = true
    end if
end sub

sub onTracks()
    items = m.top.tracks
    root = CreateObject("roSGNode", "ContentNode")

    if items <> invalid then
        for i = 0 to items.Count() - 1
            root.appendChild(toContent(items[i], i))
        end for
    end if

    m.content = root
    m.list.content = root
    updateStatus()
    if m.top.visible then m.list.setFocus(true)
end sub

sub onItemSelected()
    index = m.list.itemSelected
    if m.content = invalid then return
    if index < 0 or index >= m.content.GetChildCount() then return
    m.top.command = { type: "play", index: index }
end sub

function toContent(track as object, index as integer) as object
    node = CreateObject("roSGNode", "TrackContent")
    node.trackIndex = index
    node.trackTitle = strVal(track.title)
    node.trackArtists = joinStrings(track.artists, ", ")

    number = track.track_no
    if number = invalid then number = index + 1
    node.trackNumber = number.ToStr()

    node.hasFile = (track.has_file = true)
    if node.hasFile then
        node.durationText = formatDuration(track.duration_ms)
    else
        node.durationText = "Sin archivo"
    end if

    return node
end function

sub updateStatus()
    if m.top.loading then
        m.status.text = "Cargando pistas..."
        m.status.visible = true
    else if m.top.message <> "" then
        m.status.text = m.top.message
        m.status.visible = true
    else if m.content = invalid or m.content.GetChildCount() = 0 then
        m.status.text = "Esta edición no tiene pistas."
        m.status.visible = true
    else
        m.status.visible = false
    end if
end sub

function formatDuration(ms) as string
    if ms = invalid or ms <= 0 then return "--:--"
    total = Int(ms / 1000)
    minutes = Int(total / 60)
    seconds = total - minutes * 60
    out = minutes.ToStr() + ":"
    if seconds < 10 then out = out + "0"
    return out + seconds.ToStr()
end function

function joinStrings(items as object, separator as string) as string
    out = ""
    if items = invalid then return out
    for i = 0 to items.Count() - 1
        if i > 0 then out = out + separator
        out = out + strVal(items[i])
    end for
    return out
end function

function strVal(value) as string
    if value = invalid then return ""
    if type(value) = "String" then return value
    return value.ToStr()
end function
