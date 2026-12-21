package keepass

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tobischo/gokeepasslib/v3"
	"github.com/tobischo/gokeepasslib/v3/wrappers"
)

// Manager holds an opened KeePass database and a flat entry index for QML.
type Manager struct {
	db         *gokeepasslib.Database
	filePath   string
	entries    []Entry
	groups     []string
	lastError  string
	isModified bool
}

func NewManager() *Manager {
	return &Manager{}
}

func (m *Manager) LastError() string {
	return m.lastError
}

func (m *Manager) Entries() []Entry {
	return m.entries
}

func (m *Manager) Groups() []string {
	return m.groups
}

// FilePath is the path of the open database, or "" if none is open.
func (m *Manager) FilePath() string {
	return m.filePath
}

func (m *Manager) IsOpen() bool {
	return m.db != nil
}

func (m *Manager) Open(path, password string) bool {
	return m.OpenWithKeyFile(path, password, "")
}

// OpenWithKeyFile unlocks the database with a master password and, if keyFile
// is non-empty, a KeePass key file.
func (m *Manager) OpenWithKeyFile(path, password, keyFile string) bool {
	m.lastError = ""
	path = fileURLToPath(path)

	file, err := os.Open(path)
	if err != nil {
		m.lastError = err.Error()
		return false
	}
	defer file.Close()

	db := gokeepasslib.NewDatabase()
	if keyFile != "" {
		creds, err := gokeepasslib.NewPasswordAndKeyCredentials(password, fileURLToPath(keyFile))
		if err != nil {
			m.lastError = err.Error()
			return false
		}
		db.Credentials = creds
	} else {
		db.Credentials = gokeepasslib.NewPasswordCredentials(password)
	}
	if err := gokeepasslib.NewDecoder(file).Decode(db); err != nil {
		m.lastError = err.Error()
		return false
	}

	if err := db.UnlockProtectedEntries(); err != nil {
		m.lastError = err.Error()
		return false
	}
	// Entries remain unlocked for the session; Save locks before encoding and re-unlocks after.

	m.db = db
	m.filePath = path
	m.rebuildIndex()
	m.isModified = false
	return true
}

func (m *Manager) Close() {
	m.db = nil
	m.filePath = ""
	m.entries = nil
	m.groups = nil
	m.lastError = ""
	m.isModified = false
}

func (m *Manager) Save() error {
	if m.db == nil || m.filePath == "" {
		err := fmt.Errorf("no database open")
		m.lastError = err.Error()
		return err
	}

	// Write to a temp file in the same directory so the final os.Rename is
	// atomic (same filesystem). If anything fails before the rename, the
	// original .kdbx file is untouched.
	dir := filepath.Dir(m.filePath)
	tmp, err := os.CreateTemp(dir, ".kpass-save-*")
	if err != nil {
		m.lastError = err.Error()
		return err
	}
	tmpName := tmp.Name()

	// gokeepasslib's Encoder expects protected entries to be locked on input
	// (it calls UnlockProtectedEntries then LockProtectedEntries internally)
	// and leaves them locked on return. Lock before encoding and unlock after
	// so in-memory entries remain plaintext for the rest of the session.
	if err := m.db.LockProtectedEntries(); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		m.lastError = err.Error()
		return err
	}

	// Capture errors before removing the temp file so we don't lose
	// encodeErr if Close also fails.
	encodeErr := gokeepasslib.NewEncoder(tmp).Encode(m.db)
	unlockErr := m.db.UnlockProtectedEntries()
	closeErr := tmp.Close()
	if encodeErr != nil || unlockErr != nil || closeErr != nil {
		os.Remove(tmpName)
		if encodeErr != nil {
			m.lastError = encodeErr.Error()
			return encodeErr
		}
		if unlockErr != nil {
			m.lastError = unlockErr.Error()
			return unlockErr
		}
		m.lastError = closeErr.Error()
		return closeErr
	}

	// Atomic swap — readers see either the old file or the new file, never a
	// partial write.
	if err := os.Rename(tmpName, m.filePath); err != nil {
		os.Remove(tmpName)
		m.lastError = err.Error()
		return err
	}

	m.lastError = ""
	m.isModified = false
	return nil
}

func (m *Manager) AddEntry(group, title, username, password, url, notes, totp string) bool {
	if m.db == nil {
		m.lastError = "no database open"
		return false
	}
	if m.db.Content == nil {
		m.db.Content = gokeepasslib.NewContent()
	}
	if m.db.Content.Root == nil {
		m.db.Content.Root = gokeepasslib.NewRootData()
	}

	var targetGroup *gokeepasslib.Group
	if group != "" && group != "All Entries" {
		targetGroup = m.findGroupByName(group)
	}
	if targetGroup == nil {
		if len(m.db.Content.Root.Groups) == 0 {
			rootGroup := gokeepasslib.NewGroup()
			rootGroup.Name = "Root"
			m.db.Content.Root.Groups = append(m.db.Content.Root.Groups, rootGroup)
		}
		targetGroup = &m.db.Content.Root.Groups[0]
	}

	entry := gokeepasslib.NewEntry()
	entry.Values = []gokeepasslib.ValueData{
		{Key: "Title", Value: gokeepasslib.V{Content: title}},
		{Key: "UserName", Value: gokeepasslib.V{Content: username}},
		{Key: "Password", Value: gokeepasslib.V{Content: password, Protected: wrappers.NewBoolWrapper(true)}},
		{Key: "URL", Value: gokeepasslib.V{Content: url}},
		{Key: "Notes", Value: gokeepasslib.V{Content: notes}},
	}
	if err := setEntryTOTP(&entry, totp, title, username); err != nil {
		m.lastError = err.Error()
		return false
	}

	targetGroup.Entries = append(targetGroup.Entries, entry)
	m.rebuildIndex()
	m.isModified = true
	m.lastError = ""
	return true
}

