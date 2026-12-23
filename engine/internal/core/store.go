package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/gotd/td/telegram/updates"
	"go.mau.fi/whatsmeow/types"
	_ "modernc.org/sqlite"
)

const (
	chatFlagPinned   = 1 << 0
	chatFlagArchived = 1 << 1
	chatFlagMuted    = 1 << 2
)

type StoredMessage struct {
	Message
	SortOrder   int64
	MediaMeta   []byte
	MediaPath   string
	MediaMime   string
	ThumbPath   string
	ThumbMime   string
	SendPayload string
}

type ChatSyncUpdate struct {
	ID             string
	Network        string
	Name           string
	IsGroup        bool
	HasAvatar      *bool
	IsPinned       *bool
	IsArchived     *bool
	IsMuted        *bool
	UnreadCount    *int
	MentionCount   *int
	LastReadTS     *int64
	LastReadID     *string
	ReadInboxMaxID *int
	LastTS         *int64
}

type IncomingSenderMsg struct {
	ID       string
	SenderID string
	TS       int64
}

type StoredMediaMeta struct {
	ChatID    string
	ID        string
	Kind      string
	Media     *MediaInfo
	MediaMeta []byte
	MediaPath string
	MediaMime string
	ThumbPath string
	ThumbMime string
}

type Store struct {
	db      *sql.DB
	dataDir string
	writeMu sync.Mutex
}

const schemaVersion = 1

const backupKeep = 3

func chmodPrivateFile(path string) {
	if _, err := os.Stat(path); err == nil {
		_ = os.Chmod(path, 0o600)
	}
}

func chmodSQLiteFiles(dbPath string) {
	for _, p := range []string{dbPath, dbPath + "-wal", dbPath + "-shm"} {
		chmodPrivateFile(p)
	}
}

func OpenStore(dataDir string) (*Store, error) {
	dbPath := filepath.Join(dataDir, "meld.db")
	existed := false
	if _, err := os.Stat(dbPath); err == nil {
		existed = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("stat meld.db: %w", err)
	}
	dsn := fmt.Sprintf(
		"file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)",
		filepath.ToSlash(dbPath),
	)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open meld.db: %w", err)
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(4)

	s := &Store{db: db, dataDir: dataDir}
	if err := s.checkIntegrity(); err != nil {
		_ = db.Close()
		return nil, err
	}
	version, err := s.userVersion()
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	if version > schemaVersion {
		_ = db.Close()
		return nil, fmt.Errorf("meld.db: database was created by a newer Meld (schema %d, this build supports %d)", version, schemaVersion)
	}
	if existed && version < schemaVersion {
		if err := s.backup(dataDir, version); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("back up meld.db before upgrade: %w", err)
		}
	}
	if err := s.init(); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := s.setUserVersion(schemaVersion); err != nil {
		_ = db.Close()
		return nil, err
	}
	chmodSQLiteFiles(dbPath)
	return s, nil
}

func (s *Store) checkIntegrity() error {
	rows, err := s.db.Query(`PRAGMA quick_check`)
	if err != nil {
		return fmt.Errorf("check meld.db integrity: %w", err)
	}
	defer rows.Close()
	var problems []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return fmt.Errorf("check meld.db integrity: %w", err)
		}
		if line != "ok" {
			problems = append(problems, line)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("check meld.db integrity: %w", err)
	}
	if len(problems) > 0 {
		return fmt.Errorf("meld.db is corrupt: %s", strings.Join(problems, "; "))
	}
	return nil
}

func (s *Store) userVersion() (int, error) {
	var version int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return 0, fmt.Errorf("read meld.db schema version: %w", err)
	}
	return version, nil
}

func (s *Store) setUserVersion(version int) error {
	if _, err := s.db.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, version)); err != nil {
		return fmt.Errorf("write meld.db schema version: %w", err)
	}
	return nil
}

func backupSortKey(name string) (string, int) {
	trimmed := strings.TrimSuffix(strings.TrimPrefix(name, "meld-v"), ".db")
	version := 0
	if idx := strings.Index(trimmed, "-"); idx >= 0 {
		version, _ = strconv.Atoi(trimmed[:idx])
		return trimmed[idx+1:], version
	}
	return trimmed, version
}

func (s *Store) backup(dataDir string, fromVersion int) error {
	dir := filepath.Join(dataDir, "backups")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	stamp := time.Now().UTC().Format("20060102T150405.000000000Z")
	target := filepath.Join(dir, fmt.Sprintf("meld-v%d-%s.db", fromVersion, stamp))
	if _, err := s.db.Exec(`VACUUM INTO ?`, target); err != nil {
		return err
	}
	return pruneBackups(dir)
}

func pruneBackups(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var names []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasPrefix(name, "meld-v") || !strings.HasSuffix(name, ".db") {
			continue
		}
		names = append(names, name)
	}
	if len(names) <= backupKeep {
		return nil
	}
	sort.Slice(names, func(i, j int) bool {
		stampI, versionI := backupSortKey(names[i])
		stampJ, versionJ := backupSortKey(names[j])
		if stampI != stampJ {
			return stampI > stampJ
		}
		return versionI > versionJ
	})
	for _, name := range names[backupKeep:] {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return nil
}

const accountsTableSQL = `CREATE TABLE IF NOT EXISTS accounts (
	network TEXT NOT NULL,
	account TEXT NOT NULL DEFAULT '',
	state TEXT NOT NULL DEFAULT 'logged_out',
	id TEXT NOT NULL DEFAULT '',
	name TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (network, account)
)`

