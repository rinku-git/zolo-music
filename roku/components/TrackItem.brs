' Fila de pista dentro de una edición.
sub init()
    m.gold = "0xFFD700FF"
    m.white = "0xFFFFFFFF"
    m.muted = "0x8A8A8AFF"
    m.trackNumber = m.top.findNode("trackNumber")
    m.trackTitle = m.top.findNode("trackTitle")
    m.trackArtists = m.top.findNode("trackArtists")
    m.durationText = m.top.findNode("durationText")
    m.hasFile = false
end sub

sub onContent()
    content = m.top.itemContent
    if content = invalid then return

    m.trackNumber.text = content.trackNumber
    m.trackTitle.text = content.trackTitle
    m.trackArtists.text = content.trackArtists
    m.durationText.text = content.durationText
    m.hasFile = (content.hasFile = true)

    updateFocus()
end sub

sub onFocus()
    updateFocus()
end sub

sub updateFocus()
    if m.top.focusPercent > 0.5 then
        m.trackTitle.color = m.gold
        m.trackNumber.color = m.gold
        m.durationText.color = m.gold
    else
        m.trackTitle.color = m.white
        m.trackNumber.color = m.muted
        m.durationText.color = m.muted
    end if

    if m.hasFile <> true then
        m.trackTitle.color = m.muted
        m.durationText.color = m.muted
    end if

    m.trackArtists.color = m.muted
end sub
