#include "databasemanager.h"

#include <QFile>
#include <QFileInfo>
#include <QJsonArray>
#include <QJsonDocument>
#include <QJsonObject>
#include <QUrl>

extern "C" {
int goOpenDatabase(const char *path, const char *password);
void goCloseDatabase();
char *goGetEntriesJSON();
char *goGetGroupsJSON();
char *goGetLastError();
int goAddEntry(const char *group, const char *title, const char *username, const char *password,
               const char *url, const char *notes, const char *totp);
int goDeleteEntry(int index);
int goUpdateEntry(int index, const char *title, const char *username, const char *password,
                  const char *url, const char *notes, const char *totp);
char *goTotpCodeJSON(int index);
int goSaveDatabase();
void goFreeString(char *s);
void goCopyToClipboard(const char *text);
char *goGetAttachmentData(int index, const char *filename, int *outLen);
int goAddAttachment(int index, const char *filename, const char *data, int dataLen);
int goDeleteAttachment(int index, const char *filename);
char *goGeneratePassword(int length, int lowercase, int uppercase, int numbers, int symbols);
char *goCliToolStatusJSON();
char *goSetCliToolEnabled(int enabled);
void goRespondApproval(int id, int allow, int remember);
}

// The single DatabaseManager instance, used to deliver agent requests (which
// arrive on Go goroutines) to QML on the Qt thread.
static DatabaseManager *g_instance = nullptr;

// takeJsonObject parses a JSON object returned by Go into a QVariantMap and
// frees the C string.
static QVariantMap takeJsonObject(char *json)
{
    if (!json) {
        return {};
    }
    const QJsonDocument doc = QJsonDocument::fromJson(QByteArray(json));
    goFreeString(json);
    return doc.object().toVariantMap();
}

// parseEntriesJson deserialises the JSON produced by goGetEntriesJSON() into a
// QVariantList of QVariantMaps. It takes ownership of json and frees it via
// goFreeString immediately after parsing, before any early return.
static QVariantList parseEntriesJson(const char *json)
{
    QVariantList out;
    if (!json || !*json) {
        return out;
    }
    const QJsonDocument doc = QJsonDocument::fromJson(QByteArray(json));
    goFreeString(const_cast<char *>(json));
    if (!doc.isArray()) {
        return out;
    }
    const QJsonArray arr = doc.array();
    for (const QJsonValue &val : arr) {
        const QJsonObject obj = val.toObject();
        QVariantMap map;
        map.insert(QStringLiteral("group"), obj.value(QStringLiteral("group")).toString());
        map.insert(QStringLiteral("title"), obj.value(QStringLiteral("title")).toString());
        map.insert(QStringLiteral("username"), obj.value(QStringLiteral("username")).toString());
        map.insert(QStringLiteral("uuid"), obj.value(QStringLiteral("uuid")).toString());
        map.insert(QStringLiteral("password"), obj.value(QStringLiteral("password")).toString());
        map.insert(QStringLiteral("url"), obj.value(QStringLiteral("url")).toString());
        map.insert(QStringLiteral("notes"), obj.value(QStringLiteral("notes")).toString());
        map.insert(QStringLiteral("hasTotp"), obj.value(QStringLiteral("hasTotp")).toBool());
        map.insert(QStringLiteral("totpSecret"), obj.value(QStringLiteral("totpSecret")).toString());
        QStringList attachments;
        const QJsonArray atArr = obj.value(QStringLiteral("attachments")).toArray();
        for (const QJsonValue &at : atArr) {
            attachments.append(at.toString());
        }
        map.insert(QStringLiteral("attachments"), attachments);
        out.append(map);
    }
    return out;
}

// parseGroupsJson deserialises the JSON produced by goGetGroupsJSON() into a
// QStringList. Owns and frees json via goFreeString after parsing.
static QStringList parseGroupsJson(const char *json)
{
    QStringList out;
    if (!json || !*json) {
        return out;
    }
    const QJsonDocument doc = QJsonDocument::fromJson(QByteArray(json));
    goFreeString(const_cast<char *>(json));
    if (!doc.isArray()) {
        return out;
    }
    const QJsonArray arr = doc.array();
    for (const QJsonValue &val : arr) {
        out.append(val.toString());
    }
    return out;
}

DatabaseManager::DatabaseManager(QObject *parent)
    : QObject(parent)
{
    g_instance = this;
}

DatabaseManager::~DatabaseManager()
{
    if (g_instance == this) {
        g_instance = nullptr;
    }
}

void DatabaseManager::respondApproval(int id, bool allow, bool remember)
{
    goRespondApproval(id, allow ? 1 : 0, remember ? 1 : 0);
}

// The kpass* functions below are called from Go on agent goroutines. They
// copy their arguments and queue the signal emission onto the Qt thread.

extern "C" void kpassRequestApproval(int id, const char *json)
{
    if (!g_instance) {
        goRespondApproval(id, 0, 0);
        return;
    }
    const QVariantMap request = QJsonDocument::fromJson(QByteArray(json)).object().toVariantMap();
    DatabaseManager *target = g_instance;
    QMetaObject::invokeMethod(
        target, [target, id, request]() { emit target->approvalRequested(id, request); },
        Qt::QueuedConnection);
}

extern "C" void kpassCancelApproval(int id)
{
    if (!g_instance) {
        return;
    }
    DatabaseManager *target = g_instance;
    QMetaObject::invokeMethod(
        target, [target, id]() { emit target->approvalCancelled(id); }, Qt::QueuedConnection);
}

