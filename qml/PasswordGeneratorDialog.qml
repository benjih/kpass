import QtQuick
import QtCore
import QtQuick.Controls as Controls
import QtQuick.Layouts
import org.kde.kirigami as Kirigami
import org.kde.kirigami.primitives as KirigamiPrimitives
import Tr

Controls.Dialog {
    id: dialog

    parent: Controls.Overlay.overlay
    anchors.centerIn: parent
    modal: true
    title: Tr.i18n("Generate Password")
    width: Math.min(parent ? parent.width - Kirigami.Units.gridUnit * 2 : Kirigami.Units.gridUnit * 24, Kirigami.Units.gridUnit * 24)
    standardButtons: Controls.Dialog.Ok | Controls.Dialog.Cancel

    property string generatedPassword: ""
    readonly property bool hasSelection: lowercaseSwitch.checked || uppercaseSwitch.checked || numbersSwitch.checked || symbolsSwitch.checked

    signal passwordGenerated(string password)

    Settings {
        id: generatorSettings
        category: "PasswordGenerator"
        property int length: 20
        property bool includeLowercase: true
        property bool includeUppercase: true
        property bool includeNumbers: true
        property bool includeSymbols: true
    }

    function updateAcceptButton() {
        var okBtn = standardButton(Controls.Dialog.Ok)
        if (okBtn) {
            okBtn.text = Tr.i18n("Use Password")
            okBtn.enabled = dialog.generatedPassword !== ""
        }
    }

    function regenerate() {
        if (!dialog.hasSelection) {
            dialog.generatedPassword = ""
        } else {
            dialog.generatedPassword = databaseManager.generatePassword(
                Math.round(lengthSlider.value),
                lowercaseSwitch.checked,
                uppercaseSwitch.checked,
                numbersSwitch.checked,
                symbolsSwitch.checked
            )
        }
        updateAcceptButton()
    }

    onOpened: {
        lengthSlider.value = Math.max(lengthSlider.from, Math.min(lengthSlider.to, generatorSettings.length))
        lowercaseSwitch.checked = generatorSettings.includeLowercase
        uppercaseSwitch.checked = generatorSettings.includeUppercase
        numbersSwitch.checked = generatorSettings.includeNumbers
        symbolsSwitch.checked = generatorSettings.includeSymbols
        regenerate()
    }

    onAccepted: {
        if (dialog.generatedPassword !== "") {
            dialog.passwordGenerated(dialog.generatedPassword)
        }
    }

    contentItem: ColumnLayout {
        spacing: Kirigami.Units.mediumSpacing

        RowLayout {
            Layout.fillWidth: true
            spacing: Kirigami.Units.smallSpacing

            Controls.TextField {
                id: previewField
                Layout.fillWidth: true
                text: dialog.generatedPassword
                readOnly: true
                font.family: "monospace"
                placeholderText: Tr.i18n("Select at least one character type")
            }

            Controls.ToolButton {
                icon.name: "view-refresh"
                enabled: dialog.hasSelection
                Controls.ToolTip.visible: hovered
                Controls.ToolTip.text: Tr.i18n("Regenerate")
                onClicked: dialog.regenerate()
            }
        }

        ColumnLayout {
            Layout.fillWidth: true
            spacing: Kirigami.Units.smallSpacing

            RowLayout {
                Layout.fillWidth: true

                Controls.Label {
                    text: Tr.i18n("Length")
                }

                Item {
                    Layout.fillWidth: true
                }

                Controls.Label {
                    text: Math.round(lengthSlider.value).toString()
                    font.bold: true
                }
            }

            Controls.Slider {
                id: lengthSlider
                Layout.fillWidth: true
                from: 4
                to: 64
                stepSize: 1
                snapMode: Controls.Slider.SnapAlways
                value: 20
                onMoved: {
                    generatorSettings.length = Math.round(value)
                    dialog.regenerate()
                }
            }
        }

        KirigamiPrimitives.Separator {
            Layout.fillWidth: true
        }

        ColumnLayout {
            Layout.fillWidth: true
            spacing: Kirigami.Units.smallSpacing

            RowLayout {
                Layout.fillWidth: true

                Controls.Label {
                    text: Tr.i18n("Lowercase (a–z)")
                    Layout.fillWidth: true
                }

                Controls.Switch {
                    id: lowercaseSwitch
                    checked: true
                    onToggled: {
                        generatorSettings.includeLowercase = checked
                        dialog.regenerate()
                    }
                }
            }

            RowLayout {
                Layout.fillWidth: true

                Controls.Label {
                    text: Tr.i18n("Uppercase (A–Z)")
                    Layout.fillWidth: true
                }

                Controls.Switch {
                    id: uppercaseSwitch
                    checked: true
                    onToggled: {
                        generatorSettings.includeUppercase = checked
                        dialog.regenerate()
                    }
                }
            }

            RowLayout {
                Layout.fillWidth: true

                Controls.Label {
                    text: Tr.i18n("Numbers (0–9)")
                    Layout.fillWidth: true
                }

                Controls.Switch {
                    id: numbersSwitch
                    checked: true
                    onToggled: {
                        generatorSettings.includeNumbers = checked
                        dialog.regenerate()
                    }
                }
            }

            RowLayout {
                Layout.fillWidth: true

                Controls.Label {
                    text: Tr.i18n("Symbols (!@#$…)")
                    Layout.fillWidth: true
                }

                Controls.Switch {
                    id: symbolsSwitch
                    checked: true
                    onToggled: {
                        generatorSettings.includeSymbols = checked
                        dialog.regenerate()
                    }
                }
            }
        }

        Controls.Label {
            visible: !dialog.hasSelection
            text: Tr.i18n("Select at least one character type")
            color: Kirigami.Theme.negativeTextColor
            font: Kirigami.Theme.smallFont
            Layout.fillWidth: true
        }
    }
}
