' Pantalla de búsqueda en el catálogo. El teclado estándar de Roku edita el
' término y MainScene ejecuta GET /v1/search.
sub init()
    m.queryButton = m.top.findNode("queryButton")
    m.list = m.top.findNode("list")
    m.status = m.top.findNode("status")
    m.countLabel = m.top.findNode("countLabel")

    m.dialog = invalid
    m.rows = []
    m.content = invalid

    m.queryButton.observeField("buttonSelected", "onQuery")
    m.list.observeField("itemSelected", "onItemSelected")

    m.top.loading = false
    updateQueryButton()
    updateStatus()
end sub

sub focusDefault()
    if m.queryButton <> invalid then m.queryButton.setFocus(true)
end sub

sub onQueryChanged()
    updateQueryButton()
    updateStatus()
end sub

sub onStateChanged()
    updateStatus()
end sub

sub onQuery()
    editQuery()
end sub

sub editQuery()
    dialog = CreateObject("roSGNode", "StandardKeyboardDialog")
    if dialog = invalid then
        m.top.message = "No se pudo abrir el teclado."
        return
    end if

    dialog.title = "Buscar en Zolo"
    dialog.buttons = ["Buscar", "Cancelar"]
    dialog.keyboardDomain = "generic"
    dialog.text = strVal(m.top.query)

    m.dialog = dialog
    dialog.observeField("buttonSelected", "onDialogButton")
    dialog.observeField("wasClosed", "onDialogClosed")

    scene = m.top.getScene()
    if scene = invalid then return
    scene.dialog = dialog

    if dialog.textEditBox <> invalid then
        dialog.textEditBox.maxTextLength = 80
    end if
end sub

sub onDialogButton()
    dialog = m.dialog
    if dialog = invalid then return

    accepted = (dialog.buttonSelected = 0)
    text = strVal(dialog.text)

    m.dialog = invalid
    dialog.close = true
    scene = m.top.getScene()
    if scene <> invalid then scene.dialog = invalid

    m.queryButton.setFocus(true)
    if not accepted then return

    text = Trim(text)
    m.top.query = text
    if text = "" then
        m.top.message = ""
        updateQueryButton()
        updateStatus()
        return
    end if

    m.top.message = ""
    m.top.command = { type: "search", query: text }
end sub

sub onDialogClosed()
    if m.dialog = invalid then return
    m.dialog = invalid
    scene = m.top.getScene()
    if scene <> invalid then scene.dialog = invalid
    m.queryButton.setFocus(true)
end sub

sub onResults()
    items = m.top.results
    root = CreateObject("roSGNode", "ContentNode")
    m.rows = []

    if items <> invalid then
        for each row in items
            node = CreateObject("roSGNode", "SearchContent")
            node.kind = strVal(row.kind)
            node.primaryText = strVal(row.title)
            node.secondaryText = strVal(row.subtitle)
            node.metaText = strVal(row.meta)
            node.coverUrl = strVal(row.cover_url)
            node.isPlayable = (row.playable <> false)
            root.appendChild(node)
            m.rows.push(row)
        end for
    end if

    m.content = root
    m.list.content = root
    updateStatus()
    if m.top.visible and m.rows.Count() > 0 then m.list.setFocus(true)
end sub

sub onItemSelected()
    index = m.list.itemSelected
    if index < 0 or index >= m.rows.Count() then return

    row = m.rows[index]
    kind = strVal(row.kind)

    if kind = "artist" then
        m.top.command = {
            type: "openArtist"
            id: strVal(row.id)
            name: strVal(row.title)
            art_url: strVal(row.cover_url)
        }
    else if kind = "release" then
        m.top.command = {
            type: "openRelease"
            id: strVal(row.id)
            title: strVal(row.title)
            art_url: strVal(row.cover_url)
            artist_name: strVal(row.artist_name)
        }
    else if kind = "recording" then
        if row.playable <> true then
            m.top.message = "Esa grabación no tiene archivo disponible."
            return
        end if
        m.top.command = {
            type: "playRecording"
            recording_id: strVal(row.recording_id)
            title: strVal(row.title)
            artists: row.artists
            duration_ms: row.duration_ms
            art_url: strVal(row.cover_url)
        }
    end if
end sub

sub updateQueryButton()
    query = Trim(strVal(m.top.query))
    if query = "" then
        m.queryButton.text = "Escribe tu búsqueda"
    else
        m.queryButton.text = "Buscar: " + query
    end if
end sub

sub updateStatus()
    count = 0
    if m.content <> invalid then count = m.content.GetChildCount()

    if count > 0 then
        m.countLabel.text = count.ToStr() + " resultados"
    else
        m.countLabel.text = ""
    end if

    if m.top.loading then
        m.status.text = "Buscando..."
        m.status.visible = true
    else if m.top.message <> "" then
        m.status.text = m.top.message
        m.status.visible = true
    else if count = 0 then
        if Trim(strVal(m.top.query)) = "" then
            m.status.text = "Escribe un artista, una edición o una canción."
        else
            m.status.text = "Sin resultados para «" + Trim(strVal(m.top.query)) + "»."
        end if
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
