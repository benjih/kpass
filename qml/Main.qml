import QtQuick
import QtQuick.Window
import QtQuick.Controls as Controls
import QtQuick.Layouts
import org.kde.kirigami as Kirigami
import QtCore
import Tr

Kirigami.ApplicationWindow {
    id: root

    title: Tr.i18n("KPass")

    width: 900
    height: 600

    property string currentGroup: ""
    property bool databaseOpen: false
    property int activeEntryIndex: -1
    // Host to filter entries by, from a kpass://fill link or the browser extension.
    property string fillHost: initialFillHost

    Settings {
        id: settings
        category: "General"
        property string recentFiles: "[]"
    }

    property var parsedRecentFiles: {
        try { return JSON.parse(settings.recentFiles) } catch(e) { return [] }
    }

    function addRecentFile(url) {
        var files = parsedRecentFiles.slice()
        var index = files.indexOf(url)
        if (index !== -1) {
            files.splice(index, 1)
        }
        files.unshift(url)
        if (files.length > 5) {
            files.pop()
        }
        settings.recentFiles = JSON.stringify(files)
    }

    function bringToFront() {
        if (root.visibility === Window.Minimized || !root.visible) {
            root.showNormal()
        }
        root.raise()
        root.requestActivate()
    }

    // Requests from the command-line tool and browser extension (agent socket).
    Connections {
        target: databaseManager
        function onApprovalRequested(id, request) {
            approvalDialog.ask(id, request)
            root.bringToFront()
        }
        function onApprovalCancelled(id) {
            if (approvalDialog.requestId === id) {
                approvalDialog.requestId = -1
                approvalDialog.close()
            }
        }
        function onShowRequested(host) {
            if (host !== "") {
                // Reassign so the entries page reacts even if the host repeats.
                root.fillHost = ""
                root.fillHost = host
            }
            root.bringToFront()
        }
    }

    ApprovalDialog {
        id: approvalDialog
        parent: root.overlay
        onAnswered: function(id, allow, remember) {
            databaseManager.respondApproval(id, allow, remember)
        }
    }

    globalDrawer: drawer

    Kirigami.GlobalDrawer {
        id: drawer
        enabled: databaseOpen
        handleVisible: databaseOpen
        title: Tr.i18n("Filter")
        titleIcon: "view-filter"
        handleClosedIcon.name: "view-filter"
        handleOpenIcon.name: "view-filter"
        isMenu: false

        property var actionObjects: []

        function clearActions() {
            for (var j = 0; j < actionObjects.length; ++j) {
                actionObjects[j].destroy()
            }
            actionObjects = []
            drawer.actions = []
        }

        function updateActions() {
            for (var j = 0; j < actionObjects.length; ++j) {
                actionObjects[j].destroy()
            }
            actionObjects = []

            var counts = {}
            var allEntries = databaseManager.entries || []
            for (var e = 0; e < allEntries.length; ++e) {
                var g = allEntries[e]["group"] || ""
                counts[g] = (counts[g] || 0) + 1
            }

            var newActions = []

            var allAction = actionComponent.createObject(drawer, {
                "text": Tr.i18n("All Entries (%1)", allEntries.length),
                "groupName": "All Entries",
                "actionIcon": "view-list-text"
            })
            newActions.push(allAction)
            actionObjects.push(allAction)

            for (var i = 0; i < databaseManager.groups.length; ++i) {
                var groupName = databaseManager.groups[i]
                var groupCount = counts[groupName] || 0
                var action = actionComponent.createObject(drawer, {
                    "text": Tr.i18n("%1 (%2)", groupName, groupCount),
                    "groupName": groupName,
                    "actionIcon": "folder"
                })
                newActions.push(action)
                actionObjects.push(action)
            }
            drawer.actions = newActions

            if (root.currentGroup === "") {
                root.currentGroup = "All Entries"
            }
        }

        Connections {
            target: root
            function onDatabaseOpenChanged() {
                if (root.databaseOpen) {
                    drawer.updateActions()
                } else {
                    drawer.clearActions()
                }
            }
        }

        Connections {
            target: databaseManager
            function onGroupsChanged() {
                if (root.databaseOpen) {
                    drawer.updateActions()
                }
            }
            function onEntriesChanged() {
                if (root.databaseOpen) {
                    drawer.updateActions()
                }
            }
        }
    }

    Component {
        id: actionComponent
        Kirigami.Action {
            property string groupName
            property string actionIcon: "folder"
            text: groupName
            icon.name: actionIcon
            checkable: true
            checked: root.currentGroup === groupName
            onTriggered: root.currentGroup = groupName
        }
    }

    pageStack.defaultColumnWidth: Kirigami.Units.gridUnit * 24

    pageStack.initialPage: splashPageComponent.createObject(pageStack, {
        initialFilePath: initialFilePath
    })

    Component {
        id: splashPageComponent
        SplashPage {
            recentFiles: root.parsedRecentFiles

            onDatabaseUnlocked: function(url, password) {
                if (databaseManager.openDatabase(url, password)) {
                    root.addRecentFile(url)
                    root.databaseOpen = true
                    pageStack.replace(entriesPageComponent.createObject(pageStack, { databasePath: url }))
                } else {
                    var error = databaseManager.lastError
                    if (error === "") {
                        error = Tr.i18n("Failed to open database. Please check your password.")
                    }
                    showPassiveNotification(Tr.i18n("Error: %1", error))
                }
            }
        }
    }

    Component {
        id: entriesPageComponent
        EntriesPage {
            currentGroup: root.currentGroup
            entries: databaseManager.entries
            hostFilter: root.fillHost
            selectedOriginalIndex: pageStack.depth > 1 ? root.activeEntryIndex : -1

            onEntrySelected: function(index, entryData) {
                while (pageStack.depth > 1) {
                    pageStack.pop()
                }
                root.activeEntryIndex = index
                pageStack.push(detailsPageComponent.createObject(pageStack, {
                    entryIndex: index,
                    entryTitle: entryData.title,
                    entryUsername: entryData.username,
                    entryPassword: entryData.password,
                    entryUrl: entryData.url,
                    entryNotes: entryData.notes,
                    entryIcon: entryData.icon,
                    entryAttachments: entryData.attachments || [],
                    entryHasTotp: !!entryData.hasTotp,
                    entryTotpSecret: entryData.totpSecret || ""
                }))
            }

            onAddEntryRequested: {
                while (pageStack.depth > 1) {
                    pageStack.pop()
                }
                root.activeEntryIndex = -1
                pageStack.push(addEntryPageComponent.createObject(pageStack, {
                    groups: databaseManager.groups,
                    initialGroup: root.currentGroup
                }))
            }

            onSaveDatabaseRequested: {
                databaseManager.saveDatabase()
                if (databaseManager.lastError !== "") {
                    showPassiveNotification(Tr.i18n("Error saving: %1", databaseManager.lastError))
                } else {
                    showPassiveNotification(Tr.i18n("Database saved"))
                }
            }

            onCloseDatabaseRequested: {
                databaseManager.closeDatabase()
                root.currentGroup = ""
                root.activeEntryIndex = -1
                root.databaseOpen = false
                pageStack.replace(splashPageComponent.createObject(pageStack))
                showPassiveNotification(Tr.i18n("Database closed"))
            }
        }
    }

    Component {
        id: detailsPageComponent
        DetailsPage {
            onEntryUpdated: function(index, title, username, password, url, notes, totp) {
                databaseManager.updateEntry(index, title, username, password, url, notes, totp)
            }

            onEntryDeleted: function(index) {
                databaseManager.deleteEntry(index)
                root.activeEntryIndex = -1
                pageStack.pop()
                showPassiveNotification(Tr.i18n("Entry deleted"))
            }

            onGoBackRequested: {
                root.activeEntryIndex = -1
                pageStack.pop()
            }
        }
    }

    Component {
        id: addEntryPageComponent
        AddEntryPage {
            onEntryCreated: function(group, title, username, password, url, notes, totp) {
                if (databaseManager.addEntry(group, title, username, password, url, notes, totp)) {
                    pageStack.pop()
                    showPassiveNotification(Tr.i18n("Entry added in memory"))
                } else {
                    var error = databaseManager.lastError
                    if (error === "") {
                        error = Tr.i18n("Failed to add entry")
                    }
                    showPassiveNotification(Tr.i18n("Error: %1", error))
                }
            }

            onCancelRequested: {
                pageStack.pop()
            }
        }
    }
}
