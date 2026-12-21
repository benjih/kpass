import QtQuick
import QtQuick.Controls as Controls
import QtQuick.Layouts
import org.kde.kirigami as Kirigami
import org.kde.kirigami.layouts as KirigamiLayouts
import org.kde.kirigami.primitives as KirigamiPrimitives
import Tr

Kirigami.ScrollablePage {
    id: addEntryPage

    leftPadding: Kirigami.Units.gridUnit * 2
    rightPadding: Kirigami.Units.gridUnit * 2
    topPadding: Kirigami.Units.gridUnit * 2
    bottomPadding: Kirigami.Units.gridUnit * 2

    property var groups: []
    property string initialGroup: ""

    signal entryCreated(string group, string title, string username, string password, string url, string notes, string totp)
    signal cancelRequested()

    title: Tr.i18n("New Entry")

    Component.onCompleted: {
        titleField.forceActiveFocus()
    }

    actions: [
        Kirigami.Action {
            text: Tr.i18n("Save")
            icon.name: "document-save"
            displayHint: Kirigami.DisplayHint.KeepVisible
            enabled: titleField.text.trim().length > 0
            onTriggered: {
                var selectedGroup = (addEntryPage.groups.length > 0 && groupCombo.currentIndex >= 0)
                    ? addEntryPage.groups[groupCombo.currentIndex]
                    : ""
                addEntryPage.entryCreated(
                    selectedGroup,
                    titleField.text.trim(),
                    usernameField.text,
                    passwordField.text,
                    urlField.text,
                    notesField.text,
                    totpField.text
                )
            }
        },
        Kirigami.Action {
            text: Tr.i18n("Cancel")
            icon.name: "dialog-cancel"
            displayHint: Kirigami.DisplayHint.KeepVisible
            onTriggered: addEntryPage.cancelRequested()
        }
    ]

    KirigamiLayouts.FormLayout {
        id: formLayout
        width: parent.width

        KirigamiPrimitives.Separator {
            KirigamiLayouts.FormData.isSection: true
            KirigamiLayouts.FormData.label: Tr.i18n("Credentials")
        }

        Controls.ComboBox {
            id: groupCombo
            KirigamiLayouts.FormData.label: Tr.i18n("Group:")
            model: addEntryPage.groups
            visible: addEntryPage.groups.length > 0
            Layout.fillWidth: true
            Component.onCompleted: {
                var idx = addEntryPage.groups.indexOf(addEntryPage.initialGroup)
                if (idx >= 0) {
                    currentIndex = idx
                }
            }
        }

        Controls.TextField {
            id: titleField
            KirigamiLayouts.FormData.label: Tr.i18n("Title:")
            placeholderText: Tr.i18n("Entry title")
            Layout.fillWidth: true
        }

        Controls.TextField {
            id: usernameField
            KirigamiLayouts.FormData.label: Tr.i18n("Username:")
            Layout.fillWidth: true
        }

        RowLayout {
            KirigamiLayouts.FormData.label: Tr.i18n("Password:")
            Layout.fillWidth: true
            spacing: Kirigami.Units.smallSpacing

            Controls.TextField {
                id: passwordField
                echoMode: TextInput.Password
                Layout.fillWidth: true
            }

            Controls.ToolButton {
                icon.name: "password-generate"
                Controls.ToolTip.visible: hovered
                Controls.ToolTip.text: Tr.i18n("Generate Password")
                onClicked: passwordGeneratorDialog.open()
            }

            Controls.ToolButton {
                icon.name: passwordField.echoMode === TextInput.Password ? "password-show-on" : "password-hide-on"
                checkable: true
                Controls.ToolTip.visible: hovered
                Controls.ToolTip.text: checked ? Tr.i18n("Hide Password") : Tr.i18n("Show Password")
                onCheckedChanged: passwordField.echoMode = checked ? TextInput.Normal : TextInput.Password
            }
        }

        RowLayout {
            KirigamiLayouts.FormData.label: Tr.i18n("TOTP secret:")
            Layout.fillWidth: true
            spacing: Kirigami.Units.smallSpacing

            Controls.TextField {
                id: totpField
                placeholderText: Tr.i18n("Base32 secret or otpauth:// URI")
                echoMode: TextInput.Password
                Layout.fillWidth: true
            }

            Controls.ToolButton {
                icon.name: totpField.echoMode === TextInput.Password ? "password-show-on" : "password-hide-on"
                checkable: true
                Controls.ToolTip.visible: hovered
                Controls.ToolTip.text: checked ? Tr.i18n("Hide Secret") : Tr.i18n("Show Secret")
                onCheckedChanged: totpField.echoMode = checked ? TextInput.Normal : TextInput.Password
            }
        }

        Controls.TextField {
            id: urlField
            KirigamiLayouts.FormData.label: Tr.i18n("URL:")
            placeholderText: "https://example.com"
            Layout.fillWidth: true
        }

        KirigamiPrimitives.Separator {
            KirigamiLayouts.FormData.isSection: true
            KirigamiLayouts.FormData.label: Tr.i18n("Additional Info")
        }

        Controls.TextArea {
            id: notesField
            KirigamiLayouts.FormData.label: Tr.i18n("Notes:")
            placeholderText: Tr.i18n("Enter notes here...")
            Layout.fillWidth: true
            Layout.minimumHeight: Kirigami.Units.gridUnit * 10
        }

        Item {
            KirigamiLayouts.FormData.isSection: true
        }
    }

    PasswordGeneratorDialog {
        id: passwordGeneratorDialog
        onPasswordGenerated: function(password) {
            passwordField.text = password
        }
    }
}