extern "C" void kpassRequestShow(const char *host)
{
    if (!g_instance) {
        return;
    }
    const QString h = QString::fromUtf8(host);
    DatabaseManager *target = g_instance;
    QMetaObject::invokeMethod(
        target, [target, h]() { emit target->showRequested(h); }, Qt::QueuedConnection);
}

// refreshFromGo re-fetches all mutable state from the Go side and emits the
// three change signals so QML bindings update automatically. It is the single
// sync point called after every operation that may alter entries, groups, or
// error state.
void DatabaseManager::refreshFromGo()
{
    m_entries = parseEntriesJson(goGetEntriesJSON());
    m_groups = parseGroupsJson(goGetGroupsJSON());

    char *err = goGetLastError();
    m_lastError = err ? QString::fromUtf8(err) : QString();
    goFreeString(err);

    emit entriesChanged();
    emit groupsChanged();
    emit lastErrorChanged();
}

bool DatabaseManager::openDatabase(const QString &path, const QString &password)
{
    // QML's FileDialog hands us a file:// URL; convert it to a plain path.
    // If path is already a plain path, toLocalFile() returns empty and we
    // fall back to the original string.
    QString localPath = QUrl(path).toLocalFile();
    if (localPath.isEmpty()) {
        localPath = path;
    }

    const bool ok = goOpenDatabase(localPath.toUtf8().constData(), password.toUtf8().constData()) != 0;
    refreshFromGo();
    return ok;
}

void DatabaseManager::closeDatabase()
{
    goCloseDatabase();
    refreshFromGo();
}

QVariantList DatabaseManager::entries() const
{
    return m_entries;
}

QStringList DatabaseManager::groups() const
{
    return m_groups;
}

bool DatabaseManager::addEntry(const QString &group, const QString &title, const QString &username,
                               const QString &password, const QString &url, const QString &notes,
                               const QString &totp)
{
    const bool ok = goAddEntry(group.toUtf8().constData(), title.toUtf8().constData(),
                               username.toUtf8().constData(), password.toUtf8().constData(),
                               url.toUtf8().constData(), notes.toUtf8().constData(),
                               totp.toUtf8().constData()) != 0;
    refreshFromGo();
    return ok;
}

void DatabaseManager::deleteEntry(int index)
{
    if (goDeleteEntry(index)) {
        refreshFromGo();
    }
}

void DatabaseManager::updateEntry(int index, const QString &title, const QString &username,
                                const QString &password, const QString &url, const QString &notes,
                                const QString &totp)
{
    goUpdateEntry(index, title.toUtf8().constData(), username.toUtf8().constData(),
                  password.toUtf8().constData(), url.toUtf8().constData(),
                  notes.toUtf8().constData(), totp.toUtf8().constData());
    refreshFromGo();
}

QVariantMap DatabaseManager::totpCode(int index)
{
    return takeJsonObject(goTotpCodeJSON(index));
}

void DatabaseManager::copyToClipboard(const QString &text)
{
    goCopyToClipboard(text.toUtf8().constData());
}

void DatabaseManager::saveDatabase()
{
    goSaveDatabase();
    refreshFromGo();
}

QString DatabaseManager::lastError() const
{
    return m_lastError;
}

void DatabaseManager::saveAttachment(int index, const QString &filename, const QString &savePath)
{
    int dataLen = 0;
    char *raw = goGetAttachmentData(index, filename.toUtf8().constData(), &dataLen);
    if (!raw) {
        refreshFromGo();
        return;
    }
    const QByteArray bytes(raw, dataLen);
    goFreeString(raw);

    QString localPath = QUrl(savePath).toLocalFile();
    if (localPath.isEmpty())
        localPath = savePath;

    QFile file(localPath);
    if (file.open(QIODevice::WriteOnly)) {
        file.write(bytes);
        file.close();
    }
}

void DatabaseManager::addAttachment(int index, const QString &filePath)
{
    QString localPath = QUrl(filePath).toLocalFile();
    if (localPath.isEmpty())
        localPath = filePath;

    QFile file(localPath);
    if (!file.open(QIODevice::ReadOnly))
        return;
    const QByteArray data = file.readAll();
    file.close();

    const QString name = QFileInfo(localPath).fileName();
    goAddAttachment(index, name.toUtf8().constData(), data.constData(), data.size());
    refreshFromGo();
}

void DatabaseManager::deleteAttachment(int index, const QString &filename)
{
    goDeleteAttachment(index, filename.toUtf8().constData());
    refreshFromGo();
}

QString DatabaseManager::generatePassword(int length, bool lowercase, bool uppercase,
                                          bool numbers, bool symbols)
{
    char *raw = goGeneratePassword(length, lowercase ? 1 : 0, uppercase ? 1 : 0,
                                   numbers ? 1 : 0, symbols ? 1 : 0);
    if (!raw) {
        return QString();
    }
    const QString result = QString::fromUtf8(raw);
    goFreeString(raw);
    return result;
}

QVariantMap DatabaseManager::cliToolStatus()
{
    return takeJsonObject(goCliToolStatusJSON());
}

QVariantMap DatabaseManager::setCliToolEnabled(bool enabled)
{
    return takeJsonObject(goSetCliToolEnabled(enabled ? 1 : 0));
}

// newDatabaseManager is the C factory called from Go's bridge.NewDatabaseManager.
// Returning void* avoids exposing the C++ type across the cgo boundary.
extern "C" void *newDatabaseManager(void *parent)
{
    return new DatabaseManager(static_cast<QObject *>(parent));
}