func (m *Manager) findGroupByName(name string) *gokeepasslib.Group {
	for i := range m.db.Content.Root.Groups {
		if g := findGroupInTree(name, &m.db.Content.Root.Groups[i]); g != nil {
			return g
		}
	}
	return nil
}

func findGroupInTree(name string, group *gokeepasslib.Group) *gokeepasslib.Group {
	if group == nil {
		return nil
	}
	if group.Name == name {
		return group
	}
	for i := range group.Groups {
		if g := findGroupInTree(name, &group.Groups[i]); g != nil {
			return g
		}
	}
	return nil
}

func (m *Manager) DeleteEntry(index int) bool {
	if m.db == nil || index < 0 || index >= len(m.entries) {
		return false
	}
	uuid := m.entries[index].UUID
	if !m.deleteByUUID(uuid) {
		return false
	}
	m.rebuildIndex()
	m.isModified = true
	return true
}

func (m *Manager) UpdateEntry(index int, title, username, password, url, notes, totp string) bool {
	if m.db == nil || index < 0 || index >= len(m.entries) {
		return false
	}
	if strings.TrimSpace(totp) != "" {
		if _, err := ParseTOTPSecret(totp); err != nil {
			m.lastError = err.Error()
			return false
		}
	}
	uuid := m.entries[index].UUID
	updated := map[string]string{
		"Title": title,
		"User":  username,
		"URL":   url,
		"Notes": notes,
	}
	if password != "" {
		updated["Password"] = password
	}
	if !m.updateByUUID(uuid, updated) {
		return false
	}
	entry := m.findEntryByUUID(uuid)
	if entry == nil {
		return false
	}
	if err := setEntryTOTP(entry, totp, title, username); err != nil {
		m.lastError = err.Error()
		return false
	}
	m.rebuildIndex()
	m.isModified = true
	m.lastError = ""
	return true
}

// TOTPCode returns the current authenticator code for the entry at index.
func (m *Manager) TOTPCode(index int) (TOTPCode, error) {
	return m.totpCodeAt(index, time.Now())
}

func (m *Manager) totpCodeAt(index int, now time.Time) (TOTPCode, error) {
	if m.db == nil || index < 0 || index >= len(m.entries) {
		return TOTPCode{}, errNoTOTP
	}
	entry := m.findEntryByUUID(m.entries[index].UUID)
	if entry == nil {
		return TOTPCode{}, errNoTOTP
	}
	cfg, _, ok := parseEntryTOTP(*entry)
	if !ok {
		return TOTPCode{}, errNoTOTP
	}
	return generateTOTP(cfg, now)
}

func (m *Manager) rebuildIndex() {
	m.entries = nil
	m.groups = nil
	seenGroups := map[string]struct{}{}
	if m.db == nil {
		return
	}
	for i := range m.db.Content.Root.Groups {
		m.walkGroup(&m.db.Content.Root.Groups[i], seenGroups)
	}
}

func (m *Manager) walkGroup(group *gokeepasslib.Group, seenGroups map[string]struct{}) {
	if group == nil {
		return
	}
	if group.Name != "" {
		if _, ok := seenGroups[group.Name]; !ok {
			seenGroups[group.Name] = struct{}{}
			m.groups = append(m.groups, group.Name)
		}
	}

	for _, entry := range group.Entries {
		m.entries = append(m.entries, entryFromLib(group.Name, entry))
	}
	for i := range group.Groups {
		m.walkGroup(&group.Groups[i], seenGroups)
	}
}

func entryFromLib(groupName string, entry gokeepasslib.Entry) Entry {
	attachments := make([]Attachment, len(entry.Binaries))
	for i, ref := range entry.Binaries {
		attachments[i] = Attachment{Name: ref.Name}
	}
	_, totpSecret, hasTOTP := parseEntryTOTP(entry)
	return Entry{
		Group:       groupName,
		Title:       entry.GetTitle(),
		Username:    valueContent(entry, "UserName", "User"),
		UUID:        uuidToString(entry.UUID),
		Password:    valueContent(entry, "Password"),
		URL:         valueContent(entry, "URL"),
		Notes:       valueContent(entry, "Notes"),
		Attachments: attachments,
		HasTOTP:     hasTOTP,
		TOTPSecret:  totpSecret,
	}
}

