import QtQuick
import QtQuick.Controls as Controls
import QtQuick.Layouts
import org.kde.kirigami as Kirigami
import Tr

// Asks the user to allow a request from the command-line tool or browser
// extension. Closing the dialog any way other than "Allow" denies it.
Controls.Dialog {
    id: dialog

    property int requestId: -1
    property string promptTitle: ""
    property var lines: []
    property string rememberLabel: ""

    signal answered(int id, bool allow, bool remember)

    function ask(id, request) {
        // The agent sends one request at a time; deny anything left over.
        finish(false)
        requestId = id
        promptTitle = request.title || ""
        lines = request.lines || []
        rememberLabel = request.rememberLabel || ""
        rememberBox.checked = false
        open()
        denyButton.forceActiveFocus()
    }

    function finish(allow) {
        if (requestId < 0) {
            return
        }
        const id = requestId
        requestId = -1
        answered(id, allow, allow && rememberBox.checked)
        close()
    }

    title: Tr.i18n("Allow Access?")
    anchors.centerIn: parent
    modal: true
    closePolicy: Controls.Popup.CloseOnEscape
    width: Math.min(Kirigami.Units.gridUnit * 26, parent ? parent.width - Kirigami.Units.gridUnit * 2 : Kirigami.Units.gridUnit * 26)

    onClosed: finish(false)

    contentItem: ColumnLayout {
        spacing: Kirigami.Units.largeSpacing

        Kirigami.Heading {
            Layout.fillWidth: true
            level: 3
            wrapMode: Text.WordWrap
            text: dialog.promptTitle
        }

        ColumnLayout {
            Layout.fillWidth: true
            spacing: Kirigami.Units.smallSpacing

            Repeater {
                model: dialog.lines
                delegate: Controls.Label {
                    Layout.fillWidth: true
                    text: modelData
                    font.family: "monospace"
                    elide: Text.ElideMiddle
                }
            }
        }

        Controls.CheckBox {
            id: rememberBox
            Layout.fillWidth: true
            visible: dialog.rememberLabel !== ""
            text: dialog.rememberLabel
        }
    }

    footer: Controls.DialogButtonBox {
        Controls.Button {
            id: denyButton
            text: Tr.i18n("Deny")
            icon.name: "dialog-cancel"
            onClicked: dialog.finish(false)
        }
        Controls.Button {
            text: Tr.i18n("Allow")
            icon.name: "dialog-ok-apply"
            onClicked: dialog.finish(true)
        }
    }
}
