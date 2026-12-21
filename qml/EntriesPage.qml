import QtQuick
import QtQuick.Controls as Controls
import QtQuick.Layouts
import org.kde.kirigami as Kirigami
import org.kde.kirigami.primitives as KirigamiPrimitives
import Tr
import "Utils.js" as Utils

Kirigami.ScrollablePage {
    id: entriesPage

    property string databasePath
    property string currentGroup: ""
    property var entries: []
    property string hostFilter: ""
    property string sortOrder: "title-asc"
    property int selectedOriginalIndex: -1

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
            attachments: item.entry.attachments || [],
            hasTotp: !!item.entry.hasTotp,
            totpSecret: item.entry.totpSecret || ""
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
                var hostMatch = Utils.urlHostname(entry.url).toLowerCase().indexOf(q) !== -1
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

    onHostFilterChanged: {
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

        delegate: EntryRow {
            width: listView.width
            compactMode: entriesPage.compactMode
            isDarkTheme: entriesPage.isDarkTheme
            showSectionHeader: entriesPage.sortOrder === "group"
                && (index === 0 || entriesPage.filteredEntries[index - 1].groupName !== modelData.groupName)
            isLastInSection: entriesPage.sortOrder === "group"
                && index < entriesPage.filteredEntries.length - 1
                && entriesPage.filteredEntries[index + 1].groupName !== modelData.groupName
            isLastRow: index === entriesPage.filteredEntries.length - 1
            showGroupBadge: !entriesPage.compactMode
                && (entriesPage.currentGroup === "" || entriesPage.currentGroup === "All Entries")
                && entriesPage.sortOrder !== "group"
                && (modelData.entry["group"] || "") !== ""
            isSelected: (listView.activeFocus && ListView.isCurrentItem)
                || entriesPage.selectedOriginalIndex === modelData.originalIndex

            onActivated: {
                listView.currentIndex = index
                entriesPage.openEntryItem(modelData)
            }
            onCopyRequested: function(text, notification) {
                databaseManager.copyToClipboard(text)
                showPassiveNotification(notification)
            }
        }
    }
}
