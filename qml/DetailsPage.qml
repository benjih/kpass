import QtQuick
import QtQuick.Controls as Controls
import QtQuick.Dialogs
import QtQuick.Layouts
import QtCore
import org.kde.kirigami as Kirigami
import org.kde.kirigami.layouts as KirigamiLayouts
import org.kde.kirigami.primitives as KirigamiPrimitives
import Tr
import "Utils.js" as Utils

Kirigami.ScrollablePage {
    id: detailsPage

    leftPadding: Kirigami.Units.gridUnit * 2
    rightPadding: Kirigami.Units.gridUnit * 2
    topPadding: Kirigami.Units.gridUnit * 2
    bottomPadding: Kirigami.Units.gridUnit * 2

    property int entryIndex: -1
    property string entryTitle
    property string entryUsername
    property string entryPassword
    property string entryUrl
    property string entryNotes
    property string entryIcon
    property var entryAttachments: []
    property bool entryHasTotp: false
    property string entryTotpSecret: ""
    property string totpCode: ""
    property int totpRemaining: 0
    property int totpPeriod: 30
    property bool isEditing: false

    function hasText(value) {
        return (value || "").trim() !== ""
    }

    function formatTotpCode(code) {
        if (!code) {
            return ""
        }
        if (code.length === 6) {
            return code.substring(0, 3) + " " + code.substring(3)
        }
        return code
    }

    function refreshTotp() {
        if (detailsPage.entryIndex < 0 || !detailsPage.entryHasTotp) {
            detailsPage.totpCode = ""
            detailsPage.totpRemaining = 0
            return
        }
        var result = databaseManager.totpCode(detailsPage.entryIndex)
        if (!result || result.error) {
            detailsPage.totpCode = ""
            detailsPage.totpRemaining = 0
            return
        }
        detailsPage.totpCode = result.code || ""
        detailsPage.totpRemaining = result.remaining || 0
        detailsPage.totpPeriod = result.period || 30
    }

    property string _pendingDownload: ""

    signal entryUpdated(int entryIdx, string newTitle, string newUsername, string newPassword, string newUrl, string newNotes, string newTotp)
    signal entryDeleted(int entryIdx)
    signal goBackRequested()

    title: entryTitle

    actions: [
        Kirigami.Action {
            text: detailsPage.isEditing ? Tr.i18n("Save") : Tr.i18n("Edit")
            icon.name: detailsPage.isEditing ? "document-save" : "edit-entry"
            displayHint: Kirigami.DisplayHint.KeepVisible
            onTriggered: {
                if (detailsPage.isEditing) {
                    detailsPage.entryUpdated(
                        detailsPage.entryIndex,
                        titleField.text,
                        usernameField.text,
                        passwordFieldInDetails.text,
                        urlField.text,
                        notesField.text,
                        totpSecretField.text
                    )
                    if (databaseManager.lastError !== "") {
                        showPassiveNotification(Tr.i18n("Error: %1", databaseManager.lastError))
                        return
                    }
                    detailsPage.entryTitle = titleField.text
                    detailsPage.entryUsername = usernameField.text
                    detailsPage.entryPassword = passwordFieldInDetails.text
                    detailsPage.entryUrl = urlField.text
                    detailsPage.entryNotes = notesField.text
                    detailsPage.entryTotpSecret = totpSecretField.text.trim()
                    detailsPage.entryHasTotp = detailsPage.entryTotpSecret !== ""
                    detailsPage.refreshTotp()
                    showPassiveNotification(Tr.i18n("Entry updated in memory"))
                }
                detailsPage.isEditing = !detailsPage.isEditing
            }
        },
        Kirigami.Action {
            text: Tr.i18n("Cancel")
            icon.name: "dialog-cancel"
            visible: detailsPage.isEditing
            onTriggered: {
                detailsPage.isEditing = false
                titleField.text = detailsPage.entryTitle
                usernameField.text = detailsPage.entryUsername
                passwordFieldInDetails.text = detailsPage.entryPassword
                urlField.text = detailsPage.entryUrl
                notesField.text = detailsPage.entryNotes
                totpSecretField.text = detailsPage.entryTotpSecret
            }
        },
        Kirigami.Action {
            text: Tr.i18n("Delete")
            icon.name: "edit-delete"
            onTriggered: deleteDialog.open()
        },
        Kirigami.Action {
            text: Tr.i18n("Back")
            icon.name: "go-previous"
            onTriggered: detailsPage.goBackRequested()
        }
    ]

    Controls.Dialog {
        id: deleteDialog
        parent: Controls.Overlay.overlay
        title: Tr.i18n("Delete Entry")
        modal: true
        width: Kirigami.Units.gridUnit * 24
        standardButtons: Controls.Dialog.Yes | Controls.Dialog.No

        contentItem: Controls.Label {
            text: Tr.i18n("Are you sure you want to delete '%1'?", detailsPage.entryTitle)
            wrapMode: Text.WordWrap
            width: parent.width
        }

        onAccepted: {
            detailsPage.entryDeleted(detailsPage.entryIndex)
        }
    }

    KirigamiLayouts.FormLayout {
        id: formLayout
        width: parent.width

        KirigamiPrimitives.Separator {
            KirigamiLayouts.FormData.isSection: true
            KirigamiLayouts.FormData.label: Tr.i18n("Credentials")
        }

        Controls.TextField {
            id: titleField
            KirigamiLayouts.FormData.label: Tr.i18n("Title:")
            text: entryTitle
            readOnly: !detailsPage.isEditing
            Layout.fillWidth: true
        }

        RowLayout {
            KirigamiLayouts.FormData.label: Tr.i18n("Username:")
            Layout.fillWidth: true
            spacing: Kirigami.Units.smallSpacing
            visible: detailsPage.isEditing || detailsPage.hasText(detailsPage.entryUsername)

            Controls.TextField {
                id: usernameField
                text: entryUsername
                readOnly: !detailsPage.isEditing
                Layout.fillWidth: true
            }

            Controls.ToolButton {
                icon.name: "edit-copy"
                visible: !detailsPage.isEditing
                enabled: usernameField.text !== ""
                Controls.ToolTip.visible: hovered
                Controls.ToolTip.text: Tr.i18n("Copy Username")
                onClicked: {
                    databaseManager.copyToClipboard(usernameField.text)
                    showPassiveNotification(Tr.i18n("Username copied"))
                }
            }
        }

        RowLayout {
            KirigamiLayouts.FormData.label: Tr.i18n("Password:")
            Layout.fillWidth: true
            spacing: Kirigami.Units.smallSpacing
            visible: detailsPage.isEditing || (detailsPage.entryPassword || "") !== ""

            Controls.TextField {
                id: passwordFieldInDetails
                text: entryPassword
                echoMode: TextInput.Password
                readOnly: !detailsPage.isEditing
                Layout.fillWidth: true
            }

            Controls.ToolButton {
                icon.name: "password-generate"
                visible: detailsPage.isEditing
                Controls.ToolTip.visible: hovered
                Controls.ToolTip.text: Tr.i18n("Generate Password")
                onClicked: passwordGeneratorDialog.open()
            }

            Controls.ToolButton {
                icon.name: "edit-copy"
                visible: !detailsPage.isEditing
                enabled: passwordFieldInDetails.text !== ""
                Controls.ToolTip.visible: hovered
                Controls.ToolTip.text: Tr.i18n("Copy Password")
                onClicked: {
                    databaseManager.copyToClipboard(passwordFieldInDetails.text)
                    showPassiveNotification(Tr.i18n("Password copied"))
                }
            }

            Controls.ToolButton {
                icon.name: passwordFieldInDetails.echoMode === TextInput.Password ? "password-show-on" : "password-hide-on"
                checkable: true
                Controls.ToolTip.visible: hovered
                Controls.ToolTip.text: checked ? Tr.i18n("Hide Password") : Tr.i18n("Show Password")
                onCheckedChanged: passwordFieldInDetails.echoMode = checked ? TextInput.Normal : TextInput.Password
            }
        }

        RowLayout {
            KirigamiLayouts.FormData.label: Tr.i18n("Authenticator:")
            Layout.fillWidth: true
            spacing: Kirigami.Units.smallSpacing
            visible: detailsPage.entryHasTotp && !detailsPage.isEditing

            Controls.Label {
                text: detailsPage.formatTotpCode(detailsPage.totpCode)
                font.family: "monospace"
                font.pixelSize: Kirigami.Units.gridUnit * 1.4
                font.weight: Font.DemiBold
                Layout.fillWidth: true
            }

            Controls.Label {
                text: Tr.i18n("%1 s", detailsPage.totpRemaining)
                color: detailsPage.totpRemaining <= 5 ? Kirigami.Theme.negativeTextColor : Kirigami.Theme.disabledTextColor
            }

            Controls.ToolButton {
                icon.name: "edit-copy"
                enabled: detailsPage.totpCode !== ""
                Controls.ToolTip.visible: hovered
                Controls.ToolTip.text: Tr.i18n("Copy Authenticator Code")
                onClicked: {
                    databaseManager.copyToClipboard(detailsPage.totpCode)
                    showPassiveNotification(Tr.i18n("Authenticator code copied"))
                }
            }
        }

        RowLayout {
            KirigamiLayouts.FormData.label: Tr.i18n("TOTP secret:")
            Layout.fillWidth: true
            spacing: Kirigami.Units.smallSpacing
            visible: detailsPage.isEditing

            Controls.TextField {
                id: totpSecretField
                text: entryTotpSecret
                placeholderText: Tr.i18n("Base32 secret or otpauth:// URI")
                echoMode: TextInput.Password
                Layout.fillWidth: true
            }

            Controls.ToolButton {
                icon.name: totpSecretField.echoMode === TextInput.Password ? "password-show-on" : "password-hide-on"
                checkable: true
                Controls.ToolTip.visible: hovered
                Controls.ToolTip.text: checked ? Tr.i18n("Hide Secret") : Tr.i18n("Show Secret")
                onCheckedChanged: totpSecretField.echoMode = checked ? TextInput.Normal : TextInput.Password
            }
        }

        RowLayout {
            KirigamiLayouts.FormData.label: Tr.i18n("URL:")
            Layout.fillWidth: true
            spacing: Kirigami.Units.smallSpacing
            visible: detailsPage.isEditing || detailsPage.hasText(detailsPage.entryUrl)

            Controls.TextField {
                id: urlField
                text: entryUrl
                placeholderText: "https://example.com"
                readOnly: !detailsPage.isEditing
                Layout.fillWidth: true
                Component.onCompleted: cursorPosition = 0
            }

            Controls.ToolButton {
                icon.name: "edit-copy"
                visible: urlField.text.trim() !== ""
                Controls.ToolTip.visible: hovered
                Controls.ToolTip.text: Tr.i18n("Copy URL")
                onClicked: {
                    databaseManager.copyToClipboard(urlField.text.trim())
                    showPassiveNotification(Tr.i18n("URL copied"))
                }
            }

            Controls.ToolButton {
                icon.name: "globe"
                visible: Utils.isHttpUrl(urlField.text)
                Controls.ToolTip.visible: hovered
                Controls.ToolTip.text: Tr.i18n("Open in Browser")
                onClicked: Qt.openUrlExternally(urlField.text.trim())
            }
        }

        KirigamiPrimitives.Separator {
            KirigamiLayouts.FormData.isSection: true
            KirigamiLayouts.FormData.label: Tr.i18n("Attachments")
            visible: detailsPage.isEditing || detailsPage.entryAttachments.length > 0
        }

        Repeater {
            model: detailsPage.entryAttachments
            delegate: RowLayout {
                KirigamiLayouts.FormData.label: modelData
                Layout.fillWidth: true
                spacing: Kirigami.Units.smallSpacing

                Item { Layout.fillWidth: true }

                Controls.ToolButton {
                    icon.name: "download"
                    visible: !detailsPage.isEditing
                    Controls.ToolTip.visible: hovered
                    Controls.ToolTip.text: Tr.i18n("Download Attachment")
                    onClicked: {
                        detailsPage._pendingDownload = modelData
                        saveAttachmentDialog.open()
                    }
                }

                Controls.ToolButton {
                    icon.name: "edit-delete"
                    visible: detailsPage.isEditing
                    Controls.ToolTip.visible: hovered
                    Controls.ToolTip.text: Tr.i18n("Remove Attachment")
                    onClicked: {
                        databaseManager.deleteAttachment(detailsPage.entryIndex, modelData)
                        showPassiveNotification(Tr.i18n("Attachment removed"))
                    }
                }
            }
        }

        Controls.Label {
            KirigamiLayouts.FormData.label: ""
            text: Tr.i18n("No attachments")
            visible: detailsPage.isEditing && detailsPage.entryAttachments.length === 0
            color: Kirigami.Theme.disabledTextColor
        }

        Controls.Button {
            KirigamiLayouts.FormData.label: ""
            Layout.fillWidth: true
            Layout.alignment: Qt.AlignHCenter
            visible: detailsPage.isEditing
            text: Tr.i18n("Add Attachment")
            icon.name: "mail-attachment"
            onClicked: addAttachmentDialog.open()
        }

        KirigamiPrimitives.Separator {
            KirigamiLayouts.FormData.isSection: true
            KirigamiLayouts.FormData.label: Tr.i18n("Additional Info")
            visible: detailsPage.isEditing || detailsPage.hasText(detailsPage.entryNotes)
        }

        Controls.TextArea {
            id: notesField
            KirigamiLayouts.FormData.label: Tr.i18n("Notes:")
            text: entryNotes
            placeholderText: Tr.i18n("Enter notes here...")
            readOnly: !detailsPage.isEditing
            visible: detailsPage.isEditing || detailsPage.hasText(detailsPage.entryNotes)
            Layout.fillWidth: true
            Layout.minimumHeight: Kirigami.Units.gridUnit * 10
        }

        Item {
            KirigamiLayouts.FormData.isSection: true
        }
    }

    Connections {
        target: databaseManager
        function onEntriesChanged() {
            var ents = databaseManager.entries
            if (detailsPage.entryIndex >= 0 && detailsPage.entryIndex < ents.length) {
                detailsPage.entryAttachments = ents[detailsPage.entryIndex].attachments || []
                detailsPage.entryHasTotp = !!ents[detailsPage.entryIndex].hasTotp
                detailsPage.entryTotpSecret = ents[detailsPage.entryIndex].totpSecret || ""
                if (!detailsPage.isEditing) {
                    totpSecretField.text = detailsPage.entryTotpSecret
                }
                detailsPage.refreshTotp()
            }
        }
    }

    Timer {
        interval: 1000
        running: detailsPage.visible && detailsPage.entryHasTotp && !detailsPage.isEditing
        repeat: true
        triggeredOnStart: true
        onTriggered: detailsPage.refreshTotp()
    }

    Component.onCompleted: detailsPage.refreshTotp()

    FileDialog {
        id: saveAttachmentDialog
        fileMode: FileDialog.SaveFile
        title: Tr.i18n("Save Attachment")
        currentFile: StandardPaths.writableLocation(StandardPaths.DownloadLocation) + "/" + detailsPage._pendingDownload
        onAccepted: {
            databaseManager.saveAttachment(detailsPage.entryIndex, detailsPage._pendingDownload, selectedFile)
            showPassiveNotification(Tr.i18n("Attachment saved"))
        }
    }

    FileDialog {
        id: addAttachmentDialog
        fileMode: FileDialog.OpenFile
        title: Tr.i18n("Add Attachment")
        onAccepted: {
            databaseManager.addAttachment(detailsPage.entryIndex, selectedFile)
            showPassiveNotification(Tr.i18n("Attachment added"))
        }
    }

    PasswordGeneratorDialog {
        id: passwordGeneratorDialog
        onPasswordGenerated: function(password) {
            passwordFieldInDetails.text = password
        }
    }
}
