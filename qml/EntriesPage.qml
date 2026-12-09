import QtQuick
import QtQuick.Controls as Controls
import QtQuick.Layouts
import org.kde.kirigami as Kirigami
import org.kde.kirigami.primitives as KirigamiPrimitives
import Tr

Kirigami.ScrollablePage {
    id: entriesPage

    property string databasePath
    property string currentGroup: ""
    property var entries: []
    property string hostFilter: ""
    property string sortOrder: "title-asc"
    property int selectedOriginalIndex: -1

    function urlHostname(urlStr) {
        if (!urlStr) {
            return ""
        }
        var s = urlStr.trim()
        if (s === "") {
            return ""
        }
        var withScheme = /^[a-zA-Z][a-zA-Z0-9+.-]*:\/\//.test(s) ? s : "https://" + s
        var match = withScheme.match(/^[a-zA-Z][a-zA-Z0-9+.-]*:\/\/(?:[^@\/?#]+@)?(\[[^\]]+\]|[^:\/?#]+)/)
        if (match && match[1]) {
            return match[1].replace(/^www\./i, "")
        }
        return ""
    }

    function isHttpUrl(urlStr) {
        if (!urlStr) {
            return false
        }
        var trimmed = urlStr.trim().toLowerCase()
        return trimmed.indexOf("http://") === 0 || trimmed.indexOf("https://") === 0
    }

    function entryInitials(title) {
        var cleaned = (title || "").trim()
        if (cleaned === "") {
            return "?"
        }
        var parts = cleaned.split(/[\s\-_./]+/).filter(function(p) { return p.length > 0 })
        if (parts.length >= 2) {
            return (parts[0].charAt(0) + parts[1].charAt(0)).toUpperCase()
        }
        return cleaned.charAt(0).toUpperCase()
    }

    function avatarHue(seed) {
        var str = (seed || "").toLowerCase()
        var hash = 5381
        for (var i = 0; i < str.length; ++i) {
            hash = ((hash << 5) + hash + str.charCodeAt(i)) & 0x7fffffff
        }
        // Curated hues evenly spaced around the wheel for pleasant contrast
        var hues = [0.58, 0.48, 0.39, 0.08, 0.96, 0.78, 0.65, 0.53, 0.03, 0.85]
        return hues[hash % hues.length]
    }

    function openEntryItem(item) {
        if (!item) {
            return
        }
        entriesPage.entrySelected(item.originalIndex, {
            title: item.entry.title,
            username: item.entry.username,
            password: item.entry.password,
            url: item.entry.url,
            notes: item.entry.notes,
            icon: "key-enter",
            attachments: item.entry.attachments || []
        })
    }

    signal entrySelected(int index, var entryData)
    signal addEntryRequested()
    signal saveDatabaseRequested()
    signal closeDatabaseRequested()

    title: currentGroup

    // Primary action stays in the toolbar; others overflow (like KF5 actions.main / contextualActions).
    actions: [
        Kirigami.Action {
            icon.name: "list-add"
            text: Tr.i18n("Add Entry")
            displayHint: Kirigami.DisplayHint.KeepVisible
            onTriggered: entriesPage.addEntryRequested()
        },
        Kirigami.Action {
            icon.name: "search"
            text: Tr.i18n("Search")
            onTriggered: {
                searchField.forceActiveFocus()
                searchField.selectAll()
            }
        },
        Kirigami.Action {
            icon.name: "document-save"
            text: Tr.i18n("Save Database")
            shortcut: StandardKey.Save
            onTriggered: entriesPage.saveDatabaseRequested()
        },
        Kirigami.Action {
            icon.name: "window-close"
            text: Tr.i18n("Close Database")
            onTriggered: entriesPage.closeDatabaseRequested()
        }
    ]

    property bool isDarkTheme: Kirigami.Theme.backgroundColor.hslLightness < 0.5
    readonly property bool compactMode: entriesPage.width < Kirigami.Units.gridUnit * 24

    property int groupTotalCount: {
        var count = 0
        var list = entriesPage.entries || []
        for (var i = 0; i < list.length; ++i) {
            var entry = list[i]
            if (currentGroup === "" || currentGroup === "All Entries" || entry["group"] === currentGroup) {
                count++
            }
        }
        return count
    }

    property var filteredEntries: {
        var list = entriesPage.entries || []
        var q = searchField.text.trim().toLowerCase()
        var result = []

        for (var i = 0; i < list.length; ++i) {
            var entry = list[i]
            var inGroup = currentGroup === "" || currentGroup === "All Entries" || entry["group"] === currentGroup
            if (!inGroup) {
                continue
            }
            if (q !== "") {
                var titleMatch = (entry.title || "").toLowerCase().indexOf(q) !== -1
                var userMatch = (entry.username || "").toLowerCase().indexOf(q) !== -1
                var hostMatch = urlHostname(entry.url).toLowerCase().indexOf(q) !== -1
                var groupMatch = (entry["group"] || "").toLowerCase().indexOf(q) !== -1
                if (!titleMatch && !userMatch && !hostMatch && !groupMatch) {
                    continue
                }
            }
            result.push({
                originalIndex: i,
                groupName: entry["group"] || Tr.i18n("Ungrouped"),
                entry: entry
            })
        }

        if (sortOrder === "title-asc") {
            result.sort(function(a, b) {
                return (a.entry.title || "").localeCompare(b.entry.title || "", undefined, { sensitivity: "base" })
            })
        } else if (sortOrder === "title-desc") {
            result.sort(function(a, b) {
                return (b.entry.title || "").localeCompare(a.entry.title || "", undefined, { sensitivity: "base" })
            })
        } else if (sortOrder === "group") {
            result.sort(function(a, b) {
                var gCmp = (a.entry["group"] || "").localeCompare(b.entry["group"] || "", undefined, { sensitivity: "base" })
                if (gCmp !== 0) {
                    return gCmp
                }
                return (a.entry.title || "").localeCompare(b.entry.title || "", undefined, { sensitivity: "base" })
            })
        }

        return result
    }

    property int visibleCount: filteredEntries.length

    Component.onCompleted: {
        if (hostFilter !== "") {
            searchField.text = hostFilter
        }
    }

    // Keyboard shortcuts for quick copy on the currently focused/highlighted entry
    Shortcut {
        sequences: [StandardKey.Copy]
        enabled: listView.activeFocus && listView.currentIndex >= 0 && listView.currentIndex < entriesPage.filteredEntries.length
        onActivated: {
            var item = entriesPage.filteredEntries[listView.currentIndex]
            if (item && item.entry.password) {
                databaseManager.copyToClipboard(item.entry.password)
                showPassiveNotification(Tr.i18n("Password copied"))
            }
        }
    }

    Shortcut {
        sequence: "Ctrl+Shift+C"
        enabled: listView.activeFocus && listView.currentIndex >= 0 && listView.currentIndex < entriesPage.filteredEntries.length
        onActivated: {
            var item = entriesPage.filteredEntries[listView.currentIndex]
            if (item && item.entry.username) {
                databaseManager.copyToClipboard(item.entry.username)
                showPassiveNotification(Tr.i18n("Username copied"))
            }
        }
    }

    header: ColumnLayout {
        spacing: 0

        RowLayout {
            Layout.fillWidth: true
            Layout.leftMargin: Kirigami.Units.largeSpacing
            Layout.rightMargin: Kirigami.Units.largeSpacing
            Layout.topMargin: Kirigami.Units.mediumSpacing
            Layout.bottomMargin: Kirigami.Units.mediumSpacing
            spacing: Kirigami.Units.smallSpacing

            Kirigami.SearchField {
                id: searchField
                Layout.fillWidth: true
                placeholderText: Tr.i18n("Search by title, username, or site...")

                Keys.onDownPressed: {
                    if (entriesPage.filteredEntries.length > 0) {
                        listView.forceActiveFocus()
                        if (listView.currentIndex < 0) {
                            listView.currentIndex = 0
                        }
                    }
                }
                Keys.onReturnPressed: {
                    if (entriesPage.filteredEntries.length > 0) {
                        var idx = listView.currentIndex >= 0 ? listView.currentIndex : 0
                        listView.currentIndex = idx
                        entriesPage.openEntryItem(entriesPage.filteredEntries[idx])
                    }
                }
                Keys.onEscapePressed: {
                    if (text !== "") {
                        text = ""
                    } else {
                        listView.forceActiveFocus()
                    }
                }
            }

            Controls.ToolButton {
                id: sortButton
                icon.name: entriesPage.sortOrder === "title-desc"
                    ? "view-sort-descending"
                    : (entriesPage.sortOrder === "title-asc" ? "view-sort-ascending" : "view-sort")
                display: Controls.AbstractButton.IconOnly
                Controls.ToolTip.visible: hovered
                Controls.ToolTip.text: Tr.i18n("Sort entries")
                onClicked: sortMenu.open()

                Controls.Menu {
                    id: sortMenu
                    y: sortButton.height

                    Controls.MenuItem {
                        text: Tr.i18n("Title (A–Z)")
                        checkable: true
                        checked: entriesPage.sortOrder === "title-asc"
                        onTriggered: entriesPage.sortOrder = "title-asc"
                    }
                    Controls.MenuItem {
                        text: Tr.i18n("Title (Z–A)")
                        checkable: true
                        checked: entriesPage.sortOrder === "title-desc"
                        onTriggered: entriesPage.sortOrder = "title-desc"
                    }
                    Controls.MenuItem {
                        text: Tr.i18n("Group")
                        checkable: true
                        checked: entriesPage.sortOrder === "group"
                        onTriggered: entriesPage.sortOrder = "group"
                    }
                    Controls.MenuItem {
                        text: Tr.i18n("Database Order")
                        checkable: true
                        checked: entriesPage.sortOrder === "default"
                        onTriggered: entriesPage.sortOrder = "default"
                    }
                }
            }
        }

        KirigamiPrimitives.Separator {
            Layout.fillWidth: true
        }
    }

    footer: ColumnLayout {
        spacing: 0
        visible: entriesPage.groupTotalCount > 0

        KirigamiPrimitives.Separator {
            Layout.fillWidth: true
        }

        RowLayout {
            Layout.fillWidth: true
            Layout.leftMargin: Kirigami.Units.largeSpacing
            Layout.rightMargin: Kirigami.Units.largeSpacing
            Layout.topMargin: Kirigami.Units.smallSpacing
            Layout.bottomMargin: Kirigami.Units.smallSpacing
            spacing: Kirigami.Units.largeSpacing

            Controls.Label {
                text: searchField.text.trim() !== ""
                    ? Tr.i18n("%1 of %2 entries", entriesPage.visibleCount, entriesPage.groupTotalCount)
                    : Tr.i18n("%1 entries", entriesPage.visibleCount)
                font: Kirigami.Theme.smallFont
                color: Kirigami.Theme.disabledTextColor
            }

            Item {
                Layout.fillWidth: true
            }

            Controls.Label {
                visible: entriesPage.width >= Kirigami.Units.gridUnit * 28
                text: Tr.i18n("↑↓ Navigate  ·  Enter Open  ·  Ctrl+C Copy Password")
                font: Kirigami.Theme.smallFont
                color: Kirigami.Theme.disabledTextColor
                opacity: 0.8
            }
        }
    }

    ListView {
        id: listView
        model: entriesPage.filteredEntries
        currentIndex: -1
        clip: true
        topMargin: Kirigami.Units.smallSpacing
        bottomMargin: Kirigami.Units.smallSpacing
        spacing: 2
        keyNavigationEnabled: true
        highlightMoveDuration: 120

        Keys.onReturnPressed: {
            if (currentIndex >= 0 && currentIndex < entriesPage.filteredEntries.length) {
                entriesPage.openEntryItem(entriesPage.filteredEntries[currentIndex])
            }
        }
        Keys.onEnterPressed: {
            if (currentIndex >= 0 && currentIndex < entriesPage.filteredEntries.length) {
                entriesPage.openEntryItem(entriesPage.filteredEntries[currentIndex])
            }
        }

        Kirigami.PlaceholderMessage {
            anchors.centerIn: parent
            width: Math.min(parent.width - Kirigami.Units.largeSpacing * 4, Kirigami.Units.gridUnit * 24)
            visible: entriesPage.filteredEntries.length === 0

            icon.name: entriesPage.entries.length === 0
                ? "key-enter"
                : (searchField.text.trim() !== "" ? "search" : "folder")

            text: entriesPage.entries.length === 0
                ? Tr.i18n("No entries yet")
                : (searchField.text.trim() !== "" ? Tr.i18n("No matching entries") : Tr.i18n("No entries in this group"))

            explanation: entriesPage.entries.length === 0
                ? Tr.i18n("Add your first password entry to get started.")
                : (searchField.text.trim() !== "" ? Tr.i18n("Try a different search term or switch groups.") : "")

            helpfulAction: Kirigami.Action {
                icon.name: searchField.text.trim() !== "" ? "edit-clear" : "list-add"
                text: searchField.text.trim() !== "" ? Tr.i18n("Clear Search") : Tr.i18n("Add Entry")
                onTriggered: {
                    if (searchField.text.trim() !== "") {
                        searchField.text = ""
                        searchField.forceActiveFocus()
                    } else {
                        entriesPage.addEntryRequested()
                    }
                }
            }
        }

        delegate: Column {
            id: rowRoot

            required property int index
            required property var modelData

            readonly property bool showSectionHeader: entriesPage.sortOrder === "group"
                && (index === 0 || entriesPage.filteredEntries[index - 1].groupName !== modelData.groupName)
            readonly property bool isLastInSection: entriesPage.sortOrder === "group"
                && index < entriesPage.filteredEntries.length - 1
                && entriesPage.filteredEntries[index + 1].groupName !== modelData.groupName

            width: listView.width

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
                readonly property int originalIndex: rowRoot.modelData.originalIndex
                readonly property string hostname: entriesPage.urlHostname(entry.url)
                readonly property bool hasHttpUrl: entriesPage.isHttpUrl(entry.url)
                readonly property bool hasAttachments: (entry.attachments || []).length > 0
                readonly property bool showGroupBadge: !entriesPage.compactMode
                    && (entriesPage.currentGroup === "" || entriesPage.currentGroup === "All Entries")
                    && entriesPage.sortOrder !== "group"
                    && (entry["group"] || "") !== ""
                readonly property bool isSelected: (listView.activeFocus && rowRoot.ListView.isCurrentItem)
                    || entriesPage.selectedOriginalIndex === originalIndex
                readonly property real hue: entriesPage.avatarHue(entry.title || hostname)
                readonly property int cardMargin: entriesPage.compactMode ? Kirigami.Units.smallSpacing : Kirigami.Units.largeSpacing
                readonly property int avatarSize: entriesPage.compactMode ? 32 : 36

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
                highlighted: isSelected
                background: Item {}

                onClicked: {
                    listView.currentIndex = rowRoot.index
                    entriesPage.openEntryItem(rowRoot.modelData)
                }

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
                            if (delegate.isSelected) {
                                return Qt.rgba(Kirigami.Theme.highlightColor.r, Kirigami.Theme.highlightColor.g, Kirigami.Theme.highlightColor.b, 0.20)
                            }
                            if (delegate.hovered) {
                                return Qt.rgba(Kirigami.Theme.hoverColor.r, Kirigami.Theme.hoverColor.g, Kirigami.Theme.hoverColor.b, 0.12)
                            }
                            return "transparent"
                        }

                        border.width: delegate.isSelected ? 1 : 0
                        border.color: Qt.rgba(Kirigami.Theme.highlightColor.r, Kirigami.Theme.highlightColor.g, Kirigami.Theme.highlightColor.b, 0.45)

                        Behavior on color {
                            ColorAnimation { duration: 100 }
                        }

                        RowLayout {
                            id: rowLayout
                            anchors.fill: parent
                            anchors.leftMargin: entriesPage.compactMode ? Kirigami.Units.mediumSpacing : Kirigami.Units.largeSpacing
                            anchors.rightMargin: entriesPage.compactMode ? Kirigami.Units.smallSpacing : Kirigami.Units.mediumSpacing
                            anchors.topMargin: Kirigami.Units.smallSpacing + 2
                            anchors.bottomMargin: Kirigami.Units.smallSpacing + 2
                            spacing: entriesPage.compactMode ? Kirigami.Units.mediumSpacing : Kirigami.Units.largeSpacing

                            // Monogram avatar badge
                            Rectangle {
                                Layout.preferredWidth: delegate.avatarSize
                                Layout.preferredHeight: delegate.avatarSize
                                Layout.alignment: Qt.AlignVCenter
                                radius: entriesPage.compactMode ? 7 : 9

                                color: entriesPage.isDarkTheme
                                    ? Qt.hsla(delegate.hue, 0.55, 0.50, 0.22)
                                    : Qt.hsla(delegate.hue, 0.65, 0.55, 0.15)
                                border.width: 1
                                border.color: entriesPage.isDarkTheme
                                    ? Qt.hsla(delegate.hue, 0.55, 0.58, 0.38)
                                    : Qt.hsla(delegate.hue, 0.55, 0.45, 0.28)

                                Controls.Label {
                                    anchors.centerIn: parent
                                    text: entriesPage.entryInitials(delegate.entry.title)
                                    font.pixelSize: entriesPage.compactMode ? 12 : 13
                                    font.weight: Font.DemiBold
                                    color: entriesPage.isDarkTheme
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
                                        visible: delegate.showGroupBadge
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
                                        && (!entriesPage.compactMode || (delegate.entry.username || "") === "")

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
                                opacity: (delegate.hovered || delegate.isSelected || openUrlBtn.hovered || copyUserBtn.hovered || copyPassBtn.hovered) ? 1.0 : 0.6

                                Behavior on opacity {
                                    NumberAnimation { duration: 120 }
                                }

                                Controls.ToolButton {
                                    id: openUrlBtn
                                    visible: delegate.hasHttpUrl && !entriesPage.compactMode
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
                                        databaseManager.copyToClipboard(delegate.entry.username)
                                        delegate.copiedField = "username"
                                        copiedResetTimer.restart()
                                        showPassiveNotification(Tr.i18n("Username copied"))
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
                                        databaseManager.copyToClipboard(delegate.entry.password)
                                        delegate.copiedField = "password"
                                        copiedResetTimer.restart()
                                        showPassiveNotification(Tr.i18n("Password copied"))
                                    }
                                }
                            }
                        }
                    }

                    // Subtle hairline divider between resting rows
                    Rectangle {
                        visible: !delegate.isSelected && !delegate.hovered
                            && !rowRoot.isLastInSection
                            && rowRoot.index < entriesPage.filteredEntries.length - 1
                        anchors.bottom: parent.bottom
                        anchors.left: parent.left
                        anchors.right: parent.right
                        anchors.leftMargin: delegate.cardMargin + (entriesPage.compactMode ? Kirigami.Units.mediumSpacing : Kirigami.Units.largeSpacing) + delegate.avatarSize + (entriesPage.compactMode ? Kirigami.Units.mediumSpacing : Kirigami.Units.largeSpacing)
                        anchors.rightMargin: delegate.cardMargin + Kirigami.Units.mediumSpacing
                        height: 1
                        color: Kirigami.Theme.textColor
                        opacity: 0.07
                    }
                }
            }
        }
    }
}
