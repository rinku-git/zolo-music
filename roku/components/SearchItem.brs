' Fila de resultado de búsqueda (artista, edición o grabación).
sub init()
    m.gold = "0xFFD700FF"
    m.white = "0xFFFFFFFF"
    m.muted = "0x8A8A8AFF"

    m.art = m.top.findNode("art")
    m.primaryText = m.top.findNode("primaryText")
    m.secondaryText = m.top.findNode("secondaryText")
    m.metaText = m.top.findNode("metaText")
    m.playable = true
end sub

sub onContent()
    content = m.top.itemContent
    if content = invalid then return

    m.primaryText.text = content.primaryText
    m.secondaryText.text = content.secondaryText
    m.metaText.text = content.metaText
    m.playable = (content.isPlayable <> false)

    url = content.coverUrl
    if url = invalid or url = "" then
        m.art.visible = false
    else
        m.art.uri = url
        m.art.visible = true
    end if

    updateFocus()
end sub

sub onFocus()
    updateFocus()
end sub

sub updateFocus()
    if m.top.focusPercent > 0.5 then
        m.primaryText.color = m.gold
        m.metaText.color = m.gold
    else
        m.primaryText.color = m.white
        m.metaText.color = m.muted
    end if

    if m.playable <> true then
        m.primaryText.color = m.muted
        m.metaText.color = m.muted
    end if

    m.secondaryText.color = m.muted
end sub
