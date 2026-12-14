' Elemento de la rejilla de ediciones de un artista.
sub init()
    m.gold = "0xFFD700FF"
    m.white = "0xFFFFFFFF"
    m.art = m.top.findNode("art")
    m.releaseTitle = m.top.findNode("releaseTitle")
    m.releaseMeta = m.top.findNode("releaseMeta")
end sub

sub onContent()
    content = m.top.itemContent
    if content = invalid then return

    m.releaseTitle.text = content.releaseTitle
    m.releaseMeta.text = content.releaseMeta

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
        m.releaseTitle.color = m.gold
    else
        m.releaseTitle.color = m.white
    end if
end sub
