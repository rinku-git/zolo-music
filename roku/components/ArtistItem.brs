' Elemento de la rejilla de artistas.
sub init()
    m.gold = "0xFFD700FF"
    m.white = "0xFFFFFFFF"
    m.art = m.top.findNode("art")
    m.artistName = m.top.findNode("artistName")
    m.releaseCount = m.top.findNode("releaseCount")
end sub

sub onContent()
    content = m.top.itemContent
    if content = invalid then return

    m.artistName.text = content.artistName

    count = content.releaseCount
    if count = 1 then
        m.releaseCount.text = "1 edición"
    else
        m.releaseCount.text = count.ToStr() + " ediciones"
    end if

    url = content.artUrl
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
        m.artistName.color = m.gold
    else
        m.artistName.color = m.white
    end if
end sub
