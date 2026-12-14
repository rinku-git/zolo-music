' Rejilla de artistas con paginación incremental.
sub init()
    m.grid = m.top.findNode("grid")
    m.countLabel = m.top.findNode("countLabel")
    m.status = m.top.findNode("status")
    m.content = invalid
    m.artistList = []

    m.grid.observeField("itemFocused", "onGridFocused")
    m.grid.observeField("itemSelected", "onGridSelected")

    m.top.loading = false
    updateStatus()
end sub

sub focusDefault()
    if m.grid <> invalid then m.grid.setFocus(true)
end sub

sub onStateChanged()
    updateStatus()
end sub

sub onArtists()
    items = m.top.artists
    root = CreateObject("roSGNode", "ContentNode")
    m.artistList = []

    if items <> invalid then
        for each artist in items
            root.appendChild(toContent(artist))
            m.artistList.push(artist)
        end for
    end if

    m.content = root
    m.grid.content = root
    updateStatus()
    if m.top.visible then m.grid.setFocus(true)
end sub

sub onMoreArtists()
    items = m.top.more_artists
    if items = invalid or items.Count() = 0 then return
    if m.content = invalid then return

    for each artist in items
        m.content.appendChild(toContent(artist))
        m.artistList.push(artist)
    end for
    updateStatus()
end sub

sub onGridSelected()
    index = m.grid.itemSelected
    if index < 0 or index >= m.artistList.Count() then return

    artist = m.artistList[index]
    m.top.command = {
        type: "openArtist"
        id: strVal(artist.id)
        name: strVal(artist.name)
        art_url: strVal(artist.art_url)
    }
end sub

sub onGridFocused()
    if m.top.loading or m.top.nextAfter = "" then return
    if m.content = invalid then return

    count = m.content.GetChildCount()
    if count = 0 then return
    if m.grid.itemFocused >= count - 12 then
        m.top.command = { type: "loadMore" }
    end if
end sub

function toContent(artist as object) as object
    node = CreateObject("roSGNode", "ArtistContent")
    node.artistId = strVal(artist.id)
    node.artistName = strVal(artist.name)
    node.artUrl = strVal(artist.art_url)
    count = artist.release_count
    if count = invalid then count = 0
    node.releaseCount = count
    return node
end function

sub updateStatus()
    if m.content <> invalid then
        count = m.content.GetChildCount()
        if count = 1 then
            m.countLabel.text = "1 artista"
        else
            m.countLabel.text = count.ToStr() + " artistas"
        end if
    else
        m.countLabel.text = ""
    end if

    if m.top.loading then
        m.status.text = "Cargando artistas..."
        m.status.visible = true
    else if m.top.message <> "" then
        m.status.text = m.top.message
        m.status.visible = true
    else if m.content = invalid or m.content.GetChildCount() = 0 then
        m.status.text = "Aún no hay artistas con ediciones en la biblioteca."
        m.status.visible = true
    else
        m.status.visible = false
    end if
end sub

function strVal(value) as string
    if value = invalid then return ""
    if type(value) = "String" then return value
    return value.ToStr()
end function
