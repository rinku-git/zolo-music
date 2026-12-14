' Pantalla de acceso. Los campos abren un teclado estándar de Roku y al
' enviar la orden MainScene realiza la petición de login.
sub init()
    m.usernameButton = m.top.findNode("usernameButton")
    m.passwordButton = m.top.findNode("passwordButton")
    m.totpButton = m.top.findNode("totpButton")
    m.signInButton = m.top.findNode("signInButton")
    m.errorLabel = m.top.findNode("errorLabel")

    m.username = strVal(m.top.username)
    m.password = ""
    m.totp = ""
    m.editField = ""
    m.dialog = invalid

    m.usernameButton.observeField("buttonSelected", "onUsername")
    m.passwordButton.observeField("buttonSelected", "onPassword")
    m.totpButton.observeField("buttonSelected", "onTOTP")
    m.signInButton.observeField("buttonSelected", "onSignIn")

    updateFields()
end sub

sub focusDefault()
    if m.top.needTOTP then
        m.totpButton.setFocus(true)
        return
    end if
    if m.username = "" then
        m.usernameButton.setFocus(true)
    else
        m.passwordButton.setFocus(true)
    end if
end sub

sub onUsernameChanged()
    m.username = strVal(m.top.username)
    updateFields()
end sub

sub onBusyChanged()
    updateFields()
end sub

sub onErrorChanged()
    updateFields()
end sub

sub onTOTPChanged()
    updateFields()
end sub

sub onUsername()
    editField("username")
end sub

sub onPassword()
    editField("password")
end sub

sub onTOTP()
    editField("totp")
end sub

sub onSignIn()
    if m.top.busy then return

    if m.username = "" or m.password = "" then
        m.top.errorText = "Escribe tu usuario y contraseña."
        focusDefault()
        return
    end if
    if m.top.needTOTP and m.totp = "" then
        m.top.errorText = "Escribe el código de verificación."
        m.totpButton.setFocus(true)
        return
    end if

    m.top.errorText = ""
    m.top.command = {
        type: "login"
        username: m.username
        password: m.password
        totp: m.totp
    }
end sub

sub editField(field as string)
    current = ""
    title = ""
    domain = "generic"
    secure = false
    maxLength = 64

    if field = "username" then
        current = m.username
        title = "Usuario"
    else if field = "password" then
        current = m.password
        title = "Contraseña"
        domain = "password"
        secure = true
    else if field = "totp" then
        current = m.totp
        title = "Código de verificación"
        domain = "numeric"
        maxLength = 6
    else
        return
    end if

    dialog = CreateObject("roSGNode", "StandardKeyboardDialog")
    if dialog = invalid then
        m.top.errorText = "No se pudo abrir el teclado."
        return
    end if

    dialog.title = title
    dialog.buttons = ["Aceptar", "Cancelar"]
    dialog.keyboardDomain = domain
    dialog.text = current

    m.editField = field
    m.dialog = dialog
    dialog.observeField("buttonSelected", "onDialogButton")
    dialog.observeField("wasClosed", "onDialogClosed")

    scene = m.top.getScene()
    if scene = invalid then return
    scene.dialog = dialog

    if dialog.textEditBox <> invalid then
        dialog.textEditBox.secureMode = secure
        dialog.textEditBox.maxTextLength = maxLength
    end if
end sub

sub onDialogButton()
    dialog = m.dialog
    if dialog = invalid then return

    if dialog.buttonSelected = 0 then
        text = strVal(dialog.text)
        if m.editField = "username" then
            m.username = text
            m.top.username = text
        else if m.editField = "password" then
            m.password = text
        else if m.editField = "totp" then
            m.totp = text
        end if
        updateFields()
    end if

    m.dialog = invalid
    dialog.close = true
    scene = m.top.getScene()
    if scene <> invalid then scene.dialog = invalid
    focusEditedField()
end sub

sub onDialogClosed()
    if m.dialog = invalid then return
    m.dialog = invalid
    scene = m.top.getScene()
    if scene <> invalid then scene.dialog = invalid
    focusEditedField()
end sub

sub focusEditedField()
    if m.editField = "username" then
        m.usernameButton.setFocus(true)
    else if m.editField = "password" then
        m.passwordButton.setFocus(true)
    else if m.editField = "totp" then
        m.totpButton.setFocus(true)
    end if
end sub

sub updateFields()
    m.usernameButton.text = "Usuario: " + displayValue(m.username)
    m.passwordButton.text = "Contraseña: " + mask(m.password)
    m.totpButton.text = "Código 2FA: " + displayValue(m.totp)

    m.totpButton.visible = m.top.needTOTP
    if m.top.busy then
        m.signInButton.text = "Entrando..."
    else
        m.signInButton.text = "Entrar"
    end if

    m.errorLabel.text = m.top.errorText
    m.errorLabel.visible = (m.top.errorText <> "")

    if m.top.needTOTP then
        m.signInButton.translation = [80, 476]
        m.errorLabel.translation = [80, 548]
    else
        m.signInButton.translation = [80, 414]
        m.errorLabel.translation = [80, 486]
    end if
end sub

function displayValue(value as string) as string
    if value = "" then return "elegir"
    return value
end function

function mask(value as string) as string
    if value = "" then return "elegir"
    out = ""
    for i = 1 to Len(value)
        out = out + "*"
    end for
    return out
end function

function strVal(value) as string
    if value = invalid then return ""
    if type(value) = "String" then return value
    return value.ToStr()
end function
