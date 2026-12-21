import QtQuick
import QtQuick.Controls as Controls
import QtQuick.Layouts
import org.kde.kirigami as Kirigami
import org.kde.kirigami.primitives as KirigamiPrimitives
import Tr
import "Utils.js" as Utils

Column {
    id: rowRoot

    required property int index
    required property var modelData

    property bool compactMode: false
    property bool isDarkTheme: false
    property bool showSectionHeader: false
    property bool isLastInSection: false
    property bool isLastRow: false
    property bool showGroupBadge: false
    property bool isSelected: false

    signal activated()
    signal copyRequested(string text, string notification)

    Kirigami.ListSectionHeader {
        visible: rowRoot.showSectionHeader
        width: parent.width
        topPadding: rowRoot.index === 0 ? Kirigami.Units.smallSpacing : Kirigami.Units.largeSpacing
        label: rowRoot.modelData.groupName
        icon.name: "folder"
    }

    Controls.ItemDelegate {
        id: delegate

        readonly property var entry: rowRoot.modelData.entry
        readonly property string hostname: Utils.urlHostname(entry.url)
        readonly property bool hasHttpUrl: Utils.isHttpUrl(entry.url)
        readonly property bool hasAttachments: (entry.attachments || []).length > 0
        readonly property bool hasTotp: !!entry.hasTotp
        readonly property real hue: Utils.avatarHue(entry.title || hostname)
        readonly property int cardMargin: rowRoot.compactMode ? Kirigami.Units.smallSpacing : Kirigami.Units.largeSpacing
        readonly property int avatarSize: rowRoot.compactMode ? 32 : 36

        property string copiedField: ""

        Timer {
            id: copiedResetTimer
            interval: 1500
            onTriggered: delegate.copiedField = ""
        }

        width: rowRoot.width
        padding: 0
        leftPadding: 0
        rightPadding: 0
        topPadding: 0
        bottomPadding: 0
        leftInset: 0
        rightInset: 0
        topInset: 0
        bottomInset: 0
        hoverEnabled: true
        highlighted: rowRoot.isSelected
        background: Item {}

        onClicked: rowRoot.activated()

        contentItem: Item {
            implicitHeight: cardRect.implicitHeight + 2

            Rectangle {
                id: cardRect
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.leftMargin: delegate.cardMargin
                anchors.rightMargin: delegate.cardMargin
                anchors.verticalCenter: parent.verticalCenter
                implicitHeight: rowLayout.implicitHeight + Kirigami.Units.smallSpacing * 2 + 4
                radius: Kirigami.Units.cornerRadius * 1.5

                color: {
                    if (delegate.down) {
                        return Qt.rgba(Kirigami.Theme.highlightColor.r, Kirigami.Theme.highlightColor.g, Kirigami.Theme.highlightColor.b, 0.28)
                    }
                    if (rowRoot.isSelected) {
                        return Qt.rgba(Kirigami.Theme.highlightColor.r, Kirigami.Theme.highlightColor.g, Kirigami.Theme.highlightColor.b, 0.20)
                    }
                    if (delegate.hovered) {
                        return Qt.rgba(Kirigami.Theme.hoverColor.r, Kirigami.Theme.hoverColor.g, Kirigami.Theme.hoverColor.b, 0.12)
                    }
                    return "transparent"
                }

                border.width: rowRoot.isSelected ? 1 : 0
                border.color: Qt.rgba(Kirigami.Theme.highlightColor.r, Kirigami.Theme.highlightColor.g, Kirigami.Theme.highlightColor.b, 0.45)

                Behavior on color {
                    ColorAnimation { duration: 100 }
                }

                RowLayout {
                    id: rowLayout
                    anchors.fill: parent
                    anchors.leftMargin: rowRoot.compactMode ? Kirigami.Units.mediumSpacing : Kirigami.Units.largeSpacing
                    anchors.rightMargin: rowRoot.compactMode ? Kirigami.Units.smallSpacing : Kirigami.Units.mediumSpacing
                    anchors.topMargin: Kirigami.Units.smallSpacing + 2
                    anchors.bottomMargin: Kirigami.Units.smallSpacing + 2
                    spacing: rowRoot.compactMode ? Kirigami.Units.mediumSpacing : Kirigami.Units.largeSpacing

                    // Monogram avatar badge
                    Rectangle {
                        Layout.preferredWidth: delegate.avatarSize
                        Layout.preferredHeight: delegate.avatarSize
                        Layout.alignment: Qt.AlignVCenter
                        radius: rowRoot.compactMode ? 7 : 9

                        color: rowRoot.isDarkTheme
                            ? Qt.hsla(delegate.hue, 0.55, 0.50, 0.22)
                            : Qt.hsla(delegate.hue, 0.65, 0.55, 0.15)
                        border.width: 1
                        border.color: rowRoot.isDarkTheme
                            ? Qt.hsla(delegate.hue, 0.55, 0.58, 0.38)
                            : Qt.hsla(delegate.hue, 0.55, 0.45, 0.28)

                        Controls.Label {
                            anchors.centerIn: parent
                            text: Utils.entryInitials(delegate.entry.title)
                            font.pixelSize: rowRoot.compactMode ? 12 : 13
                            font.weight: Font.DemiBold
                            color: rowRoot.isDarkTheme
                                ? Qt.hsla(delegate.hue, 0.70, 0.78, 1.0)
                                : Qt.hsla(delegate.hue, 0.65, 0.32, 1.0)
                        }
                    }

                    // Title, badges, username, and hostname
                    ColumnLayout {
                        Layout.fillWidth: true
                        Layout.minimumWidth: 0
                        Layout.alignment: Qt.AlignVCenter
                        spacing: 2

                        RowLayout {
                            Layout.fillWidth: true
                            Layout.minimumWidth: 0
                            spacing: Kirigami.Units.smallSpacing

                            Controls.Label {
                                id: titleLabel
                                text: delegate.entry.title || Tr.i18n("Untitled")
                                elide: Text.ElideRight
                                font.weight: Font.DemiBold
                                color: Kirigami.Theme.textColor
                                Layout.fillWidth: true
                                Layout.minimumWidth: 0
                                Layout.maximumWidth: Math.ceil(Math.max(titleMetrics.advanceWidth, titleMetrics.tightBoundingRect.width)) + 2

                                TextMetrics {
                                    id: titleMetrics
                                    font: titleLabel.font
                                    text: titleLabel.text
                                }
                            }

                            // Group pill when viewing All Entries in wide layout
                            Rectangle {
                                visible: rowRoot.showGroupBadge
                                Layout.alignment: Qt.AlignVCenter
                                implicitWidth: groupLabel.implicitWidth + Kirigami.Units.smallSpacing * 2.5
                                implicitHeight: groupLabel.implicitHeight + 4
                                radius: height / 2
                                color: Qt.rgba(Kirigami.Theme.textColor.r, Kirigami.Theme.textColor.g, Kirigami.Theme.textColor.b, 0.08)

                                Controls.Label {
                                    id: groupLabel
                                    anchors.centerIn: parent
                                    text: delegate.entry["group"] || ""
                                    font: Kirigami.Theme.smallFont
                                    color: Kirigami.Theme.disabledTextColor
                                }
                            }

                            // Attachment indicator
                            KirigamiPrimitives.Icon {
                                visible: delegate.hasTotp
                                source: "chronometer"
                                Layout.preferredWidth: Kirigami.Units.iconSizes.small - 2
                                Layout.preferredHeight: Kirigami.Units.iconSizes.small - 2
                                Layout.alignment: Qt.AlignVCenter
                                opacity: 0.7
                            }

                            KirigamiPrimitives.Icon {
                                visible: delegate.hasAttachments
                                source: "mail-attachment"
                                Layout.preferredWidth: Kirigami.Units.iconSizes.small - 2
                                Layout.preferredHeight: Kirigami.Units.iconSizes.small - 2
                                Layout.alignment: Qt.AlignVCenter
                                opacity: 0.7
                            }

                            Item {
                                Layout.fillWidth: true
                                Layout.minimumWidth: 0
                            }
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            Layout.minimumWidth: 0
                            spacing: Kirigami.Units.smallSpacing

                            readonly property bool showHostname: delegate.hostname !== ""
                                && (!rowRoot.compactMode || (delegate.entry.username || "") === "")

                            Controls.Label {
                                id: usernameLabel
                                visible: (delegate.entry.username || "") !== ""
                                text: delegate.entry.username || ""
                                elide: Text.ElideRight
                                font: Kirigami.Theme.smallFont
                                color: Kirigami.Theme.disabledTextColor
                                Layout.fillWidth: true
                                Layout.minimumWidth: 0
                                Layout.maximumWidth: parent.showHostname
                                    ? Math.ceil(usernameMetrics.advanceWidth) + 2
                                    : Number.POSITIVE_INFINITY

                                TextMetrics {
                                    id: usernameMetrics
                                    font: usernameLabel.font
                                    text: usernameLabel.text
                                }
                            }

                            Controls.Label {
                                visible: (delegate.entry.username || "") !== "" && parent.showHostname
                                text: "·"
                                font: Kirigami.Theme.smallFont
                                color: Kirigami.Theme.disabledTextColor
                                opacity: 0.6
                            }

                            Controls.Label {
                                visible: parent.showHostname
                                text: delegate.hostname
                                elide: Text.ElideRight
                                font: Kirigami.Theme.smallFont
                                color: Kirigami.Theme.disabledTextColor
                                opacity: 0.8
                                Layout.fillWidth: true
                                Layout.minimumWidth: 0
                            }

                            Controls.Label {
                                visible: (delegate.entry.username || "") === "" && delegate.hostname === ""
                                textFormat: Text.StyledText
                                text: "<i>" + Tr.i18n("No username") + "</i>"
                                font: Kirigami.Theme.smallFont
                                color: Kirigami.Theme.disabledTextColor
                                opacity: 0.6
                                Layout.fillWidth: true
                                Layout.minimumWidth: 0
                            }
                        }
                    }

                    // Quick action buttons
                    RowLayout {
                        id: actionsRow
                        Layout.alignment: Qt.AlignVCenter
                        Layout.leftMargin: Kirigami.Units.smallSpacing
                        spacing: Kirigami.Units.smallSpacing
                        opacity: (delegate.hovered || rowRoot.isSelected || openUrlBtn.hovered || copyUserBtn.hovered || copyPassBtn.hovered || copyTotpBtn.hovered) ? 1.0 : 0.6

                        Behavior on opacity {
                            NumberAnimation { duration: 120 }
                        }

                        Controls.ToolButton {
                            id: openUrlBtn
                            visible: delegate.hasHttpUrl && !rowRoot.compactMode
                            icon.name: "globe"
                            display: Controls.AbstractButton.IconOnly
                            Controls.ToolTip.visible: hovered
                            Controls.ToolTip.text: Tr.i18n("Open %1", delegate.hostname || delegate.entry.url)
                            onClicked: Qt.openUrlExternally(delegate.entry.url)
                        }

                        Controls.ToolButton {
                            id: copyUserBtn
                            enabled: (delegate.entry.username || "") !== ""
                            icon.name: delegate.copiedField === "username" ? "dialog-ok-apply" : "user-identity"
                            icon.color: delegate.copiedField === "username" ? Kirigami.Theme.positiveTextColor : "transparent"
                            display: Controls.AbstractButton.IconOnly
                            Controls.ToolTip.visible: hovered
                            Controls.ToolTip.text: Tr.i18n("Copy Username")
                            onClicked: {
                                delegate.copiedField = "username"
                                copiedResetTimer.restart()
                                rowRoot.copyRequested(delegate.entry.username, Tr.i18n("Username copied"))
                            }
                        }

                        Controls.ToolButton {
                            id: copyPassBtn
                            enabled: (delegate.entry.password || "") !== ""
                            icon.name: delegate.copiedField === "password" ? "dialog-ok-apply" : "password-copy"
                            icon.color: delegate.copiedField === "password" ? Kirigami.Theme.positiveTextColor : "transparent"
                            display: Controls.AbstractButton.IconOnly
                            Controls.ToolTip.visible: hovered
                            Controls.ToolTip.text: Tr.i18n("Copy Password")
                            onClicked: {
                                delegate.copiedField = "password"
                                copiedResetTimer.restart()
                                rowRoot.copyRequested(delegate.entry.password, Tr.i18n("Password copied"))
                            }
                        }

                        Controls.ToolButton {
                            id: copyTotpBtn
                            visible: delegate.hasTotp
                            icon.name: delegate.copiedField === "totp" ? "dialog-ok-apply" : "chronometer"
                            icon.color: delegate.copiedField === "totp" ? Kirigami.Theme.positiveTextColor : "transparent"
                            display: Controls.AbstractButton.IconOnly
                            Controls.ToolTip.visible: hovered
                            Controls.ToolTip.text: Tr.i18n("Copy Authenticator Code")
                            onClicked: {
                                var result = databaseManager.totpCode(rowRoot.modelData.originalIndex)
                                if (!result || result.error || !result.code) {
                                    return
                                }
                                delegate.copiedField = "totp"
                                copiedResetTimer.restart()
                                rowRoot.copyRequested(result.code, Tr.i18n("Authenticator code copied"))
                            }
                        }
                    }
                }
            }

            // Subtle hairline divider between resting rows
            Rectangle {
                visible: !rowRoot.isSelected && !delegate.hovered
                    && !rowRoot.isLastInSection
                    && !rowRoot.isLastRow
                anchors.bottom: parent.bottom
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.leftMargin: delegate.cardMargin + (rowRoot.compactMode ? Kirigami.Units.mediumSpacing : Kirigami.Units.largeSpacing) + delegate.avatarSize + (rowRoot.compactMode ? Kirigami.Units.mediumSpacing : Kirigami.Units.largeSpacing)
                anchors.rightMargin: delegate.cardMargin + Kirigami.Units.mediumSpacing
                height: 1
                color: Kirigami.Theme.textColor
                opacity: 0.07
            }
        }
    }
}