func (s *Store) init() error {
	stmts := []string{
		`PRAGMA journal_mode=WAL`,
		`PRAGMA busy_timeout=5000`,
		`PRAGMA synchronous=NORMAL`,
		`PRAGMA foreign_keys=ON`,
		`CREATE TABLE IF NOT EXISTS wa_accounts (
			slug TEXT PRIMARY KEY,
			jid TEXT NOT NULL DEFAULT '',
			label TEXT NOT NULL DEFAULT '',
			push_name TEXT NOT NULL DEFAULT '',
			created_ts INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS chats (
			id TEXT PRIMARY KEY,
			network TEXT NOT NULL,
			name TEXT NOT NULL DEFAULT '',
			is_group INTEGER NOT NULL DEFAULT 0,
			has_avatar INTEGER NOT NULL DEFAULT 0,
			avatar_path TEXT NOT NULL DEFAULT '',
			avatar_mime TEXT NOT NULL DEFAULT '',
			avatar_photo_id TEXT NOT NULL DEFAULT '',
			is_pinned INTEGER NOT NULL DEFAULT 0,
			is_archived INTEGER NOT NULL DEFAULT 0,
			is_muted INTEGER NOT NULL DEFAULT 0,
			local_flags INTEGER NOT NULL DEFAULT 0,
			unread_count INTEGER NOT NULL DEFAULT 0,
			mention_count INTEGER NOT NULL DEFAULT 0,
			last_preview TEXT NOT NULL DEFAULT '',
			last_ts INTEGER NOT NULL DEFAULT 0,
			last_message_id TEXT NOT NULL DEFAULT '',
			last_read_ts INTEGER NOT NULL DEFAULT 0,
			last_read_id TEXT NOT NULL DEFAULT '',
			read_inbox_max_id INTEGER NOT NULL DEFAULT 0,
			read_outbox_max_id INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS messages (
			chat_id TEXT NOT NULL,
			id TEXT NOT NULL,
			sender_id TEXT NOT NULL DEFAULT '',
			sender_name TEXT NOT NULL DEFAULT '',
			from_me INTEGER NOT NULL DEFAULT 0,
			ts INTEGER NOT NULL DEFAULT 0,
			sort_order INTEGER NOT NULL DEFAULT 0,
			kind TEXT NOT NULL DEFAULT 'text',
			text TEXT NOT NULL DEFAULT '',
			media_json TEXT NOT NULL DEFAULT '',
			media_meta BLOB,
			media_path TEXT NOT NULL DEFAULT '',
			media_mime TEXT NOT NULL DEFAULT '',
			thumb_path TEXT NOT NULL DEFAULT '',
			thumb_mime TEXT NOT NULL DEFAULT '',
			reply_to_json TEXT NOT NULL DEFAULT '',
			edited INTEGER NOT NULL DEFAULT 0,
			status TEXT NOT NULL DEFAULT '',
			error TEXT NOT NULL DEFAULT '',
			client_id TEXT NOT NULL DEFAULT '',
			send_payload TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (chat_id, id)
		)`,
		`CREATE TABLE IF NOT EXISTS reactions (
			chat_id TEXT NOT NULL,
			message_id TEXT NOT NULL,
			sender_id TEXT NOT NULL,
			key TEXT NOT NULL,
			mine INTEGER NOT NULL DEFAULT 0,
			count INTEGER NOT NULL DEFAULT 1,
			PRIMARY KEY (chat_id, message_id, sender_id, key)
		)`,
		`CREATE TABLE IF NOT EXISTS tg_peers (
			kind TEXT NOT NULL,
			peer_id INTEGER NOT NULL,
			access_hash INTEGER NOT NULL DEFAULT 0,
			name TEXT NOT NULL DEFAULT '',
			photo_id INTEGER NOT NULL DEFAULT 0,
			dc_id INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (kind, peer_id)
		)`,
		`CREATE TABLE IF NOT EXISTS tg_update_state (
			user_id INTEGER PRIMARY KEY,
			pts INTEGER NOT NULL DEFAULT 0,
			qts INTEGER NOT NULL DEFAULT 0,
			date INTEGER NOT NULL DEFAULT 0,
			seq INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS tg_channel_pts (
			user_id INTEGER NOT NULL,
			channel_id INTEGER NOT NULL,
			pts INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (user_id, channel_id)
		)`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS messages_fts USING fts5(
			chat_id UNINDEXED,
			message_id UNINDEXED,
			text
		)`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("init meld.db (%s): %w", stmt, err)
		}
	}
	if err := s.ensureColumns("chats", chatColumns); err != nil {
		return fmt.Errorf("init meld.db (chats columns): %w", err)
	}
	if err := s.ensureColumns("messages", messageColumns); err != nil {
		return fmt.Errorf("init meld.db (messages columns): %w", err)
	}
	for _, stmt := range []string{
		`CREATE INDEX IF NOT EXISTS idx_chats_sort ON chats(is_pinned DESC, last_ts DESC, id ASC)`,
		`CREATE INDEX IF NOT EXISTS idx_messages_chat_ts ON messages(chat_id, ts DESC, sort_order DESC, id DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_messages_client_id ON messages(chat_id, client_id) WHERE client_id != ''`,
		`CREATE INDEX IF NOT EXISTS idx_reactions_msg ON reactions(chat_id, message_id)`,
		`CREATE INDEX IF NOT EXISTS idx_messages_sender ON messages(sender_id, ts DESC)`,
	} {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("init meld.db (%s): %w", stmt, err)
		}
	}
	if err := s.ensureAccountsSchema(); err != nil {
		return fmt.Errorf("init meld.db (accounts): %w", err)
	}
	for _, stmt := range []string{
		`INSERT OR IGNORE INTO accounts (network, account, state, id, name) VALUES ('whatsapp', 'wa1', 'logged_out', '', '')`,
		`INSERT OR IGNORE INTO accounts (network, account, state, id, name) VALUES ('telegram', '', 'logged_out', '', '')`,
	} {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("init meld.db (%s): %w", stmt, err)
		}
	}
	if err := s.migrateLegacyWA(); err != nil {
		return fmt.Errorf("migrate legacy whatsapp ids: %w", err)
	}
	return nil
}

type columnDef struct {
	name string
	def  string
}

var chatColumns = []columnDef{
	{"network", "TEXT NOT NULL DEFAULT ''"},
	{"name", "TEXT NOT NULL DEFAULT ''"},
	{"is_group", "INTEGER NOT NULL DEFAULT 0"},
	{"has_avatar", "INTEGER NOT NULL DEFAULT 0"},
	{"avatar_path", "TEXT NOT NULL DEFAULT ''"},
	{"avatar_mime", "TEXT NOT NULL DEFAULT ''"},
	{"avatar_photo_id", "TEXT NOT NULL DEFAULT ''"},
	{"is_pinned", "INTEGER NOT NULL DEFAULT 0"},
	{"is_archived", "INTEGER NOT NULL DEFAULT 0"},
	{"is_muted", "INTEGER NOT NULL DEFAULT 0"},
	{"local_flags", "INTEGER NOT NULL DEFAULT 0"},
	{"unread_count", "INTEGER NOT NULL DEFAULT 0"},
	{"mention_count", "INTEGER NOT NULL DEFAULT 0"},
	{"last_preview", "TEXT NOT NULL DEFAULT ''"},
	{"last_ts", "INTEGER NOT NULL DEFAULT 0"},
	{"last_message_id", "TEXT NOT NULL DEFAULT ''"},
	{"last_read_ts", "INTEGER NOT NULL DEFAULT 0"},
	{"last_read_id", "TEXT NOT NULL DEFAULT ''"},
	{"read_inbox_max_id", "INTEGER NOT NULL DEFAULT 0"},
	{"read_outbox_max_id", "INTEGER NOT NULL DEFAULT 0"},
}

var messageColumns = []columnDef{
	{"sender_id", "TEXT NOT NULL DEFAULT ''"},
	{"sender_name", "TEXT NOT NULL DEFAULT ''"},
	{"from_me", "INTEGER NOT NULL DEFAULT 0"},
	{"ts", "INTEGER NOT NULL DEFAULT 0"},
	{"sort_order", "INTEGER NOT NULL DEFAULT 0"},
	{"kind", "TEXT NOT NULL DEFAULT 'text'"},
	{"text", "TEXT NOT NULL DEFAULT ''"},
	{"media_json", "TEXT NOT NULL DEFAULT ''"},
	{"media_meta", "BLOB"},
	{"media_path", "TEXT NOT NULL DEFAULT ''"},
	{"media_mime", "TEXT NOT NULL DEFAULT ''"},
	{"thumb_path", "TEXT NOT NULL DEFAULT ''"},
	{"thumb_mime", "TEXT NOT NULL DEFAULT ''"},
	{"reply_to_json", "TEXT NOT NULL DEFAULT ''"},
	{"edited", "INTEGER NOT NULL DEFAULT 0"},
	{"status", "TEXT NOT NULL DEFAULT ''"},
	{"error", "TEXT NOT NULL DEFAULT ''"},
	{"client_id", "TEXT NOT NULL DEFAULT ''"},
	{"send_payload", "TEXT NOT NULL DEFAULT ''"},
}

func (s *Store) ensureColumns(table string, cols []columnDef) error {
	rows, err := s.db.Query(fmt.Sprintf(`PRAGMA table_info(%s)`, table))
	if err != nil {
		return err
	}
	existing := map[string]bool{}
	for rows.Next() {
		var cid, notNull, pk int
		var name, colType string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			_ = rows.Close()
			return err
		}
		existing[name] = true
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, col := range cols {
		if existing[col.name] {
			continue
		}
		if _, err := s.db.Exec(fmt.Sprintf(`ALTER TABLE %s ADD COLUMN %s %s`, table, col.name, col.def)); err != nil {
			return fmt.Errorf("add %s.%s: %w", table, col.name, err)
		}
	}
	return nil
}

func (s *Store) ensureAccountsSchema() error {
	rows, err := s.db.Query(`PRAGMA table_info(accounts)`)
	if err != nil {
		return err
	}
	exists := false
	hasAccount := false
	for rows.Next() {
		var cid, notNull, pk int
		var name, colType string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			_ = rows.Close()
			return err
		}
		exists = true
		if name == "account" {
			hasAccount = true
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if exists && hasAccount {
		return nil
	}
	if !exists {
		_, err := s.db.Exec(accountsTableSQL)
		return err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`ALTER TABLE accounts RENAME TO accounts_legacy`); err != nil {
		return err
	}
	if _, err := tx.Exec(accountsTableSQL); err != nil {
		return err
	}
	if _, err := tx.Exec(
		`INSERT INTO accounts (network, account, state, id, name)
		 SELECT network, CASE WHEN network = 'whatsapp' THEN 'wa1' ELSE '' END, state, id, name FROM accounts_legacy`,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(`DROP TABLE accounts_legacy`); err != nil {
		return err
	}
	return tx.Commit()
}

var legacyWAJIDPattern = regexp.MustCompile(`wa:[0-9A-Za-z._-]+@[0-9A-Za-z.-]+`)

func (s *Store) legacyWAChatIDs() ([]string, error) {
	rows, err := s.db.Query(
		`SELECT id FROM chats WHERE id LIKE 'wa:%' AND length(id) - length(replace(id, ':', '')) = 1
		 UNION SELECT chat_id FROM messages WHERE chat_id LIKE 'wa:%' AND length(chat_id) - length(replace(chat_id, ':', '')) = 1
		 UNION SELECT chat_id FROM reactions WHERE chat_id LIKE 'wa:%' AND length(chat_id) - length(replace(chat_id, ':', '')) = 1
		 UNION SELECT chat_id FROM messages_fts WHERE chat_id LIKE 'wa:%' AND length(chat_id) - length(replace(chat_id, ':', '')) = 1`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (s *Store) migrateLegacyWA() error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM wa_accounts`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	var legacyJID string
	err := s.db.QueryRow(
		`SELECT id FROM accounts WHERE network = ? AND account = ?`,
		NetworkWhatsApp, DefaultWAAccount,
	).Scan(&legacyJID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	legacyIDs, err := s.legacyWAChatIDs()
	if err != nil {
		return err
	}
	if legacyJID == "" && len(legacyIDs) == 0 {
		return nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(
		`INSERT INTO wa_accounts (slug, jid, created_ts) VALUES (?, ?, ?)`,
		DefaultWAAccount, legacyJID, time.Now().Unix(),
	); err != nil {
		return err
	}

	for _, oldID := range legacyIDs {
		newID := "wa:" + DefaultWAAccount + ":" + strings.TrimPrefix(oldID, "wa:")
		if _, err := tx.Exec(
			`UPDATE messages SET send_payload = replace(send_payload, ?, ?) WHERE instr(send_payload, ?) > 0`,
			oldID, newID, oldID,
		); err != nil {
			return err
		}
	}

	var failedRowIDs []int64
	rows, err := tx.Query(`SELECT rowid, send_payload FROM messages WHERE status = 'pending' AND send_payload != ''`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var rowID int64
		var payload string
		if err := rows.Scan(&rowID, &payload); err != nil {
			_ = rows.Close()
			return err
		}
		if legacyWAJIDPattern.MatchString(payload) {
			failedRowIDs = append(failedRowIDs, rowID)
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, rowID := range failedRowIDs {
		if _, err := tx.Exec(
			`UPDATE messages SET status = 'failed', error = 'chat id migration incomplete' WHERE rowid = ?`,
			rowID,
		); err != nil {
			return err
		}
	}

	rewrites := []string{
		`UPDATE chats SET id = 'wa1mig:' || substr(id, 4) WHERE id LIKE 'wa:%' AND length(id) - length(replace(id, ':', '')) = 1`,
		`UPDATE chats SET id = 'wa:wa1:' || substr(id, 8) WHERE id LIKE 'wa1mig:%'`,
		`UPDATE messages SET chat_id = 'wa:wa1:' || substr(chat_id, 4) WHERE chat_id LIKE 'wa:%' AND length(chat_id) - length(replace(chat_id, ':', '')) = 1`,
		`UPDATE reactions SET chat_id = 'wa:wa1:' || substr(chat_id, 4) WHERE chat_id LIKE 'wa:%' AND length(chat_id) - length(replace(chat_id, ':', '')) = 1`,
		`UPDATE messages_fts SET chat_id = 'wa:wa1:' || substr(chat_id, 4) WHERE chat_id LIKE 'wa:%' AND length(chat_id) - length(replace(chat_id, ':', '')) = 1`,
	}
	for _, stmt := range rewrites {
		if _, err := tx.Exec(stmt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) SetAccount(network, account, state, id, name string) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, err := s.db.Exec(
		`INSERT INTO accounts (network, account, state, id, name) VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(network, account) DO UPDATE SET state=excluded.state, id=excluded.id, name=excluded.name`,
		network, account, state, id, name,
	)
	return err
}

func (s *Store) ListAccounts() ([]AccountInfo, error) {
	rows, err := s.db.Query(
		`SELECT a.network, a.account, a.state, a.id, a.name, COALESCE(w.label, ''), COALESCE(NULLIF(w.jid, ''), a.id)
		 FROM accounts a
		 LEFT JOIN wa_accounts w ON a.network = 'whatsapp' AND w.slug = a.account
		 ORDER BY CASE a.network WHEN 'whatsapp' THEN 0 ELSE 1 END, length(a.account), a.account`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AccountInfo, 0, 2)
	for rows.Next() {
		var a AccountInfo
		var waLabel, waJID string
		if err := rows.Scan(&a.Network, &a.Account, &a.State, &a.ID, &a.Name, &waLabel, &waJID); err != nil {
			return nil, err
		}
		if a.Network == NetworkWhatsApp {
			a.Label = waAccountLabel(waLabel, waJID)
		} else {
			a.Label = "Telegram"
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func waAccountLabel(stored, jid string) string {
	if stored != "" {
		return stored
	}
	user := ""
	if parsed, err := types.ParseJID(jid); err == nil {
		user = parsed.User
	}
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, user)
	if digits == "" {
		return "WhatsApp"
	}
	return "WhatsApp · " + digits
}

func (s *Store) ReserveWAAccount() (string, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	rows, err := s.db.Query(`SELECT slug FROM wa_accounts`)
	if err != nil {
		return "", err
	}
	maxN := 0
	for rows.Next() {
		var slug string
		if err := rows.Scan(&slug); err != nil {
			_ = rows.Close()
			return "", err
		}
		suffix, ok := strings.CutPrefix(slug, "wa")
		if !ok {
			continue
		}
		n, err := strconv.Atoi(suffix)
		if err != nil || n <= 0 {
			continue
		}
		if n > maxN {
			maxN = n
		}
	}
	if err := rows.Close(); err != nil {
		return "", err
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	slug := fmt.Sprintf("wa%d", maxN+1)
	_, err = s.db.Exec(`INSERT INTO wa_accounts (slug, created_ts) VALUES (?, ?)`, slug, time.Now().Unix())
	if err != nil {
		return "", err
	}
	return slug, nil
}

func (s *Store) SetWAAccountJID(slug, jid, pushName string) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	res, err := s.db.Exec(`UPDATE wa_accounts SET jid = ?, push_name = ? WHERE slug = ?`, jid, pushName, slug)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("whatsapp account not found: %s", slug)
	}
	return nil
}

func (s *Store) ListWAAccounts() ([]WAAccount, error) {
	rows, err := s.db.Query(`SELECT slug, jid, label, push_name, created_ts FROM wa_accounts ORDER BY length(slug), slug`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]WAAccount, 0)
	for rows.Next() {
		var a WAAccount
		if err := rows.Scan(&a.Slug, &a.JID, &a.Label, &a.PushName, &a.CreatedTS); err != nil {
			return nil, err
		}
		a.Label = waAccountLabel(a.Label, a.JID)
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) WAAccountByJID(jid string) (string, error) {
	var slug string
	err := s.db.QueryRow(`SELECT slug FROM wa_accounts WHERE jid = ? ORDER BY slug LIMIT 1`, jid).Scan(&slug)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("whatsapp account not found for jid: %s", jid)
	}
	return slug, err
}

func (s *Store) WAAccountLabel(slug string) (string, error) {
	var label, jid string
	err := s.db.QueryRow(`SELECT label, jid FROM wa_accounts WHERE slug = ?`, slug).Scan(&label, &jid)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("whatsapp account not found: %s", slug)
	}
	if err != nil {
		return "", err
	}
	return waAccountLabel(label, jid), nil
}

func (s *Store) SetWAAccountLabel(slug, label string) error {
	trimmed := strings.TrimSpace(label)
	if runes := []rune(trimmed); len(runes) > 40 {
		trimmed = string(runes[:40])
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	res, err := s.db.Exec(`UPDATE wa_accounts SET label = ? WHERE slug = ?`, trimmed, slug)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("whatsapp account not found: %s", slug)
	}
	return nil
}

func (s *Store) waAccountLabels() (map[string]string, error) {
	rows, err := s.db.Query(`SELECT slug, label, jid FROM wa_accounts`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]string)
	for rows.Next() {
		var slug, label, jid string
		if err := rows.Scan(&slug, &label, &jid); err != nil {
			return nil, err
		}
		out[slug] = waAccountLabel(label, jid)
	}
	return out, rows.Err()
}

func fillChatAccount(c *Chat, labels map[string]string) {
	parsed, err := ParseChatID(c.ID)
	if err != nil {
		return
	}
	if parsed.Network == NetworkTelegram {
		c.AccountLabel = "Telegram"
		return
	}
	c.Account = parsed.WAAccount
	c.AccountLabel = labels[c.Account]
	if c.AccountLabel == "" {
		c.AccountLabel = waAccountLabel("", "")
	}
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (s *Store) UpsertChatFromSync(u ChatSyncUpdate) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var exists bool
	var curName string
	var curHasAvatar int
	var curPinned, curArchived, curMuted, curLocalFlags int
	var curUnread, curMention int
	var curLastReadTS int64
	var curLastReadID string
	var curReadInboxMaxID int
	var curLastTS int64
	err = tx.QueryRow(
		`SELECT name, has_avatar, is_pinned, is_archived, is_muted, local_flags, unread_count, mention_count, last_read_ts, last_read_id, read_inbox_max_id, last_ts
		 FROM chats WHERE id = ?`, u.ID,
	).Scan(&curName, &curHasAvatar, &curPinned, &curArchived, &curMuted, &curLocalFlags, &curUnread, &curMention, &curLastReadTS, &curLastReadID, &curReadInboxMaxID, &curLastTS)
	if err == nil {
		exists = true
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	if !exists {
		name := u.Name
		if name == "" {
			name = u.ID
		}
		hasAvatar := 0
		if u.HasAvatar != nil && *u.HasAvatar {
			hasAvatar = 1
		}
		pinned, archived, muted := 0, 0, 0
		if u.IsPinned != nil {
			pinned = boolToInt(*u.IsPinned)
		}
		if u.IsArchived != nil {
			archived = boolToInt(*u.IsArchived)
		}
		if u.IsMuted != nil {
			muted = boolToInt(*u.IsMuted)
		}
		unread, mention := 0, 0
		if u.UnreadCount != nil {
			unread = *u.UnreadCount
		}
		if u.MentionCount != nil {
			mention = *u.MentionCount
		}
		var lastReadTS int64
		if u.LastReadTS != nil {
			lastReadTS = *u.LastReadTS
		}
		lastReadID := ""
		if u.LastReadID != nil {
			lastReadID = *u.LastReadID
		}
		readInbox := 0
		if u.ReadInboxMaxID != nil {
			readInbox = *u.ReadInboxMaxID
		}
		var lastTS int64
		if u.LastTS != nil {
			lastTS = *u.LastTS
		}
		_, err = tx.Exec(
			`INSERT INTO chats (id, network, name, is_group, has_avatar, is_pinned, is_archived, is_muted, unread_count, mention_count, last_ts, last_read_ts, last_read_id, read_inbox_max_id)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			u.ID, u.Network, name, boolToInt(u.IsGroup), hasAvatar, pinned, archived, muted, unread, mention, lastTS, lastReadTS, lastReadID, readInbox,
		)
		if err != nil {
			return err
		}
		return tx.Commit()
	}

	if u.Name != "" {
		curName = u.Name
	}
	if u.HasAvatar != nil {
		curHasAvatar = boolToInt(*u.HasAvatar)
	}
	if u.IsPinned != nil && (curLocalFlags&chatFlagPinned) == 0 {
		curPinned = boolToInt(*u.IsPinned)
	}
	if u.IsArchived != nil && (curLocalFlags&chatFlagArchived) == 0 {
		curArchived = boolToInt(*u.IsArchived)
	}
	if u.IsMuted != nil && (curLocalFlags&chatFlagMuted) == 0 {
		curMuted = boolToInt(*u.IsMuted)
	}
	if u.UnreadCount != nil {
		curUnread = *u.UnreadCount
	}
	if u.MentionCount != nil {
		curMention = *u.MentionCount
	}
	if u.LastReadTS != nil && *u.LastReadTS > curLastReadTS {
		curLastReadTS = *u.LastReadTS
	}
	if u.LastReadID != nil && *u.LastReadID != "" {
		curLastReadID = *u.LastReadID
	}
	if u.ReadInboxMaxID != nil && *u.ReadInboxMaxID > curReadInboxMaxID {
		curReadInboxMaxID = *u.ReadInboxMaxID
	}
	if u.LastTS != nil && *u.LastTS > curLastTS {
		curLastTS = *u.LastTS
	}

	_, err = tx.Exec(
		`UPDATE chats SET name=?, is_group=?, has_avatar=?, is_pinned=?, is_archived=?, is_muted=?, unread_count=?, mention_count=?, last_read_ts=?, last_read_id=?, read_inbox_max_id=?, last_ts=?
		 WHERE id=?`,
		curName, boolToInt(u.IsGroup), curHasAvatar, curPinned, curArchived, curMuted, curUnread, curMention, curLastReadTS, curLastReadID, curReadInboxMaxID, curLastTS, u.ID,
	)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) UpdateChatName(chatID, name string) (bool, error) {
	if chatID == "" || name == "" {
		return false, nil
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	res, err := s.db.Exec(`UPDATE chats SET name = ? WHERE id = ? AND name != ?`, name, chatID, name)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *Store) SetChatFlags(chatID string, pinned, archived, muted *bool) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	var curPinned, curArchived, curMuted, curLocalFlags int
	err := s.db.QueryRow(`SELECT is_pinned, is_archived, is_muted, local_flags FROM chats WHERE id = ?`, chatID).Scan(&curPinned, &curArchived, &curMuted, &curLocalFlags)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("chat not found: %s", chatID)
		}
		return err
	}
	if pinned != nil {
		curPinned = boolToInt(*pinned)
		curLocalFlags |= chatFlagPinned
	}
	if archived != nil {
		curArchived = boolToInt(*archived)
		curLocalFlags |= chatFlagArchived
	}
	if muted != nil {
		curMuted = boolToInt(*muted)
		curLocalFlags |= chatFlagMuted
	}
	_, err = s.db.Exec(`UPDATE chats SET is_pinned=?, is_archived=?, is_muted=?, local_flags=? WHERE id=?`, curPinned, curArchived, curMuted, curLocalFlags, chatID)
	return err
}

func (s *Store) GetChat(chatID string) (Chat, bool, error) {
	var c Chat
	var isGroup, hasAvatar, isPinned, isArchived, isMuted int
	labels, err := s.waAccountLabels()
	if err != nil {
		return Chat{}, false, err
	}
	err = s.db.QueryRow(
		`SELECT id, network, name, is_group, has_avatar, is_pinned, is_archived, is_muted, unread_count, mention_count, last_preview, last_ts, last_message_id
		 FROM chats WHERE id = ?`, chatID,
	).Scan(
		&c.ID, &c.Network, &c.Name, &isGroup, &hasAvatar, &isPinned, &isArchived, &isMuted,
		&c.UnreadCount, &c.MentionCount, &c.LastPreview, &c.LastTS, &c.LastMessageID,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Chat{}, false, nil
		}
		return Chat{}, false, err
	}
	c.IsGroup = isGroup != 0
	c.HasAvatar = hasAvatar != 0
	c.IsPinned = isPinned != 0
	c.IsArchived = isArchived != 0
	c.IsMuted = isMuted != 0
	fillChatAccount(&c, labels)
	return c, true, nil
}

func (s *Store) ListChats() ([]Chat, error) {
	labels, err := s.waAccountLabels()
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(
		`SELECT id, network, name, is_group, has_avatar, is_pinned, is_archived, is_muted, unread_count, mention_count, last_preview, last_ts, last_message_id
		 FROM chats ORDER BY is_pinned DESC, last_ts DESC, id ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Chat, 0)
	for rows.Next() {
		var c Chat
		var isGroup, hasAvatar, isPinned, isArchived, isMuted int
		if err := rows.Scan(
			&c.ID, &c.Network, &c.Name, &isGroup, &hasAvatar, &isPinned, &isArchived, &isMuted,
			&c.UnreadCount, &c.MentionCount, &c.LastPreview, &c.LastTS, &c.LastMessageID,
		); err != nil {
			return nil, err
		}
		c.IsGroup = isGroup != 0
		c.HasAvatar = hasAvatar != 0
		c.IsPinned = isPinned != 0
		c.IsArchived = isArchived != 0
		c.IsMuted = isMuted != 0
		fillChatAccount(&c, labels)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) GetChatAvatar(chatID string) (path, mime, photoID string, hasAvatar bool, err error) {
	var ha int
	err = s.db.QueryRow(`SELECT avatar_path, avatar_mime, avatar_photo_id, has_avatar FROM chats WHERE id = ?`, chatID).
		Scan(&path, &mime, &photoID, &ha)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", "", false, fmt.Errorf("chat not found: %s", chatID)
	}
	return path, mime, photoID, ha != 0, err
}

func (s *Store) SetChatAvatar(chatID, path, mime, photoID string, hasAvatar bool) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, err := s.db.Exec(
		`UPDATE chats SET avatar_path=?, avatar_mime=?, avatar_photo_id=?, has_avatar=? WHERE id=?`,
		path, mime, photoID, boolToInt(hasAvatar), chatID,
	)
	return err
}

func (s *Store) InvalidateChatAvatar(chatID string, hasAvatar bool) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, err := s.db.Exec(`UPDATE chats SET avatar_path='', avatar_mime='', has_avatar=? WHERE id=?`, boolToInt(hasAvatar), chatID)
	return err
}

func (s *Store) MergeWAChat(oldLIDChatID, newPNChatID string) (bool, error) {
	if oldLIDChatID == "" || newPNChatID == "" || oldLIDChatID == newPNChatID {
		return false, nil
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	var oldName string
	var oldPinned, oldArchived, oldMuted, oldUnread, oldMention int
	var oldLastReadTS int64
	var oldLastReadID string
	err = tx.QueryRow(
		`SELECT name, is_pinned, is_archived, is_muted, unread_count, mention_count, last_read_ts, last_read_id
		 FROM chats WHERE id = ?`, oldLIDChatID,
	).Scan(&oldName, &oldPinned, &oldArchived, &oldMuted, &oldUnread, &oldMention, &oldLastReadTS, &oldLastReadID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	var targetExists bool
	var targetName string
	var targetPinned, targetArchived, targetMuted, targetUnread, targetMention int
	var targetLastReadTS int64
	var targetLastReadID string
	err = tx.QueryRow(
		`SELECT name, is_pinned, is_archived, is_muted, unread_count, mention_count, last_read_ts, last_read_id
		 FROM chats WHERE id = ?`, newPNChatID,
	).Scan(&targetName, &targetPinned, &targetArchived, &targetMuted, &targetUnread, &targetMention, &targetLastReadTS, &targetLastReadID)
	if err == nil {
		targetExists = true
	} else if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}

	if !targetExists {
		_, err = tx.Exec(
			`INSERT INTO chats (id, network, name, is_group, has_avatar, is_pinned, is_archived, is_muted, unread_count, mention_count, last_read_ts, last_read_id)
			 VALUES (?, 'whatsapp', ?, 0, 1, ?, ?, ?, ?, ?, ?, ?)`,
			newPNChatID, oldName, oldPinned, oldArchived, oldMuted, oldUnread, oldMention, oldLastReadTS, oldLastReadID,
		)
		if err != nil {
			return false, err
		}
	} else {
		if targetName == "" || targetName == newPNChatID || strings.HasSuffix(targetName, "@lid") {
			if oldName != "" && oldName != oldLIDChatID && !strings.HasSuffix(oldName, "@lid") {
				targetName = oldName
			}
		}
		if oldPinned != 0 {
			targetPinned = 1
		}
		if oldArchived != 0 {
			targetArchived = 1
		}
		if oldMuted != 0 {
			targetMuted = 1
		}
		if oldLastReadTS > targetLastReadTS {
			targetLastReadTS = oldLastReadTS
			targetLastReadID = oldLastReadID
		}
		_, err = tx.Exec(
			`UPDATE chats SET name=?, is_pinned=?, is_archived=?, is_muted=?, last_read_ts=?, last_read_id=? WHERE id=?`,
			targetName, targetPinned, targetArchived, targetMuted, targetLastReadTS, targetLastReadID, newPNChatID,
		)
		if err != nil {
			return false, err
		}
	}

	if _, err = tx.Exec(
		`INSERT OR IGNORE INTO messages (
			chat_id, id, sender_id, sender_name, from_me, ts, sort_order, kind, text,
			media_json, media_meta, media_path, media_mime, thumb_path, thumb_mime,
			reply_to_json, edited, status, error, client_id, send_payload
		) SELECT
			?, id, sender_id, sender_name, from_me, ts, sort_order, kind, text,
			media_json, media_meta, media_path, media_mime, thumb_path, thumb_mime,
			reply_to_json, edited, status, error, client_id, send_payload
		FROM messages WHERE chat_id = ?`, newPNChatID, oldLIDChatID,
	); err != nil {
		return false, err
	}
	if _, err = tx.Exec(`DELETE FROM messages WHERE chat_id = ?`, oldLIDChatID); err != nil {
		return false, err
	}

	if _, err = tx.Exec(
		`INSERT OR IGNORE INTO reactions (chat_id, message_id, sender_id, key, mine, count)
		 SELECT ?, message_id, sender_id, key, mine, count FROM reactions WHERE chat_id = ?`,
		newPNChatID, oldLIDChatID,
	); err != nil {
		return false, err
	}
	if _, err = tx.Exec(`DELETE FROM reactions WHERE chat_id = ?`, oldLIDChatID); err != nil {
		return false, err
	}

	if _, err = tx.Exec(`DELETE FROM messages_fts WHERE chat_id IN (?, ?)`, oldLIDChatID, newPNChatID); err != nil {
		return false, err
	}
	type ftsRow struct {
		id        string
		kind      string
		text      string
		mediaJSON string
	}
	frows, err := tx.Query(
		`SELECT id, kind, text, media_json FROM messages WHERE chat_id = ? AND kind != 'deleted'`,
		newPNChatID,
	)
	if err != nil {
		return false, err
	}
	var toIndex []ftsRow
	for frows.Next() {
		var r ftsRow
		if err := frows.Scan(&r.id, &r.kind, &r.text, &r.mediaJSON); err != nil {
			_ = frows.Close()
			return false, err
		}
		toIndex = append(toIndex, r)
	}
	if err := frows.Close(); err != nil {
		return false, err
	}
	for _, r := range toIndex {
		if err := upsertFTSTx(tx, newPNChatID, r.id, r.kind, ftsIndexText(r.text, mediaFilenameFromJSON(r.mediaJSON))); err != nil {
			return false, err
		}
	}

	if _, err = tx.Exec(`DELETE FROM chats WHERE id = ?`, oldLIDChatID); err != nil {
		return false, err
	}

	if err = s.refreshChatSummaryTx(tx, newPNChatID); err != nil {
		return false, err
	}
	if err = s.recountWAUnreadTx(tx, newPNChatID); err != nil {
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func marshalMediaJSON(m *MediaInfo) string {
	if m == nil {
		return ""
	}
	b, err := json.Marshal(m)
	if err != nil {
		return ""
	}
	return string(b)
}

func marshalReplyToJSON(r *ReplyTo) string {
	if r == nil || r.ID == "" {
		return ""
	}
	b, err := json.Marshal(r)
	if err != nil {
		return ""
	}
	return string(b)
}

func mediaFilename(m *MediaInfo) string {
	if m == nil {
		return ""
	}
	return m.Filename
}

func mediaFilenameFromJSON(mediaJSON string) string {
	if mediaJSON == "" {
		return ""
	}
	var mi MediaInfo
	if json.Unmarshal([]byte(mediaJSON), &mi) != nil {
		return ""
	}
	return mi.Filename
}

func ftsIndexText(text, filename string) string {
	t := strings.TrimSpace(text)
	f := strings.TrimSpace(filename)
	if t == "" {
		return f
	}
	if f == "" || strings.Contains(strings.ToLower(t), strings.ToLower(f)) {
		return t
	}
	return t + " " + f
}

func upsertFTSTx(tx *sql.Tx, chatID, msgID, kind, text string) error {
	if _, err := tx.Exec(`DELETE FROM messages_fts WHERE chat_id = ? AND message_id = ?`, chatID, msgID); err != nil {
		return err
	}
	if kind != "deleted" && strings.TrimSpace(text) != "" {
		if _, err := tx.Exec(`INSERT INTO messages_fts (chat_id, message_id, text) VALUES (?, ?, ?)`, chatID, msgID, text); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) refreshChatSummaryTx(tx *sql.Tx, chatID string) error {
	var lastID, kind, text string
	var lastTS int64
	err := tx.QueryRow(
		`SELECT id, kind, text, ts FROM messages WHERE chat_id = ? ORDER BY ts DESC, sort_order DESC, id DESC LIMIT 1`,
		chatID,
	).Scan(&lastID, &kind, &text, &lastTS)
	if errors.Is(err, sql.ErrNoRows) {
		_, err = tx.Exec(`UPDATE chats SET last_preview='', last_ts=0, last_message_id='' WHERE id=?`, chatID)
		return err
	}
	if err != nil {
		return err
	}
	preview := BuildPreviewText(kind, text)
	_, err = tx.Exec(`UPDATE chats SET last_preview=?, last_ts=?, last_message_id=? WHERE id=?`, preview, lastTS, lastID, chatID)
	return err
}

func (s *Store) recountWAUnreadTx(tx *sql.Tx, chatID string) error {
	var lastReadTS int64
	err := tx.QueryRow(`SELECT last_read_ts FROM chats WHERE id = ?`, chatID).Scan(&lastReadTS)
	if err != nil {
		return err
	}
	var unread int
	err = tx.QueryRow(
		`SELECT COUNT(*) FROM messages WHERE chat_id = ? AND from_me = 0 AND kind != 'deleted' AND ts > ?`,
		chatID, lastReadTS,
	).Scan(&unread)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE chats SET unread_count = ? WHERE id = ?`, unread, chatID)
	return err
}

func (s *Store) UpsertMessage(m StoredMessage, isLiveIncoming, isMentioned bool) (bool, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(
		`INSERT OR IGNORE INTO chats (id, network, name, is_group, has_avatar) VALUES (?, ?, ?, 0, 0)`,
		m.ChatID, networkFromChatID(m.ChatID), m.ChatID,
	); err != nil {
		return false, err
	}

	var existingStatus, existingClientID, existingMediaPath, existingMediaMime, existingThumbPath, existingThumbMime string
	var existingEdited int
	err = tx.QueryRow(
		`SELECT status, client_id, media_path, media_mime, thumb_path, thumb_mime, edited FROM messages WHERE chat_id=? AND id=?`,
		m.ChatID, m.ID,
	).Scan(&existingStatus, &existingClientID, &existingMediaPath, &existingMediaMime, &existingThumbPath, &existingThumbMime, &existingEdited)
	existed := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}

	if existed {
		if m.ClientID == "" {
			m.ClientID = existingClientID
		}
		if m.MediaPath == "" {
			m.MediaPath = existingMediaPath
		}
		if m.MediaMime == "" {
			m.MediaMime = existingMediaMime
		}
		if m.ThumbPath == "" {
			m.ThumbPath = existingThumbPath
		}
		if m.ThumbMime == "" {
			m.ThumbMime = existingThumbMime
		}
		if existingEdited != 0 {
			m.Edited = true
		}
		if statusRank(existingStatus) > statusRank(m.Status) {
			m.Status = existingStatus
		}
	}

	mediaJSON := marshalMediaJSON(m.Media)
	replyJSON := marshalReplyToJSON(m.ReplyTo)

	_, err = tx.Exec(
		`INSERT INTO messages (
			chat_id, id, sender_id, sender_name, from_me, ts, sort_order, kind, text,
			media_json, media_meta, media_path, media_mime, thumb_path, thumb_mime,
			reply_to_json, edited, status, error, client_id, send_payload
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(chat_id, id) DO UPDATE SET
			sender_id=CASE WHEN excluded.sender_id != '' THEN excluded.sender_id ELSE messages.sender_id END,
			sender_name=CASE WHEN excluded.sender_name != '' THEN excluded.sender_name ELSE messages.sender_name END,
			from_me=excluded.from_me,
			ts=excluded.ts,
			sort_order=CASE WHEN excluded.sort_order != 0 THEN excluded.sort_order ELSE messages.sort_order END,
			kind=excluded.kind,
			text=excluded.text,
			media_json=CASE WHEN excluded.media_json != '' THEN excluded.media_json ELSE messages.media_json END,
			media_meta=CASE WHEN excluded.media_meta IS NOT NULL THEN excluded.media_meta ELSE messages.media_meta END,
			media_path=CASE WHEN excluded.media_path != '' THEN excluded.media_path ELSE messages.media_path END,
			media_mime=CASE WHEN excluded.media_mime != '' THEN excluded.media_mime ELSE messages.media_mime END,
			thumb_path=CASE WHEN excluded.thumb_path != '' THEN excluded.thumb_path ELSE messages.thumb_path END,
			thumb_mime=CASE WHEN excluded.thumb_mime != '' THEN excluded.thumb_mime ELSE messages.thumb_mime END,
			reply_to_json=CASE WHEN excluded.reply_to_json != '' THEN excluded.reply_to_json ELSE messages.reply_to_json END,
			edited=CASE WHEN excluded.edited != 0 THEN 1 ELSE messages.edited END,
			status=excluded.status,
			error=excluded.error,
			client_id=excluded.client_id`,
		m.ChatID, m.ID, m.SenderID, m.SenderName, boolToInt(m.FromMe), m.TS, m.SortOrder, m.Kind, m.Text,
		mediaJSON, m.MediaMeta, m.MediaPath, m.MediaMime, m.ThumbPath, m.ThumbMime,
		replyJSON, boolToInt(m.Edited), m.Status, m.Error, m.ClientID, m.SendPayload,
	)
	if err != nil {
		return false, err
	}

	if err = upsertFTSTx(tx, m.ChatID, m.ID, m.Kind, ftsIndexText(m.Text, mediaFilename(m.Media))); err != nil {
		return false, err
	}
	if err = s.refreshChatSummaryTx(tx, m.ChatID); err != nil {
		return false, err
	}

	if isLiveIncoming && !existed && !m.FromMe {
		if strings.HasPrefix(m.ChatID, "wa:") {
			if err = s.recountWAUnreadTx(tx, m.ChatID); err != nil {
				return false, err
			}
		} else {
			if _, err = tx.Exec(`UPDATE chats SET unread_count = unread_count + 1 WHERE id = ?`, m.ChatID); err != nil {
				return false, err
			}
		}
		if isMentioned {
			if _, err = tx.Exec(`UPDATE chats SET mention_count = mention_count + 1 WHERE id = ?`, m.ChatID); err != nil {
				return false, err
			}
		}
	}

	if err = tx.Commit(); err != nil {
		return false, err
	}
	return !existed, nil
}

func statusRank(st string) int {
	switch st {
	case "failed":
		return 1
	case "pending":
		return 2
	case "sent":
		return 3
	case "delivered":
		return 4
	case "read":
		return 5
	default:
		return 0
	}
}

func networkFromChatID(chatID string) string {
	if strings.HasPrefix(chatID, "wa:") {
		return NetworkWhatsApp
	}
	if strings.HasPrefix(chatID, "tg:") {
		return NetworkTelegram
	}
	return ""
}

func (s *Store) InsertPendingMessage(m StoredMessage) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(
		`INSERT OR IGNORE INTO chats (id, network, name, is_group, has_avatar) VALUES (?, ?, ?, 0, 0)`,
		m.ChatID, networkFromChatID(m.ChatID), m.ChatID,
	); err != nil {
		return err
	}

	mediaJSON := marshalMediaJSON(m.Media)
	replyJSON := marshalReplyToJSON(m.ReplyTo)
	_, err = tx.Exec(
		`INSERT INTO messages (
			chat_id, id, sender_id, sender_name, from_me, ts, sort_order, kind, text,
			media_json, media_meta, media_path, media_mime, thumb_path, thumb_mime,
			reply_to_json, edited, status, error, client_id, send_payload
		) VALUES (?, ?, ?, ?, 1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 'pending', '', ?, ?)
		ON CONFLICT(chat_id, id) DO UPDATE SET
			ts=excluded.ts, kind=excluded.kind, text=excluded.text, media_json=excluded.media_json,
			media_path=excluded.media_path, media_mime=excluded.media_mime,
			reply_to_json=excluded.reply_to_json, status='pending', error='', client_id=excluded.client_id, send_payload=excluded.send_payload`,
		m.ChatID, m.ID, m.SenderID, m.SenderName, m.TS, m.SortOrder, m.Kind, m.Text,
		mediaJSON, m.MediaMeta, m.MediaPath, m.MediaMime, m.ThumbPath, m.ThumbMime,
		replyJSON, m.ClientID, m.SendPayload,
	)
	if err != nil {
		return err
	}
	if err = upsertFTSTx(tx, m.ChatID, m.ID, m.Kind, ftsIndexText(m.Text, mediaFilename(m.Media))); err != nil {
		return err
	}
	if err = s.refreshChatSummaryTx(tx, m.ChatID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) PromotePendingMessage(chatID, clientID, realID string, realTS, sortOrder int64) (string, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()

	pendingID := "pending:" + clientID
	var curID, kind, text, mediaJSON string
	var curTS, curSort int64
	err = tx.QueryRow(
		`SELECT id, kind, text, media_json, ts, sort_order FROM messages WHERE chat_id = ? AND client_id = ? LIMIT 1`,
		chatID, clientID,
	).Scan(&curID, &kind, &text, &mediaJSON, &curTS, &curSort)
	if errors.Is(err, sql.ErrNoRows) {
		curID = pendingID
	} else if err != nil {
		return "", err
	}

	if realTS <= 0 {
		realTS = curTS
	}
	if sortOrder == 0 {
		sortOrder = curSort
	}

	var realExists bool
	var realStatus string
	err = tx.QueryRow(`SELECT status FROM messages WHERE chat_id = ? AND id = ?`, chatID, realID).Scan(&realStatus)
	if err == nil {
		realExists = true
	} else if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}

	if realExists && curID != realID {
		nextStatus := "sent"
		if statusRank(realStatus) > statusRank(nextStatus) {
			nextStatus = realStatus
		}
		if _, err = tx.Exec(
			`UPDATE messages SET client_id=?, status=?, error='', send_payload='' WHERE chat_id=? AND id=?`,
			clientID, nextStatus, chatID, realID,
		); err != nil {
			return "", err
		}
		if _, err = tx.Exec(`DELETE FROM messages WHERE chat_id=? AND id=?`, chatID, curID); err != nil {
			return "", err
		}
		if _, err = tx.Exec(`DELETE FROM messages_fts WHERE chat_id=? AND message_id=?`, chatID, curID); err != nil {
			return "", err
		}
	} else {
		if _, err = tx.Exec(
			`UPDATE messages SET id=?, ts=?, sort_order=?, status='sent', error='', send_payload='' WHERE chat_id=? AND id=?`,
			realID, realTS, sortOrder, chatID, curID,
		); err != nil {
			return "", err
		}
		if _, err = tx.Exec(`DELETE FROM messages_fts WHERE chat_id=? AND message_id=?`, chatID, curID); err != nil {
			return "", err
		}
		if err = upsertFTSTx(tx, chatID, realID, kind, ftsIndexText(text, mediaFilenameFromJSON(mediaJSON))); err != nil {
			return "", err
		}
	}

	if err = s.refreshChatSummaryTx(tx, chatID); err != nil {
		return "", err
	}
	if err = tx.Commit(); err != nil {
		return "", err
	}
	return realID, nil
}

func (s *Store) MarkPendingFailed(chatID, clientID, errMsg string) (string, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	var id string
	err := s.db.QueryRow(`SELECT id FROM messages WHERE chat_id = ? AND client_id = ? LIMIT 1`, chatID, clientID).Scan(&id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("pending message not found for client_id %s", clientID)
		}
		return "", err
	}
	_, err = s.db.Exec(`UPDATE messages SET status='failed', error=? WHERE chat_id=? AND id=?`, errMsg, chatID, id)
	return id, err
}

const pendingMessageColumns = `chat_id, id, sender_id, sender_name, from_me, ts, sort_order, kind, text,
	 media_json, media_path, media_mime, thumb_path, thumb_mime, reply_to_json, edited, status, error, client_id, send_payload`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanStoredMessage(sc rowScanner) (StoredMessage, error) {
	var m StoredMessage
	var fromMe, edited int
	var mediaJSON, replyJSON string
	if err := sc.Scan(
		&m.ChatID, &m.ID, &m.SenderID, &m.SenderName, &fromMe, &m.TS, &m.SortOrder, &m.Kind, &m.Text,
		&mediaJSON, &m.MediaPath, &m.MediaMime, &m.ThumbPath, &m.ThumbMime, &replyJSON, &edited, &m.Status, &m.Error, &m.ClientID, &m.SendPayload,
	); err != nil {
		return StoredMessage{}, err
	}
	m.FromMe = fromMe != 0
	m.Edited = edited != 0
	if mediaJSON != "" {
		var mi MediaInfo
		if json.Unmarshal([]byte(mediaJSON), &mi) == nil {
			m.Media = &mi
		}
	}
	if replyJSON != "" {
		var rt ReplyTo
		if json.Unmarshal([]byte(replyJSON), &rt) == nil {
			m.ReplyTo = &rt
		}
	}
	return m, nil
}

func (s *Store) GetPendingByClientID(chatID, clientID string) (StoredMessage, bool, error) {
	m, err := scanStoredMessage(s.db.QueryRow(
		`SELECT `+pendingMessageColumns+` FROM messages WHERE chat_id = ? AND client_id = ? LIMIT 1`, chatID, clientID,
	))
	if errors.Is(err, sql.ErrNoRows) && clientID != "" {
		m, err = scanStoredMessage(s.db.QueryRow(
			`SELECT `+pendingMessageColumns+` FROM messages WHERE client_id = ? LIMIT 1`, clientID,
		))
	}
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return StoredMessage{}, false, nil
		}
		return StoredMessage{}, false, err
	}
	return m, true, nil
}

func (s *Store) ListPending() ([]StoredMessage, error) {
	rows, err := s.db.Query(
		`SELECT ` + pendingMessageColumns + ` FROM messages
		 WHERE status = 'pending' AND client_id != '' ORDER BY ts ASC, id ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredMessage
	for rows.Next() {
		m, err := scanStoredMessage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) MarkPendingRetry(chatID, clientID, note string) (string, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	var id string
	err := s.db.QueryRow(`SELECT id FROM messages WHERE chat_id = ? AND client_id = ? LIMIT 1`, chatID, clientID).Scan(&id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	_, err = s.db.Exec(`UPDATE messages SET status='pending', error=? WHERE chat_id=? AND id=?`, note, chatID, id)
	return id, err
}

func (s *Store) ResetPendingForRetry(chatID, clientID string) (string, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	var id string
	err := s.db.QueryRow(
		`SELECT id FROM messages WHERE chat_id = ? AND client_id = ? AND status IN ('pending','failed') LIMIT 1`,
		chatID, clientID,
	).Scan(&id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("pending message not found")
		}
		return "", err
	}
	_, err = s.db.Exec(`UPDATE messages SET status='pending', error='' WHERE chat_id=? AND id=?`, chatID, id)
	return id, err
}

func (s *Store) CancelPending(chatID, clientID string) (string, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()

	var id string
	err = tx.QueryRow(`SELECT id FROM messages WHERE chat_id = ? AND client_id = ? AND status IN ('pending','failed') LIMIT 1`, chatID, clientID).Scan(&id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("pending message not found")
		}
		return "", err
	}
	if _, err = tx.Exec(`DELETE FROM messages WHERE chat_id=? AND id=?`, chatID, id); err != nil {
		return "", err
	}
	if _, err = tx.Exec(`DELETE FROM messages_fts WHERE chat_id=? AND message_id=?`, chatID, id); err != nil {
		return "", err
	}
	if err = s.refreshChatSummaryTx(tx, chatID); err != nil {
		return "", err
	}
	if err = tx.Commit(); err != nil {
		return "", err
	}
	return id, nil
}

var numericMentionPattern = regexp.MustCompile(`@(\d{5,})`)

func (s *Store) RepairTelegramMentions() (int, error) {
	return s.repairChatMentions("tg:", s.resolveNumberMentions)
}

func (s *Store) RepairWhatsAppMentions() (int, error) {
	return s.repairChatMentions("wa:", s.resolveWANumberMentions)
}

func (s *Store) repairChatMentions(prefix string, resolve func(string) string) (int, error) {
	rows, err := s.db.Query(`SELECT chat_id, id, kind, text FROM messages WHERE chat_id LIKE ? AND text LIKE '%@%'`, prefix+"%")
	if err != nil {
		return 0, err
	}
	type candidate struct {
		chatID string
		msgID  string
		kind   string
		text   string
	}
	candidates := make([]candidate, 0)
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.chatID, &c.msgID, &c.kind, &c.text); err != nil {
			_ = rows.Close()
			return 0, err
		}
		candidates = append(candidates, c)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, err
	}
	_ = rows.Close()

	type update struct {
		chatID string
		msgID  string
		kind   string
		text   string
	}
	updates := make([]update, 0)
	chats := make(map[string]bool)
	for _, c := range candidates {
		replaced := resolve(c.text)
		if replaced == c.text {
			continue
		}
		updates = append(updates, update{chatID: c.chatID, msgID: c.msgID, kind: c.kind, text: replaced})
		chats[c.chatID] = true
	}
	if len(updates) == 0 {
		return 0, nil
	}

	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	for _, u := range updates {
		if _, err := tx.Exec(`UPDATE messages SET text=? WHERE chat_id=? AND id=?`, u.text, u.chatID, u.msgID); err != nil {
			return 0, err
		}
		if err := upsertFTSTx(tx, u.chatID, u.msgID, u.kind, u.text); err != nil {
			return 0, err
		}
	}
	for chatID := range chats {
		if err := s.refreshChatSummaryTx(tx, chatID); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(updates), nil
}

func (s *Store) resolveNumberMentions(text string) string {
	return numericMentionPattern.ReplaceAllStringFunc(text, func(token string) string {
		raw := strings.TrimPrefix(token, "@")
		userID, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || userID == 0 {
			return token
		}
		_, name, _, _, _, _ := s.GetTGPeer(TGPeerUser, userID)
		name = cleanMentionName(name)
		if name == "" || name == raw {
			return token
		}
		if strings.HasPrefix(name, "@") {
			return name
		}
		return "@" + name
	})
}

func (s *Store) resolveWANumberMentions(text string) string {
	return numericMentionPattern.ReplaceAllStringFunc(text, func(token string) string {
		raw := strings.TrimPrefix(token, "@")
		if raw == "" {
			return token
		}
		for _, server := range []string{"s.whatsapp.net", "lid"} {
			name := cleanWAName(s.LookupSenderName("wa:", raw+"@"+server))
			if name != "" && name != raw {
				return "@" + name
			}
		}
		return token
	})
}

func (s *Store) LookupSenderName(chatPrefix, senderID string) string {
	if senderID == "" {
		return ""
	}
	var name string
	err := s.db.QueryRow(
		`SELECT sender_name FROM messages WHERE chat_id LIKE ? AND sender_id=? AND sender_name != '' ORDER BY ts DESC LIMIT 1`,
		chatPrefix+"%", senderID,
	).Scan(&name)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(name)
}

func cleanMentionName(names ...string) string {
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		switch name {
		case "", "-", "--", "—", "–", "~", ".", "?":
			continue
		}
		return name
	}
	return ""
}

func cleanWAName(name string) string {
	cleaned := cleanMentionName(name)
	if cleaned == "" || strings.Contains(cleaned, "@") {
		return ""
	}
	return cleaned
}

func (s *Store) EditMessage(chatID, msgID, newText string) (bool, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	var kind string
	err = tx.QueryRow(`SELECT kind FROM messages WHERE chat_id=? AND id=?`, chatID, msgID).Scan(&kind)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if _, err = tx.Exec(`UPDATE messages SET text=?, edited=1 WHERE chat_id=? AND id=?`, newText, chatID, msgID); err != nil {
		return false, err
	}
	if err = upsertFTSTx(tx, chatID, msgID, kind, newText); err != nil {
		return false, err
	}
	if err = s.refreshChatSummaryTx(tx, chatID); err != nil {
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) DeleteMessage(chatID, msgID string) (bool, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.Exec(
		`UPDATE messages SET kind='deleted', text='', media_json='', media_meta=NULL WHERE chat_id=? AND id=?`,
		chatID, msgID,
	)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return false, nil
	}
	if _, err = tx.Exec(`DELETE FROM messages_fts WHERE chat_id=? AND message_id=?`, chatID, msgID); err != nil {
		return false, err
	}
	if _, err = tx.Exec(`DELETE FROM reactions WHERE chat_id=? AND message_id=?`, chatID, msgID); err != nil {
		return false, err
	}
	if err = s.refreshChatSummaryTx(tx, chatID); err != nil {
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) PurgeChats(prefix string) ([]string, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	pattern := prefix + "%"
	scan := func(query string, args ...any) ([]string, error) {
		rows, err := tx.Query(query, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, rows.Err()
	}
	chatIDs, err := scan(`SELECT id FROM chats WHERE id LIKE ?`, pattern)
	if err != nil {
		return nil, err
	}
	files, err := scan(
		`SELECT avatar_path FROM chats WHERE id LIKE ? AND avatar_path != ''
		 UNION ALL SELECT media_path FROM messages WHERE chat_id LIKE ? AND media_path != ''
		 UNION ALL SELECT thumb_path FROM messages WHERE chat_id LIKE ? AND thumb_path != ''`,
		pattern, pattern, pattern,
	)
	if err != nil {
		return nil, err
	}
	payloads, err := scan(`SELECT send_payload FROM messages WHERE chat_id LIKE ? AND send_payload != ''`, pattern)
	if err != nil {
		return nil, err
	}
	stmts := []string{
		`DELETE FROM reactions WHERE chat_id LIKE ?`,
		`DELETE FROM messages_fts WHERE chat_id LIKE ?`,
		`DELETE FROM messages WHERE chat_id LIKE ?`,
		`DELETE FROM chats WHERE id LIKE ?`,
	}
	for _, stmt := range stmts {
		if _, err := tx.Exec(stmt, pattern); err != nil {
			return nil, err
		}
	}
	if prefix == "tg:" {
		if _, err := tx.Exec(`DELETE FROM tg_peers`); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	for _, path := range files {
		_ = os.Remove(path)
	}
	for _, payload := range payloads {
		removeUploadPayload(s.dataDir, payload)
	}
	return chatIDs, nil
}

func (s *Store) DeleteTGNonChannelMessages(msgIDs []int) (map[string][]string, error) {
	if len(msgIDs) == 0 {
		return nil, nil
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	affected := make(map[string][]string)
	for _, mid := range msgIDs {
		idStr := strconv.Itoa(mid)
		rows, err := tx.Query(
			`SELECT chat_id FROM messages WHERE (chat_id LIKE 'tg:user:%' OR chat_id LIKE 'tg:chat:%') AND id = ?`,
			idStr,
		)
		if err != nil {
			return nil, err
		}
		var chats []string
		for rows.Next() {
			var cid string
			if err := rows.Scan(&cid); err != nil {
				_ = rows.Close()
				return nil, err
			}
			chats = append(chats, cid)
		}
		_ = rows.Close()

		for _, cid := range chats {
			if _, err := tx.Exec(`UPDATE messages SET kind='deleted', text='', media_json='', media_meta=NULL WHERE chat_id=? AND id=?`, cid, idStr); err != nil {
				return nil, err
			}
			if _, err := tx.Exec(`DELETE FROM messages_fts WHERE chat_id=? AND message_id=?`, cid, idStr); err != nil {
				return nil, err
			}
			if _, err := tx.Exec(`DELETE FROM reactions WHERE chat_id=? AND message_id=?`, cid, idStr); err != nil {
				return nil, err
			}
			if err := s.refreshChatSummaryTx(tx, cid); err != nil {
				return nil, err
			}
			affected[cid] = append(affected[cid], idStr)
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return affected, nil
}

func (s *Store) UpdateWAReceipt(chatID string, msgIDs []string, status string) ([]string, error) {
	if len(msgIDs) == 0 {
		return nil, nil
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var updated []string
	targetRank := statusRank(status)
	for _, id := range msgIDs {
		var cur string
		err := tx.QueryRow(`SELECT status FROM messages WHERE chat_id=? AND id=? AND from_me=1`, chatID, id).Scan(&cur)
		if err != nil {
			continue
		}
		if statusRank(cur) < targetRank {
			if _, err := tx.Exec(`UPDATE messages SET status=? WHERE chat_id=? AND id=?`, status, chatID, id); err != nil {
				return nil, err
			}
			updated = append(updated, id)
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *Store) MarkTGReadOutbox(chatID string, maxID int) ([]string, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`UPDATE chats SET read_outbox_max_id = MAX(read_outbox_max_id, ?) WHERE id = ?`, maxID, chatID); err != nil {
		return nil, err
	}
	rows, err := tx.Query(
		`SELECT id FROM messages WHERE chat_id=? AND from_me=1 AND sort_order > 0 AND sort_order <= ? AND status IN ('', 'sent', 'delivered')`,
		chatID, maxID,
	)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	_ = rows.Close()

	if len(ids) > 0 {
		if _, err := tx.Exec(
			`UPDATE messages SET status='read' WHERE chat_id=? AND from_me=1 AND sort_order > 0 AND sort_order <= ? AND status IN ('', 'sent', 'delivered')`,
			chatID, maxID,
		); err != nil {
			return nil, err
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return ids, nil
}

func (s *Store) MarkTGReadInbox(chatID string, maxID int) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`UPDATE chats SET read_inbox_max_id = MAX(read_inbox_max_id, ?) WHERE id = ?`, maxID, chatID); err != nil {
		return err
	}
	var lastMsgID string
	var lastSort int64
	_ = tx.QueryRow(`SELECT id, sort_order FROM messages WHERE chat_id=? ORDER BY ts DESC, sort_order DESC, id DESC LIMIT 1`, chatID).Scan(&lastMsgID, &lastSort)
	if int64(maxID) >= lastSort && lastSort > 0 {
		_, err = tx.Exec(`UPDATE chats SET unread_count=0, mention_count=0, last_read_id=? WHERE id=?`, strconv.Itoa(maxID), chatID)
	} else {
		var unread int
		_ = tx.QueryRow(`SELECT COUNT(*) FROM messages WHERE chat_id=? AND from_me=0 AND kind != 'deleted' AND sort_order > ?`, chatID, maxID).Scan(&unread)
		_, err = tx.Exec(`UPDATE chats SET unread_count=?, mention_count=0, last_read_id=? WHERE id=?`, unread, strconv.Itoa(maxID), chatID)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) MarkChatRead(chatID, upToID string) (int64, []IncomingSenderMsg, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var prevReadTS int64
	var lastTS int64
	var lastMsgID string
	err = tx.QueryRow(`SELECT last_read_ts, last_ts, last_message_id FROM chats WHERE id = ?`, chatID).Scan(&prevReadTS, &lastTS, &lastMsgID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil, fmt.Errorf("chat not found: %s", chatID)
		}
		return 0, nil, err
	}

	targetTS := lastTS
	if upToID != "" {
		var msgTS int64
		if err := tx.QueryRow(`SELECT ts FROM messages WHERE chat_id=? AND id=?`, chatID, upToID).Scan(&msgTS); err == nil {
			targetTS = msgTS
		}
	} else {
		upToID = lastMsgID
	}

	rows, err := tx.Query(
		`SELECT id, sender_id, ts FROM messages WHERE chat_id=? AND from_me=0 AND kind != 'deleted' AND ts > ? AND ts <= ? ORDER BY ts ASC`,
		chatID, prevReadTS, targetTS,
	)
	if err != nil {
		return 0, nil, err
	}
	var unreadMsgs []IncomingSenderMsg
	for rows.Next() {
		var im IncomingSenderMsg
		if err := rows.Scan(&im.ID, &im.SenderID, &im.TS); err != nil {
			_ = rows.Close()
			return 0, nil, err
		}
		unreadMsgs = append(unreadMsgs, im)
	}
	_ = rows.Close()

	newReadTS := prevReadTS
	if targetTS > newReadTS {
		newReadTS = targetTS
	}
	if upToID == "" || upToID == lastMsgID || targetTS >= lastTS {
		if _, err := tx.Exec(`UPDATE chats SET unread_count=0, mention_count=0, last_read_ts=?, last_read_id=? WHERE id=?`, newReadTS, upToID, chatID); err != nil {
			return 0, nil, err
		}
	} else {
		if _, err := tx.Exec(`UPDATE chats SET mention_count=0, last_read_ts=?, last_read_id=? WHERE id=?`, newReadTS, upToID, chatID); err != nil {
			return 0, nil, err
		}
		if err := s.recountWAUnreadTx(tx, chatID); err != nil {
			return 0, nil, err
		}
	}

	if err = tx.Commit(); err != nil {
		return 0, nil, err
	}
	return newReadTS, unreadMsgs, nil
}

func (s *Store) SetWAReaction(chatID, msgID, senderID, key string, mine bool) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err = tx.Exec(`DELETE FROM reactions WHERE chat_id=? AND message_id=? AND sender_id=?`, chatID, msgID, senderID); err != nil {
		return err
	}
	if key != "" {
		if _, err = tx.Exec(
			`INSERT INTO reactions (chat_id, message_id, sender_id, key, mine, count) VALUES (?, ?, ?, ?, ?, 1)`,
			chatID, msgID, senderID, key, boolToInt(mine),
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) SetTGReactions(chatID, msgID string, rx []Reaction) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if err := setTGReactionsTx(tx, chatID, msgID, rx); err != nil {
		return err
	}
	return tx.Commit()
}

func setTGReactionsTx(tx *sql.Tx, chatID, msgID string, rx []Reaction) error {
	if _, err := tx.Exec(`DELETE FROM reactions WHERE chat_id=? AND message_id=? AND sender_id='__agg__'`, chatID, msgID); err != nil {
		return err
	}
	for _, r := range rx {
		if r.Key == "" || r.Count <= 0 {
			continue
		}
		if _, err := tx.Exec(
			`INSERT INTO reactions (chat_id, message_id, sender_id, key, mine, count) VALUES (?, ?, '__agg__', ?, ?, ?)`,
			chatID, msgID, r.Key, boolToInt(r.Mine), r.Count,
		); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) OwnWAReaction(chatID, msgID, senderID string) string {
	var key string
	_ = s.db.QueryRow(`SELECT key FROM reactions WHERE chat_id=? AND message_id=? AND sender_id=?`, chatID, msgID, senderID).Scan(&key)
	return key
}

func (s *Store) TGReactions(chatID, msgID string) ([]Reaction, error) {
	rows, err := s.db.Query(`SELECT key, count, mine FROM reactions WHERE chat_id=? AND message_id=? AND sender_id='__agg__'`, chatID, msgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Reaction
	for rows.Next() {
		var r Reaction
		var mine int
		if err := rows.Scan(&r.Key, &r.Count, &mine); err != nil {
			return nil, err
		}
		r.Mine = mine != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) OptimisticTGReaction(chatID, msgID, key string) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.Query(`SELECT key, count, mine FROM reactions WHERE chat_id=? AND message_id=? AND sender_id='__agg__'`, chatID, msgID)
	if err != nil {
		return err
	}
	var cur []Reaction
	for rows.Next() {
		var r Reaction
		var mineInt int
		if err := rows.Scan(&r.Key, &r.Count, &mineInt); err != nil {
			_ = rows.Close()
			return err
		}
		r.Mine = mineInt != 0
		cur = append(cur, r)
	}
	_ = rows.Close()

	var next []Reaction
	foundTarget := false
	for _, r := range cur {
		if r.Mine && r.Key != key {
			r.Mine = false
			r.Count--
		} else if r.Key == key && key != "" {
			foundTarget = true
			if !r.Mine {
				r.Mine = true
				r.Count++
			}
		}
		if r.Count > 0 {
			next = append(next, r)
		}
	}
	if key != "" && !foundTarget {
		next = append(next, Reaction{Key: key, Count: 1, Mine: true})
	}
	if err := setTGReactionsTx(tx, chatID, msgID, next); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) loadReactionsMap(chatID string, msgIDs []string) (map[string][]Reaction, error) {
	result := make(map[string][]Reaction)
	if len(msgIDs) == 0 {
		return result, nil
	}
	placeholders := make([]string, len(msgIDs))
	args := make([]any, 0, len(msgIDs)+1)
	args = append(args, chatID)
	for i, id := range msgIDs {
		placeholders[i] = "?"
		args = append(args, id)
	}
	query := fmt.Sprintf(
		`SELECT message_id, key, SUM(count) AS cnt, MAX(mine) AS mine
		 FROM reactions WHERE chat_id = ? AND message_id IN (%s)
		 GROUP BY message_id, key ORDER BY cnt DESC, key ASC`,
		strings.Join(placeholders, ","),
	)
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var mid, key string
		var cnt, mine int
		if err := rows.Scan(&mid, &key, &cnt, &mine); err != nil {
			return nil, err
		}
		result[mid] = append(result[mid], Reaction{
			Key:   key,
			Count: cnt,
			Mine:  mine != 0,
		})
	}
	return result, rows.Err()
}

func scanMessageRow(scan func(dest ...any) error) (Message, error) {
	var m Message
	var fromMe, edited int
	var mediaJSON, replyJSON string
	err := scan(
		&m.ID, &m.ChatID, &m.SenderID, &m.SenderName, &fromMe, &m.TS, &m.Kind, &m.Text,
		&mediaJSON, &replyJSON, &edited, &m.Status, &m.Error, &m.ClientID,
	)
	if err != nil {
		return Message{}, err
	}
	m.FromMe = fromMe != 0
	m.Edited = edited != 0
	if mediaJSON != "" {
		var mi MediaInfo
		if json.Unmarshal([]byte(mediaJSON), &mi) == nil {
			m.Media = &mi
		}
	}
	if replyJSON != "" {
		var rt ReplyTo
		if json.Unmarshal([]byte(replyJSON), &rt) == nil {
			m.ReplyTo = &rt
		}
	}
	return m, nil
}

func (s *Store) GetMessage(chatID, msgID string) (Message, bool, error) {
	row := s.db.QueryRow(
		`SELECT id, chat_id, sender_id, sender_name, from_me, ts, kind, text,
		 media_json, reply_to_json, edited, status, error, client_id
		 FROM messages WHERE chat_id = ? AND id = ?`, chatID, msgID,
	)
	m, err := scanMessageRow(row.Scan)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Message{}, false, nil
		}
		return Message{}, false, err
	}
	rxMap, err := s.loadReactionsMap(chatID, []string{msgID})
	if err != nil {
		return Message{}, false, err
	}
	if rx := rxMap[msgID]; len(rx) > 0 {
		m.Reactions = rx
	}
	return m, true, nil
}

func (s *Store) GetMessages(chatID, beforeID string, limit int) ([]Message, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 20000 {
		limit = 20000
	}

	var rows *sql.Rows
	var err error
	if beforeID != "" {
		var targetTS, targetSort int64
		err = s.db.QueryRow(
			`SELECT ts, sort_order FROM messages WHERE chat_id = ? AND id = ?`,
			chatID, beforeID,
		).Scan(&targetTS, &targetSort)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, fmt.Errorf("before_id not found: %s", beforeID)
			}
			return nil, err
		}
		rows, err = s.db.Query(
			`SELECT id, chat_id, sender_id, sender_name, from_me, ts, kind, text,
			 media_json, reply_to_json, edited, status, error, client_id
			 FROM messages
			 WHERE chat_id = ? AND (
				ts < ? OR
				(ts = ? AND sort_order < ?) OR
				(ts = ? AND sort_order = ? AND id < ?)
			 )
			 ORDER BY ts DESC, sort_order DESC, id DESC
			 LIMIT ?`,
			chatID, targetTS, targetTS, targetSort, targetTS, targetSort, beforeID, limit,
		)
	} else {
		rows, err = s.db.Query(
			`SELECT id, chat_id, sender_id, sender_name, from_me, ts, kind, text,
			 media_json, reply_to_json, edited, status, error, client_id
			 FROM messages
			 WHERE chat_id = ?
			 ORDER BY ts DESC, sort_order DESC, id DESC
			 LIMIT ?`,
			chatID, limit,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	desc := make([]Message, 0)
	ids := make([]string, 0)
	for rows.Next() {
		m, err := scanMessageRow(rows.Scan)
		if err != nil {
			return nil, err
		}
		desc = append(desc, m)
		ids = append(ids, m.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(desc) == 0 {
		return []Message{}, nil
	}

	rxMap, err := s.loadReactionsMap(chatID, ids)
	if err != nil {
		return nil, err
	}
	out := make([]Message, len(desc))
	for i := range desc {
		m := desc[len(desc)-1-i]
		if rx := rxMap[m.ID]; len(rx) > 0 {
			m.Reactions = rx
		}
		out[i] = m
	}
	return out, nil
}

func (s *Store) GetChatMedia(chatID, filter string, limit int) ([]Message, error) {
	if limit <= 0 {
		limit = 60
	}
	if limit > 200 {
		limit = 200
	}
	var clause string
	switch filter {
	case "media":
		clause = `kind IN ('image', 'video')`
	case "files":
		clause = `kind IN ('file', 'audio', 'voice')`
	case "links":
		clause = `kind = 'text' AND (instr(lower(text), 'http://') > 0 OR instr(lower(text), 'https://') > 0)`
	default:
		return nil, fmt.Errorf("unknown chat_media filter: %q", filter)
	}
	rows, err := s.db.Query(
		`SELECT id, chat_id, sender_id, sender_name, from_me, ts, kind, text,
		 media_json, reply_to_json, edited, status, error, client_id
		 FROM messages
		 WHERE chat_id = ? AND status != 'failed' AND kind != 'deleted' AND (`+clause+`)
		 ORDER BY ts DESC, sort_order DESC, id DESC
		 LIMIT ?`,
		chatID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Message, 0)
	ids := make([]string, 0)
	for rows.Next() {
		m, err := scanMessageRow(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
		ids = append(ids, m.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return []Message{}, nil
	}
	rxMap, err := s.loadReactionsMap(chatID, ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if rx := rxMap[out[i].ID]; len(rx) > 0 {
			out[i].Reactions = rx
		}
	}
	return out, nil
}

func (s *Store) GetMessagesByIDs(chatID string, ids []string) ([]Message, error) {
	if len(ids) == 0 {
		return []Message{}, nil
	}
	args := make([]any, 0, len(ids)+1)
	args = append(args, chatID)
	for _, id := range ids {
		args = append(args, id)
	}
	rows, err := s.db.Query(
		`SELECT id, chat_id, sender_id, sender_name, from_me, ts, kind, text,
		 media_json, reply_to_json, edited, status, error, client_id
		 FROM messages
		 WHERE chat_id = ? AND id IN (?`+strings.Repeat(",?", len(ids)-1)+`)
		 ORDER BY ts ASC, sort_order ASC, id ASC`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Message, 0, len(ids))
	found := make([]string, 0, len(ids))
	for rows.Next() {
		m, err := scanMessageRow(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
		found = append(found, m.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rxMap, err := s.loadReactionsMap(chatID, found)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if rx := rxMap[out[i].ID]; len(rx) > 0 {
			out[i].Reactions = rx
		}
	}
	return out, nil
}

func buildFTSQuery(text string) string {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return ""
	}
	var parts []string
	for _, f := range fields {
		hasAlnum := false
		for _, r := range f {
			if unicode.IsLetter(r) || unicode.IsNumber(r) {
				hasAlnum = true
				break
			}
		}
		if !hasAlnum {
			continue
		}
		escaped := strings.ReplaceAll(f, `"`, `""`)
		parts = append(parts, `"`+escaped+`"*`)
	}
	return strings.Join(parts, " ")
}

func (s *Store) SearchMessages(text, network string, limit int) ([]SearchHit, error) {
	return s.SearchMessagesPage(text, network, "", limit, 0)
}

func (s *Store) SearchMessagesPage(text, network, chatID string, limit, offset int) ([]SearchHit, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}
	ftsQ := buildFTSQuery(text)
	if ftsQ == "" {
		return []SearchHit{}, nil
	}

	labels, _ := s.waAccountLabels()

	rows, err := s.db.Query(
		`SELECT m.id, m.chat_id, m.sender_id, m.sender_name, m.from_me, m.ts, m.kind, m.text,
		 m.media_json, m.reply_to_json, m.edited, m.status, m.error, m.client_id,
		 COALESCE(c.name, m.chat_id), COALESCE(c.network, '')
		 FROM messages_fts f
		 JOIN messages m ON m.chat_id = f.chat_id AND m.id = f.message_id
		 LEFT JOIN chats c ON c.id = m.chat_id
		 WHERE messages_fts MATCH ? AND (? = '' OR c.network = ?) AND (? = '' OR m.chat_id = ?)
		 ORDER BY m.ts DESC, m.sort_order DESC, m.id DESC
		 LIMIT ? OFFSET ?`,
		ftsQ, network, network, chatID, chatID, limit, offset,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	hits := make([]SearchHit, 0)
	byChat := make(map[string][]string)
	for rows.Next() {
		var m Message
		var fromMe, edited int
		var mediaJSON, replyJSON, chatName, rowNetwork string
		if err := rows.Scan(
			&m.ID, &m.ChatID, &m.SenderID, &m.SenderName, &fromMe, &m.TS, &m.Kind, &m.Text,
			&mediaJSON, &replyJSON, &edited, &m.Status, &m.Error, &m.ClientID,
			&chatName, &rowNetwork,
		); err != nil {
			return nil, err
		}
		m.FromMe = fromMe != 0
		m.Edited = edited != 0
		if mediaJSON != "" {
			var mi MediaInfo
			if json.Unmarshal([]byte(mediaJSON), &mi) == nil {
				m.Media = &mi
			}
		}
		if replyJSON != "" {
			var rt ReplyTo
			if json.Unmarshal([]byte(replyJSON), &rt) == nil {
				m.ReplyTo = &rt
			}
		}
		if rowNetwork == "" {
			rowNetwork = networkFromChatID(m.ChatID)
		}
		var account, accountLabel string
		if parsed, perr := ParseChatID(m.ChatID); perr == nil {
			if parsed.Network == NetworkTelegram {
				accountLabel = "Telegram"
			} else {
				account = parsed.WAAccount
				accountLabel = labels[account]
				if accountLabel == "" {
					accountLabel = waAccountLabel("", "")
				}
			}
		}
		hits = append(hits, SearchHit{
			ChatID:       m.ChatID,
			ChatName:     chatName,
			Network:      rowNetwork,
			Account:      account,
			AccountLabel: accountLabel,
			Message:      m,
		})
		byChat[m.ChatID] = append(byChat[m.ChatID], m.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for chatID, ids := range byChat {
		rxMap, err := s.loadReactionsMap(chatID, ids)
		if err != nil {
			return nil, err
		}
		for i := range hits {
			if hits[i].ChatID == chatID {
				if rx := rxMap[hits[i].Message.ID]; len(rx) > 0 {
					hits[i].Message.Reactions = rx
				}
			}
		}
	}
	return hits, nil
}

func (s *Store) GetMessageMediaMeta(chatID, msgID string) (StoredMediaMeta, bool, error) {
	var out StoredMediaMeta
	var mediaJSON string
	err := s.db.QueryRow(
		`SELECT chat_id, id, kind, media_json, media_meta, media_path, media_mime, thumb_path, thumb_mime
		 FROM messages WHERE chat_id=? AND id=?`, chatID, msgID,
	).Scan(&out.ChatID, &out.ID, &out.Kind, &mediaJSON, &out.MediaMeta, &out.MediaPath, &out.MediaMime, &out.ThumbPath, &out.ThumbMime)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return StoredMediaMeta{}, false, nil
		}
		return StoredMediaMeta{}, false, err
	}
	if mediaJSON != "" {
		var mi MediaInfo
		if json.Unmarshal([]byte(mediaJSON), &mi) == nil {
			out.Media = &mi
		}
	}
	return out, true, nil
}

func (s *Store) SaveMessageMediaCache(chatID, msgID string, isThumb bool, path, mime string) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if isThumb {
		_, err := s.db.Exec(`UPDATE messages SET thumb_path=?, thumb_mime=? WHERE chat_id=? AND id=?`, path, mime, chatID, msgID)
		return err
	}
	_, err := s.db.Exec(`UPDATE messages SET media_path=?, media_mime=? WHERE chat_id=? AND id=?`, path, mime, chatID, msgID)
	return err
}

func (s *Store) UpdateMessageMediaMeta(chatID, msgID string, meta []byte) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, err := s.db.Exec(`UPDATE messages SET media_meta=? WHERE chat_id=? AND id=?`, meta, chatID, msgID)
	return err
}

func (s *Store) GetOldestMessageInfo(chatID, beforeID string) (id, senderID string, fromMe bool, ts int64, found bool, err error) {
	var fm int
	if beforeID != "" {
		err = s.db.QueryRow(
			`SELECT id, sender_id, from_me, ts FROM messages WHERE chat_id=? AND id=?`, chatID, beforeID,
		).Scan(&id, &senderID, &fm, &ts)
	} else {
		err = s.db.QueryRow(
			`SELECT id, sender_id, from_me, ts FROM messages WHERE chat_id=? ORDER BY ts ASC, sort_order ASC, id ASC LIMIT 1`, chatID,
		).Scan(&id, &senderID, &fm, &ts)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", false, 0, false, nil
	}
	if err != nil {
		return "", "", false, 0, false, err
	}
	return id, senderID, fm != 0, ts, true, nil
}

func (s *Store) UpsertTGPeer(kind TGPeerKind, peerID, accessHash int64, name string, photoID int64, dcID int, isMin bool) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	var curHash, curPhoto int64
	var curName string
	var curDC int
	err := s.db.QueryRow(
		`SELECT access_hash, name, photo_id, dc_id FROM tg_peers WHERE kind=? AND peer_id=?`,
		string(kind), peerID,
	).Scan(&curHash, &curName, &curPhoto, &curDC)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	if (!isMin && accessHash != 0) || curHash == 0 {
		if accessHash != 0 {
			curHash = accessHash
		}
	}
	if name != "" && (!isMin || curName == "") {
		curName = name
	}
	if !isMin {
		curPhoto = photoID
		if dcID != 0 {
			curDC = dcID
		}
	} else if curPhoto == 0 && photoID != 0 {
		curPhoto = photoID
		if dcID != 0 {
			curDC = dcID
		}
	}

	_, err = s.db.Exec(
		`INSERT INTO tg_peers (kind, peer_id, access_hash, name, photo_id, dc_id) VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(kind, peer_id) DO UPDATE SET
			access_hash=excluded.access_hash,
			name=excluded.name,
			photo_id=excluded.photo_id,
			dc_id=excluded.dc_id`,
		string(kind), peerID, curHash, curName, curPhoto, curDC,
	)
	return err
}

func (s *Store) GetTGPeer(kind TGPeerKind, peerID int64) (accessHash int64, name string, photoID int64, dcID int, found bool, err error) {
	err = s.db.QueryRow(
		`SELECT access_hash, name, photo_id, dc_id FROM tg_peers WHERE kind=? AND peer_id=?`,
		string(kind), peerID,
	).Scan(&accessHash, &name, &photoID, &dcID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", 0, 0, false, nil
	}
	if err != nil {
		return 0, "", 0, 0, false, err
	}
	return accessHash, name, photoID, dcID, true, nil
}

func (s *Store) ClearTGUpdateState() error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if _, err := s.db.Exec(`DELETE FROM tg_update_state`); err != nil {
		return err
	}
	_, err := s.db.Exec(`DELETE FROM tg_channel_pts`)
	return err
}

var (
	_ updates.StateStorage        = (*Store)(nil)
	_ updates.ChannelAccessHasher = (*Store)(nil)
	_ updates.UserAccessHasher    = (*Store)(nil)
)

func (s *Store) GetState(_ context.Context, userID int64) (updates.State, bool, error) {
	var st updates.State
	err := s.db.QueryRow(
		`SELECT pts, qts, date, seq FROM tg_update_state WHERE user_id = ?`, userID,
	).Scan(&st.Pts, &st.Qts, &st.Date, &st.Seq)
	if errors.Is(err, sql.ErrNoRows) {
		return updates.State{}, false, nil
	}
	if err != nil {
		return updates.State{}, false, err
	}
	return st, true, nil
}

func (s *Store) SetState(_ context.Context, userID int64, state updates.State) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(
		`INSERT INTO tg_update_state (user_id, pts, qts, date, seq) VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(user_id) DO UPDATE SET pts=excluded.pts, qts=excluded.qts, date=excluded.date, seq=excluded.seq`,
		userID, state.Pts, state.Qts, state.Date, state.Seq,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM tg_channel_pts WHERE user_id = ?`, userID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SetPts(_ context.Context, userID int64, pts int) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	res, err := s.db.Exec(`UPDATE tg_update_state SET pts = ? WHERE user_id = ?`, pts, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return errors.New("user update state not found")
	}
	return nil
}

func (s *Store) SetQts(_ context.Context, userID int64, qts int) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	res, err := s.db.Exec(`UPDATE tg_update_state SET qts = ? WHERE user_id = ?`, qts, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return errors.New("user update state not found")
	}
	return nil
}

func (s *Store) SetDate(_ context.Context, userID int64, date int) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	res, err := s.db.Exec(`UPDATE tg_update_state SET date = ? WHERE user_id = ?`, date, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return errors.New("user update state not found")
	}
	return nil
}

func (s *Store) SetSeq(_ context.Context, userID int64, seq int) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	res, err := s.db.Exec(`UPDATE tg_update_state SET seq = ? WHERE user_id = ?`, seq, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return errors.New("user update state not found")
	}
	return nil
}

func (s *Store) SetDateSeq(_ context.Context, userID int64, date, seq int) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	res, err := s.db.Exec(`UPDATE tg_update_state SET date = ?, seq = ? WHERE user_id = ?`, date, seq, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return errors.New("user update state not found")
	}
	return nil
}

func (s *Store) GetChannelPts(_ context.Context, userID, channelID int64) (int, bool, error) {
	var pts int
	err := s.db.QueryRow(`SELECT pts FROM tg_channel_pts WHERE user_id = ? AND channel_id = ?`, userID, channelID).Scan(&pts)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return pts, true, nil
}

func (s *Store) SetChannelPts(_ context.Context, userID, channelID int64, pts int) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, err := s.db.Exec(
		`INSERT INTO tg_channel_pts (user_id, channel_id, pts) VALUES (?, ?, ?)
		 ON CONFLICT(user_id, channel_id) DO UPDATE SET pts=excluded.pts`,
		userID, channelID, pts,
	)
	return err
}

func (s *Store) ForEachChannels(ctx context.Context, userID int64, f func(ctx context.Context, channelID int64, pts int) error) error {
	rows, err := s.db.Query(`SELECT channel_id, pts FROM tg_channel_pts WHERE user_id = ?`, userID)
	if err != nil {
		return err
	}
	type chPts struct {
		id  int64
		pts int
	}
	var list []chPts
	for rows.Next() {
		var item chPts
		if err := rows.Scan(&item.id, &item.pts); err != nil {
			_ = rows.Close()
			return err
		}
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()

	sort.Slice(list, func(i, j int) bool { return list[i].id < list[j].id })
	for _, item := range list {
		if err := f(ctx, item.id, item.pts); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) GetTGOutboxMaxID(chatID string) int {
	var outboxMax int
	_ = s.db.QueryRow(`SELECT read_outbox_max_id FROM chats WHERE id = ?`, chatID).Scan(&outboxMax)
	return outboxMax
}

func (s *Store) SetChannelAccessHash(_ context.Context, _, channelID, accessHash int64) error {
	return s.UpsertTGPeer(TGPeerChannel, channelID, accessHash, "", 0, 0, false)
}

func (s *Store) GetChannelAccessHash(_ context.Context, _, channelID int64) (int64, bool, error) {
	hash, _, _, _, found, err := s.GetTGPeer(TGPeerChannel, channelID)
	if err != nil || !found || hash == 0 {
		return 0, false, err
	}
	return hash, true, nil
}

func (s *Store) SetUserAccessHash(_ context.Context, _, targetUserID, accessHash int64) error {
	return s.UpsertTGPeer(TGPeerUser, targetUserID, accessHash, "", 0, 0, false)
}

func (s *Store) GetUserAccessHash(_ context.Context, _, targetUserID int64) (int64, bool, error) {
	hash, _, _, _, found, err := s.GetTGPeer(TGPeerUser, targetUserID)
	if err != nil || !found || hash == 0 {
		return 0, false, err
	}
	return hash, true, nil
}

type DiagnosticsInfo struct {
	SchemaVersion int `json:"schema_version"`
	Chats         int `json:"chats"`
	Messages      int `json:"messages"`
	Pending       int `json:"pending"`
}

func (s *Store) Diagnostics() (DiagnosticsInfo, error) {
	info := DiagnosticsInfo{}
	version, err := s.userVersion()
	if err != nil {
		return info, err
	}
	info.SchemaVersion = version
	for _, row := range []struct {
		query string
		dest  *int
	}{
		{`SELECT COUNT(*) FROM chats`, &info.Chats},
		{`SELECT COUNT(*) FROM messages`, &info.Messages},
		{`SELECT COUNT(*) FROM messages WHERE status = 'pending' AND client_id != ''`, &info.Pending},
	} {
		if err := s.db.QueryRow(row.query).Scan(row.dest); err != nil {
			return info, err
		}
	}
	return info, nil
}

type CacheInfo struct {
	MediaBytes  int64 `json:"media_bytes"`
	AvatarBytes int64 `json:"avatar_bytes"`
	Files       int   `json:"files"`
}

func (s *Store) CacheInfo() (CacheInfo, error) {
	var info CacheInfo
	for _, dir := range []string{"media", "avatars"} {
		used, files, err := dirUsage(filepath.Join(s.dataDir, dir))
		if err != nil {
			return CacheInfo{}, err
		}
		info.Files += files
		if dir == "media" {
			info.MediaBytes = used
		} else {
			info.AvatarBytes = used
		}
	}
	return info, nil
}

func dirUsage(dir string) (int64, int, error) {
	var used int64
	var files int
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		if entry.IsDir() {
			return nil
		}
		info, ierr := entry.Info()
		if ierr != nil {
			if errors.Is(ierr, os.ErrNotExist) {
				return nil
			}
			return ierr
		}
		used += info.Size()
		files++
		return nil
	})
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return 0, 0, err
	}
	return used, files, nil
}

type mediaCacheEntry struct {
	chatID  string
	msgID   string
	ts      int64
	paths   []string
	columns []string
	size    int64
	missing bool
}

func (s *Store) PruneMediaCache(capBytes int64) (int64, error) {
	rows, err := s.db.Query(
		`SELECT chat_id, id, ts, media_path, media_mime, thumb_path, thumb_mime FROM messages
		 WHERE media_path != '' OR thumb_path != '' ORDER BY ts ASC, sort_order ASC, id ASC`,
	)
	if err != nil {
		return 0, err
	}
	var entries []mediaCacheEntry
	var total int64
	for rows.Next() {
		var e mediaCacheEntry
		var mediaPath, mediaMime, thumbPath, thumbMime string
		if err := rows.Scan(&e.chatID, &e.msgID, &e.ts, &mediaPath, &mediaMime, &thumbPath, &thumbMime); err != nil {
			_ = rows.Close()
			return 0, err
		}
		add := func(path, pathCol, mimeCol string) {
			if path == "" {
				return
			}
			e.paths = append(e.paths, path)
			e.columns = append(e.columns, pathCol, mimeCol)
			info, serr := os.Stat(path)
			if serr != nil {
				e.missing = true
				return
			}
			e.size += info.Size()
		}
		add(mediaPath, "media_path", "media_mime")
		add(thumbPath, "thumb_path", "thumb_mime")
		if len(e.paths) > 0 {
			entries = append(entries, e)
			total += e.size
		}
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	var evict []mediaCacheEntry
	for _, e := range entries {
		if total <= capBytes && !e.missing {
			continue
		}
		evict = append(evict, e)
		total -= e.size
	}
	if len(evict) == 0 {
		return 0, nil
	}
	if err := s.clearMediaColumns(evict); err != nil {
		return 0, err
	}

	var freed int64
	for _, e := range evict {
		for _, path := range e.paths {
			info, serr := os.Stat(path)
			if serr != nil {
				continue
			}
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return freed, err
			}
			freed += info.Size()
		}
	}
	return freed, nil
}

func (s *Store) clearMediaColumns(entries []mediaCacheEntry) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, e := range entries {
		for i, path := range e.paths {
			pathCol, mimeCol := e.columns[2*i], e.columns[2*i+1]
			if _, err := tx.Exec(
				`UPDATE messages SET `+pathCol+`='', `+mimeCol+`='' WHERE chat_id=? AND id=? AND `+pathCol+`=?`,
				e.chatID, e.msgID, path,
			); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func (s *Store) ClearMediaCache() (int64, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	var freed int64
	for _, dir := range []string{"media", "avatars"} {
		root := filepath.Join(s.dataDir, dir)
		err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					return nil
				}
				return err
			}
			if entry.IsDir() {
				return nil
			}
			info, ierr := entry.Info()
			if ierr != nil {
				return nil
			}
			if rerr := os.Remove(path); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
				return rerr
			}
			freed += info.Size()
			return nil
		})
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return freed, err
		}
	}
	for _, stmt := range []string{
		`UPDATE messages SET media_path='', media_mime='' WHERE media_path != ''`,
		`UPDATE messages SET thumb_path='', thumb_mime='' WHERE thumb_path != ''`,
		`UPDATE chats SET avatar_path='', avatar_mime='' WHERE avatar_path != ''`,
	} {
		if _, err := s.db.Exec(stmt); err != nil {
			return freed, err
		}
	}
	return freed, nil
}

func (s *Store) GetMessagesAround(chatID, msgID string, limit int) ([]Message, error) {
	if limit <= 0 {
		limit = 40
	}
	if limit > 500 {
		limit = 500
	}
	var targetTS, targetSort int64
	err := s.db.QueryRow(
		`SELECT ts, sort_order FROM messages WHERE chat_id = ? AND id = ?`, chatID, msgID,
	).Scan(&targetTS, &targetSort)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("message not found: %s", msgID)
		}
		return nil, err
	}

	half := limit / 2
	before, err := s.GetMessages(chatID, msgID, half)
	if err != nil {
		return nil, err
	}
	target, ok, err := s.GetMessage(chatID, msgID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("message not found: %s", msgID)
	}

	afterLimit := limit - half
	if afterLimit < 1 {
		afterLimit = 1
	}
	rows, err := s.db.Query(
		`SELECT id, chat_id, sender_id, sender_name, from_me, ts, kind, text,
		 media_json, reply_to_json, edited, status, error, client_id
		 FROM messages
		 WHERE chat_id = ? AND (
			ts > ? OR
			(ts = ? AND sort_order > ?) OR
			(ts = ? AND sort_order = ? AND id > ?)
		 )
		 ORDER BY ts ASC, sort_order ASC, id ASC
		 LIMIT ?`,
		chatID, targetTS, targetTS, targetSort, targetTS, targetSort, msgID, afterLimit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	after := make([]Message, 0)
	ids := []string{target.ID}
	for rows.Next() {
		m, err := scanMessageRow(rows.Scan)
		if err != nil {
			return nil, err
		}
		after = append(after, m)
		ids = append(ids, m.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rxMap, err := s.loadReactionsMap(chatID, ids)
	if err != nil {
		return nil, err
	}
	if rx := rxMap[target.ID]; len(rx) > 0 {
		target.Reactions = rx
	}
	out := make([]Message, 0, len(before)+1+len(after))
	out = append(out, before...)
	out = append(out, target)
	for _, m := range after {
		if rx := rxMap[m.ID]; len(rx) > 0 {
			m.Reactions = rx
		}
		out = append(out, m)
	}
	return out, nil
}
