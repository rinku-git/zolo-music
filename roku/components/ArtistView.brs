' Ediciones de un artista.
sub init()
    m.nameLabel = m.top.findNode("artistName")
    m.metaLabel = m.top.findNode("meta")
    m.art = m.top.findNode("art")
    m.grid = m.top.findNode("grid")
    m.status = m.top.findNode("status")

    m.content = invalid
    m.releaseList = []
    m.grid.observeField("itemSelected", "onGridSelected")

    m.top.loading = false
    refresh()
    updateStatus()
end sub

sub focusDefault()
    if m.grid <> invalid then m.grid.setFocus(true)
end sub

sub onHeaderChanged()
    refresh()
end sub

sub onStateChanged()
    updateStatus()
end sub

sub refresh()
    m.nameLabel.text = strVal(m.top.artistName)
    m.metaLabel.text = strVal(m.top.meta)

    url = strVal(m.top.artistArtUrl)
    if url = "" then
        m.art.visible = false
    else
        m.art.uri = url
        m.art.visible = true
    end if
end sub

sub onReleases()
    items = m.top.releases
    root = CreateObject("roSGNode", "ContentNode")
    m.releaseList = []

    if items <> invalid then
        for each release in items
            root.appendChild(toContent(release))
            m.releaseList.push(release)
        end for
    end if

    m.content = root
    m.grid.content = root
    updateStatus()
    if m.top.visible then m.grid.setFocus(true)
end sub

sub onGridSelected()
    index = m.grid.itemSelected
    if index < 0 or index >= m.releaseList.Count() then return

    release = m.releaseList[index]
    m.top.command = {
        type: "openRelease"
        id: strVal(release.id)
        title: strVal(release.title)
        art_url: strVal(release.art_url)
        artist_name: strVal(m.top.artistName)
    }
end sub

function toContent(release as object) as object
    node = CreateObject("roSGNode", "ReleaseContent")
    node.releaseId = strVal(release.id)
    node.releaseTitle = strVal(release.title)
    node.releaseMeta = releaseMeta(release)
    node.coverUrl = strVal(release.art_url)
    return node
end function

function releaseMeta(release as object) as string
    parts = []
    if release.year <> invalid then parts.push(release.year.ToStr())

    kind = strVal(release.type)
    if kind <> "" then parts.push(typeLabel(kind))

    return joinStrings(parts, " · ")
end function

sub updateStatus()
    if m.top.loading then
        m.status.text = "Cargando ediciones..."
        m.status.visible = true
    else if m.top.message <> "" then
        m.status.text = m.top.message
        m.status.visible = true
    else if m.content = invalid or m.content.GetChildCount() = 0 then
        m.status.text = "Este artista todavía no tiene ediciones."
        m.status.visible = true
    else
        m.status.visible = false
    end if
end sub

function typeLabel(kind as string) as string
    if kind = "album" then return "Álbum"
    if kind = "single" then return "Sencillo"
    if kind = "ep" then return "EP"
    if kind = "compilation" then return "Recopilatorio"
    if kind = "soundtrack" then return "Banda sonora"
    if kind = "live" then return "En directo"
    if kind = "other" then return "Otro"
    return kind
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