func valueContent(entry gokeepasslib.Entry, keys ...string) string {
	for _, key := range keys {
		if v := entry.Get(key); v != nil {
			return v.Value.Content
		}
	}
	return ""
}

func uuidToString(id [16]byte) string {
	return fmt.Sprintf("%x", id)
}

func (m *Manager) deleteByUUID(id string) bool {
	for i := range m.db.Content.Root.Groups {
		if m.deleteInGroup(id, &m.db.Content.Root.Groups[i]) {
			return true
		}
	}
	return false
}

func (m *Manager) deleteInGroup(id string, group *gokeepasslib.Group) bool {
	for i, entry := range group.Entries {
		if uuidToString(entry.UUID) == id {
			group.Entries = append(group.Entries[:i], group.Entries[i+1:]...)
			return true
		}
	}
	for i := range group.Groups {
		if m.deleteInGroup(id, &group.Groups[i]) {
			return true
		}
	}
	return false
}

func (m *Manager) updateByUUID(id string, data map[string]string) bool {
	for i := range m.db.Content.Root.Groups {
		if m.updateInGroup(id, &m.db.Content.Root.Groups[i], data) {
			return true
		}
	}
	return false
}

func (m *Manager) updateInGroup(id string, group *gokeepasslib.Group, data map[string]string) bool {
	for i := range group.Entries {
		entry := &group.Entries[i]
		if uuidToString(entry.UUID) != id {
			continue
		}
		if title, ok := data["Title"]; ok {
			if v := entry.Get("Title"); v != nil {
				v.Value.Content = title
			}
		}
		for key, val := range data {
			if key == "Title" {
				continue
			}
			libKey := key
			if key == "User" {
				libKey = "UserName"
			}
			if v := entry.Get(libKey); v != nil {
				v.Value.Content = val
			} else {
				entry.Values = append(entry.Values, gokeepasslib.ValueData{
					Key: libKey,
					Value: gokeepasslib.V{
						Content:   val,
						Protected: wrappers.NewBoolWrapper(libKey == "Password"),
					},
				})
			}
		}
		return true
	}
	for i := range group.Groups {
		if m.updateInGroup(id, &group.Groups[i], data) {
			return true
		}
	}
	return false
}

func (m *Manager) GetAttachmentData(entryIndex int, filename string) ([]byte, error) {
	if m.db == nil || entryIndex < 0 || entryIndex >= len(m.entries) {
		return nil, fmt.Errorf("invalid entry index")
	}
	entry := m.findEntryByUUID(m.entries[entryIndex].UUID)
	if entry == nil {
		return nil, fmt.Errorf("entry not found")
	}
	for _, ref := range entry.Binaries {
		if ref.Name == filename {
			bin := m.db.FindBinary(ref.Value.ID)
			if bin == nil {
				return nil, fmt.Errorf("binary not found in database")
			}
			return bin.GetContentBytes()
		}
	}
	return nil, fmt.Errorf("attachment not found: %s", filename)
}

func (m *Manager) AddAttachment(entryIndex int, filename string, data []byte) bool {
	if m.db == nil || entryIndex < 0 || entryIndex >= len(m.entries) {
		return false
	}
	entry := m.findEntryByUUID(m.entries[entryIndex].UUID)
	if entry == nil {
		return false
	}
	bin := m.db.AddBinary(data)
	entry.Binaries = append(entry.Binaries, bin.CreateReference(filename))
	m.rebuildIndex()
	m.isModified = true
	return true
}

func (m *Manager) DeleteAttachment(entryIndex int, filename string) bool {
	if m.db == nil || entryIndex < 0 || entryIndex >= len(m.entries) {
		return false
	}
	entry := m.findEntryByUUID(m.entries[entryIndex].UUID)
	if entry == nil {
		return false
	}
	for i, ref := range entry.Binaries {
		if ref.Name == filename {
			entry.Binaries = append(entry.Binaries[:i], entry.Binaries[i+1:]...)
			m.rebuildIndex()
			m.isModified = true
			return true
		}
	}
	return false
}

func (m *Manager) findEntryByUUID(uuid string) *gokeepasslib.Entry {
	for i := range m.db.Content.Root.Groups {
		if e := m.findEntryInGroup(uuid, &m.db.Content.Root.Groups[i]); e != nil {
			return e
		}
	}
	return nil
}

func (m *Manager) findEntryInGroup(uuid string, group *gokeepasslib.Group) *gokeepasslib.Entry {
	for i := range group.Entries {
		if uuidToString(group.Entries[i].UUID) == uuid {
			return &group.Entries[i]
		}
	}
	for i := range group.Groups {
		if e := m.findEntryInGroup(uuid, &group.Groups[i]); e != nil {
			return e
		}
	}
	return nil
}

func fileURLToPath(path string) string {
	path = strings.TrimSpace(path)
	if strings.HasPrefix(path, "file://") {
		path = strings.TrimPrefix(path, "file://")
		if len(path) > 2 && path[0] == '/' && path[2] == ':' {
			path = path[1:]
		}
		if decoded, err := url.PathUnescape(path); err == nil {
			path = decoded
		}
	}
	return path
}
