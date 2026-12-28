package leaf

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	_ "modernc.org/sqlite"
)

type RootRow struct {
	RootPub    []byte
	SealedPriv []byte
	Label      string
	CreatedMs  int64
}

type LeafRow struct {
	LeafPub      []byte
	RootPub      []byte
	AgreementPub []byte
	SealedSign   []byte
	SealedAgree  []byte
	Label        string
	DisplayName  string
	Revision     uint64
	CreatedMs    int64
}

type ServerRow struct {
	ServerID   string
	ServerPub  []byte
	HostServer string
	WSURL      string
	RootPub    []byte
	CreatedMs  int64
}

type ChannelRow struct {
	ServerID   string
	ChannelID  [16]byte
	HostServer string
	Slug       string
	Kind       string
	Title      string
	LeafPub    []byte
	LastSeq    uint64
}

type MessageRow struct {
	ServerID     string
	ChannelID    [16]byte
	MessageID    [16]byte
	ChannelSeq   uint64
	ServerTimeMs int64
	SenderLeaf   []byte
	TargetLeaf   []byte
	Kind         string
	Text         string
	RawSigned    []byte
	Retracted    bool
}

type DMKeyRow struct {
	ServerID     string
	ChannelID    [16]byte
	SealedKey    []byte
	PeerLeaf     []byte
	PeerAgreePub []byte
	State        string
}

type ContactRow struct {
	LeafPub       []byte
	ServerPub     []byte
	DisplayName   string
	CosignedBytes []byte
	ProfileBytes  []byte
	Note          string
	CreatedMs     int64
}

type localStore struct {
	db *sql.DB
}

func openLocalStore(ctx context.Context, dsn string) (*localStore, error) {
	fullDSN := dsn
	if !strings.Contains(fullDSN, "_pragma=") {
		sep := "?"
		if strings.Contains(fullDSN, "?") {
			sep = "&"
		}
		fullDSN = fullDSN + sep + DefaultSQLitePragmas
	}
	db, err := sql.Open("sqlite", fullDSN)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &localStore{db: db}
	if err := s.migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *localStore) Close() error {
	return s.db.Close()
}

func (s *localStore) migrate(ctx context.Context) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS vault_meta (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			salt BLOB,
			checker BLOB NOT NULL
		) STRICT`,
		`CREATE TABLE IF NOT EXISTS root_identities (
			root_pub BLOB PRIMARY KEY,
			sealed_priv BLOB NOT NULL,
			label TEXT NOT NULL,
			created_ms INTEGER NOT NULL
		) STRICT`,
		`CREATE TABLE IF NOT EXISTS leaf_identities (
			leaf_pub BLOB PRIMARY KEY,
			root_pub BLOB NOT NULL REFERENCES root_identities(root_pub),
			agreement_pub BLOB NOT NULL,
			sealed_sign BLOB NOT NULL,
			sealed_agree BLOB NOT NULL,
			label TEXT NOT NULL,
			display_name TEXT NOT NULL,
			revision INTEGER NOT NULL DEFAULT 0,
			created_ms INTEGER NOT NULL
		) STRICT`,
		`CREATE TABLE IF NOT EXISTS server_bindings (
			server_id TEXT PRIMARY KEY,
			server_pub BLOB NOT NULL,
			host_server TEXT NOT NULL,
			ws_url TEXT NOT NULL,
			root_pub BLOB NOT NULL REFERENCES root_identities(root_pub),
			created_ms INTEGER NOT NULL
		) STRICT`,
		`CREATE TABLE IF NOT EXISTS channels (
			server_id TEXT NOT NULL REFERENCES server_bindings(server_id) ON DELETE CASCADE,
			channel_id BLOB NOT NULL,
			host_server TEXT NOT NULL,
			slug TEXT NOT NULL,
			kind TEXT NOT NULL,
			title TEXT NOT NULL,
			leaf_pub BLOB NOT NULL REFERENCES leaf_identities(leaf_pub),
			last_seq INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (server_id, channel_id)
		) STRICT`,
		`CREATE TABLE IF NOT EXISTS messages (
			server_id TEXT NOT NULL,
			channel_id BLOB NOT NULL,
			message_id BLOB NOT NULL,
			channel_seq INTEGER NOT NULL,
			server_time_ms INTEGER NOT NULL,
			sender_leaf BLOB NOT NULL,
			target_leaf BLOB,
			kind TEXT NOT NULL,
			text TEXT NOT NULL,
			raw_signed BLOB NOT NULL,
			retracted INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (server_id, channel_id, message_id)
		) STRICT`,
		`CREATE INDEX IF NOT EXISTS idx_leaf_messages_seq ON messages(server_id, channel_id, channel_seq)`,
		`CREATE TABLE IF NOT EXISTS dm_keys (
			server_id TEXT NOT NULL,
			channel_id BLOB NOT NULL,
			sealed_key BLOB,
			peer_leaf BLOB NOT NULL,
			peer_agree_pub BLOB,
			state TEXT NOT NULL,
			PRIMARY KEY (server_id, channel_id)
		) STRICT`,
		`CREATE TABLE IF NOT EXISTS contacts (
			leaf_pub BLOB PRIMARY KEY,
			server_pub BLOB NOT NULL,
			display_name TEXT NOT NULL,
			cosigned_bytes BLOB NOT NULL,
			profile_bytes BLOB,
			note TEXT NOT NULL,
			created_ms INTEGER NOT NULL
		) STRICT`,
		`CREATE TABLE IF NOT EXISTS leaf_mutes (
			leaf_pub BLOB PRIMARY KEY,
			created_ms INTEGER NOT NULL
		) STRICT`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func (s *localStore) getVaultMeta(ctx context.Context) ([]byte, []byte, error) {
	var salt, checker []byte
	err := s.db.QueryRowContext(ctx, `SELECT salt, checker FROM vault_meta WHERE id = 1`).Scan(&salt, &checker)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrNotFound
	}
	return salt, checker, err
}

func (s *localStore) putVaultMeta(ctx context.Context, salt, checker []byte) error {
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO vault_meta (id, salt, checker) VALUES (1, ?, ?)
		 ON CONFLICT (id) DO UPDATE SET salt = EXCLUDED.salt, checker = EXCLUDED.checker`,
		salt, checker,
	)
	return err
}

func (s *localStore) insertRoot(ctx context.Context, r RootRow) error {
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO root_identities (root_pub, sealed_priv, label, created_ms) VALUES (?, ?, ?, ?)`,
		r.RootPub, r.SealedPriv, r.Label, r.CreatedMs,
	)
	return err
}

func (s *localStore) getRoot(ctx context.Context, rootPub []byte) (RootRow, error) {
	var r RootRow
	err := s.db.QueryRowContext(
		ctx,
		`SELECT root_pub, sealed_priv, label, created_ms FROM root_identities WHERE root_pub = ?`,
		rootPub,
	).Scan(&r.RootPub, &r.SealedPriv, &r.Label, &r.CreatedMs)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

func (s *localStore) listRoots(ctx context.Context) ([]RootRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT root_pub, sealed_priv, label, created_ms FROM root_identities ORDER BY created_ms ASC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []RootRow
	for rows.Next() {
		var r RootRow
		if err := rows.Scan(&r.RootPub, &r.SealedPriv, &r.Label, &r.CreatedMs); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *localStore) insertLeaf(ctx context.Context, l LeafRow) error {
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO leaf_identities (leaf_pub, root_pub, agreement_pub, sealed_sign, sealed_agree, label, display_name, revision, created_ms)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		l.LeafPub, l.RootPub, l.AgreementPub, l.SealedSign, l.SealedAgree, l.Label, l.DisplayName, int64(l.Revision), l.CreatedMs,
	)
	return err
}

func (s *localStore) getLeaf(ctx context.Context, leafPub []byte) (LeafRow, error) {
	var l LeafRow
	var rev int64
	err := s.db.QueryRowContext(
		ctx,
		`SELECT leaf_pub, root_pub, agreement_pub, sealed_sign, sealed_agree, label, display_name, revision, created_ms
		 FROM leaf_identities WHERE leaf_pub = ?`,
		leafPub,
	).Scan(&l.LeafPub, &l.RootPub, &l.AgreementPub, &l.SealedSign, &l.SealedAgree, &l.Label, &l.DisplayName, &rev, &l.CreatedMs)
	if errors.Is(err, sql.ErrNoRows) {
		return l, ErrNotFound
	}
	l.Revision = uint64(rev)
	return l, err
}

func (s *localStore) updateLeafProfile(ctx context.Context, leafPub []byte, displayName string, rev uint64) error {
	_, err := s.db.ExecContext(
		ctx,
		`UPDATE leaf_identities SET display_name = ?, revision = ? WHERE leaf_pub = ?`,
		displayName, int64(rev), leafPub,
	)
	return err
}

func (s *localStore) listLeaves(ctx context.Context) ([]LeafRow, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT leaf_pub, root_pub, agreement_pub, sealed_sign, sealed_agree, label, display_name, revision, created_ms
		 FROM leaf_identities ORDER BY created_ms ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []LeafRow
	for rows.Next() {
		var l LeafRow
		var rev int64
		if err := rows.Scan(&l.LeafPub, &l.RootPub, &l.AgreementPub, &l.SealedSign, &l.SealedAgree, &l.Label, &l.DisplayName, &rev, &l.CreatedMs); err != nil {
			return nil, err
		}
		l.Revision = uint64(rev)
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *localStore) upsertServer(ctx context.Context, srv ServerRow) error {
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO server_bindings (server_id, server_pub, host_server, ws_url, root_pub, created_ms)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT (server_id) DO UPDATE SET
		   server_pub = EXCLUDED.server_pub,
		   host_server = EXCLUDED.host_server,
		   ws_url = EXCLUDED.ws_url,
		   root_pub = EXCLUDED.root_pub`,
		srv.ServerID, srv.ServerPub, srv.HostServer, srv.WSURL, srv.RootPub, srv.CreatedMs,
	)
	return err
}

func (s *localStore) getServer(ctx context.Context, serverID string) (ServerRow, error) {
	var srv ServerRow
	err := s.db.QueryRowContext(
		ctx,
		`SELECT server_id, server_pub, host_server, ws_url, root_pub, created_ms FROM server_bindings WHERE server_id = ?`,
		serverID,
	).Scan(&srv.ServerID, &srv.ServerPub, &srv.HostServer, &srv.WSURL, &srv.RootPub, &srv.CreatedMs)
	if errors.Is(err, sql.ErrNoRows) {
		return srv, ErrNotFound
	}
	return srv, err
}

func (s *localStore) listServers(ctx context.Context) ([]ServerRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT server_id, server_pub, host_server, ws_url, root_pub, created_ms FROM server_bindings ORDER BY created_ms ASC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []ServerRow
	for rows.Next() {
		var srv ServerRow
		if err := rows.Scan(&srv.ServerID, &srv.ServerPub, &srv.HostServer, &srv.WSURL, &srv.RootPub, &srv.CreatedMs); err != nil {
			return nil, err
		}
		out = append(out, srv)
	}
	return out, rows.Err()
}

func (s *localStore) upsertChannel(ctx context.Context, ch ChannelRow) error {
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO channels (server_id, channel_id, host_server, slug, kind, title, leaf_pub, last_seq)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT (server_id, channel_id) DO UPDATE SET
		   host_server = EXCLUDED.host_server,
		   slug = EXCLUDED.slug,
		   kind = EXCLUDED.kind,
		   title = EXCLUDED.title,
		   leaf_pub = EXCLUDED.leaf_pub,
		   last_seq = MAX(channels.last_seq, EXCLUDED.last_seq)`,
		ch.ServerID, ch.ChannelID[:], ch.HostServer, ch.Slug, ch.Kind, ch.Title, ch.LeafPub, int64(ch.LastSeq),
	)
	return err
}

func (s *localStore) getChannel(ctx context.Context, serverID string, channelID [16]byte) (ChannelRow, error) {
	var ch ChannelRow
	var rawID []byte
	var lastSeq int64
	err := s.db.QueryRowContext(
		ctx,
		`SELECT server_id, channel_id, host_server, slug, kind, title, leaf_pub, last_seq
		 FROM channels WHERE server_id = ? AND channel_id = ?`,
		serverID, channelID[:],
	).Scan(&ch.ServerID, &rawID, &ch.HostServer, &ch.Slug, &ch.Kind, &ch.Title, &ch.LeafPub, &lastSeq)
	if errors.Is(err, sql.ErrNoRows) {
		return ch, ErrNotFound
	}
	copy(ch.ChannelID[:], rawID)
	ch.LastSeq = uint64(lastSeq)
	return ch, err
}

func (s *localStore) listChannels(ctx context.Context, serverID string) ([]ChannelRow, error) {
	var rows *sql.Rows
	var err error
	if serverID == "" {
		rows, err = s.db.QueryContext(ctx, `SELECT server_id, channel_id, host_server, slug, kind, title, leaf_pub, last_seq FROM channels ORDER BY slug ASC`)
	} else {
		rows, err = s.db.QueryContext(ctx, `SELECT server_id, channel_id, host_server, slug, kind, title, leaf_pub, last_seq FROM channels WHERE server_id = ? ORDER BY slug ASC`, serverID)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []ChannelRow
	for rows.Next() {
		var ch ChannelRow
		var rawID []byte
		var lastSeq int64
		if err := rows.Scan(&ch.ServerID, &rawID, &ch.HostServer, &ch.Slug, &ch.Kind, &ch.Title, &ch.LeafPub, &lastSeq); err != nil {
			return nil, err
		}
		copy(ch.ChannelID[:], rawID)
		ch.LastSeq = uint64(lastSeq)
		out = append(out, ch)
	}
	return out, rows.Err()
}

func (s *localStore) updateChannelSeq(ctx context.Context, serverID string, channelID [16]byte, seq uint64) error {
	_, err := s.db.ExecContext(
		ctx,
		`UPDATE channels SET last_seq = MAX(last_seq, ?) WHERE server_id = ? AND channel_id = ?`,
		int64(seq), serverID, channelID[:],
	)
	return err
}

func (s *localStore) insertMessageDedup(ctx context.Context, m MessageRow) (bool, error) {
	var target any
	if len(m.TargetLeaf) > 0 {
		target = m.TargetLeaf
	}
	res, err := s.db.ExecContext(
		ctx,
		`INSERT OR IGNORE INTO messages (server_id, channel_id, message_id, channel_seq, server_time_ms, sender_leaf, target_leaf, kind, text, raw_signed)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ServerID, m.ChannelID[:], m.MessageID[:], int64(m.ChannelSeq), m.ServerTimeMs,
		m.SenderLeaf, target, m.Kind, m.Text, m.RawSigned,
	)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if err := s.updateChannelSeq(ctx, m.ServerID, m.ChannelID, m.ChannelSeq); err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *localStore) listMessages(ctx context.Context, serverID string, channelID [16]byte) ([]MessageRow, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT server_id, channel_id, message_id, channel_seq, server_time_ms, sender_leaf, target_leaf, kind, text, raw_signed, retracted
		 FROM messages WHERE server_id = ? AND channel_id = ? ORDER BY channel_seq ASC`,
		serverID, channelID[:],
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []MessageRow
	for rows.Next() {
		var m MessageRow
		var chRaw, msgRaw []byte
		var seq, retracted int64
		if err := rows.Scan(&m.ServerID, &chRaw, &msgRaw, &seq, &m.ServerTimeMs, &m.SenderLeaf, &m.TargetLeaf, &m.Kind, &m.Text, &m.RawSigned, &retracted); err != nil {
			return nil, err
		}
		copy(m.ChannelID[:], chRaw)
		copy(m.MessageID[:], msgRaw)
		m.ChannelSeq = uint64(seq)
		m.Retracted = retracted != 0
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *localStore) markMessageRetracted(ctx context.Context, serverID string, channelID, messageID [16]byte) error {
	_, err := s.db.ExecContext(
		ctx,
		`UPDATE messages SET retracted = 1, text = '' WHERE server_id = ? AND channel_id = ? AND message_id = ?`,
		serverID, channelID[:], messageID[:],
	)
	return err
}

func (s *localStore) upsertDMKey(ctx context.Context, row DMKeyRow) error {
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO dm_keys (server_id, channel_id, sealed_key, peer_leaf, peer_agree_pub, state)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT (server_id, channel_id) DO UPDATE SET
		   sealed_key = COALESCE(EXCLUDED.sealed_key, dm_keys.sealed_key),
		   peer_leaf = EXCLUDED.peer_leaf,
		   peer_agree_pub = COALESCE(EXCLUDED.peer_agree_pub, dm_keys.peer_agree_pub),
		   state = EXCLUDED.state`,
		row.ServerID, row.ChannelID[:], row.SealedKey, row.PeerLeaf, row.PeerAgreePub, row.State,
	)
	return err
}

func (s *localStore) getDMKey(ctx context.Context, serverID string, channelID [16]byte) (DMKeyRow, error) {
	var row DMKeyRow
	var rawCh []byte
	err := s.db.QueryRowContext(
		ctx,
		`SELECT server_id, channel_id, sealed_key, peer_leaf, peer_agree_pub, state
		 FROM dm_keys WHERE server_id = ? AND channel_id = ?`,
		serverID, channelID[:],
	).Scan(&row.ServerID, &rawCh, &row.SealedKey, &row.PeerLeaf, &row.PeerAgreePub, &row.State)
	if errors.Is(err, sql.ErrNoRows) {
		return row, ErrNotFound
	}
	copy(row.ChannelID[:], rawCh)
	return row, err
}

func (s *localStore) clearDMKeySecret(ctx context.Context, serverID string, channelID [16]byte, state string) error {
	_, err := s.db.ExecContext(
		ctx,
		`UPDATE dm_keys SET sealed_key = NULL, state = ? WHERE server_id = ? AND channel_id = ?`,
		state, serverID, channelID[:],
	)
	return err
}

func (s *localStore) upsertContact(ctx context.Context, c ContactRow) error {
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO contacts (leaf_pub, server_pub, display_name, cosigned_bytes, profile_bytes, note, created_ms)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT (leaf_pub) DO UPDATE SET
		   display_name = EXCLUDED.display_name,
		   cosigned_bytes = EXCLUDED.cosigned_bytes,
		   profile_bytes = EXCLUDED.profile_bytes,
		   note = EXCLUDED.note`,
		c.LeafPub, c.ServerPub, c.DisplayName, c.CosignedBytes, c.ProfileBytes, c.Note, c.CreatedMs,
	)
	return err
}

func (s *localStore) getContact(ctx context.Context, leafPub []byte) (ContactRow, error) {
	var c ContactRow
	err := s.db.QueryRowContext(
		ctx,
		`SELECT leaf_pub, server_pub, display_name, cosigned_bytes, profile_bytes, note, created_ms
		 FROM contacts WHERE leaf_pub = ?`,
		leafPub,
	).Scan(&c.LeafPub, &c.ServerPub, &c.DisplayName, &c.CosignedBytes, &c.ProfileBytes, &c.Note, &c.CreatedMs)
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

func (s *localStore) listContacts(ctx context.Context) ([]ContactRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT leaf_pub, server_pub, display_name, cosigned_bytes, profile_bytes, note, created_ms FROM contacts ORDER BY created_ms ASC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []ContactRow
	for rows.Next() {
		var c ContactRow
		if err := rows.Scan(&c.LeafPub, &c.ServerPub, &c.DisplayName, &c.CosignedBytes, &c.ProfileBytes, &c.Note, &c.CreatedMs); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *localStore) addLeafMute(ctx context.Context, leafPub []byte, nowMs int64) error {
	_, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO leaf_mutes (leaf_pub, created_ms) VALUES (?, ?)`, leafPub, nowMs)
	return err
}

func (s *localStore) removeLeafMute(ctx context.Context, leafPub []byte) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM leaf_mutes WHERE leaf_pub = ?`, leafPub)
	return err
}

func (s *localStore) isLeafMuted(ctx context.Context, leafPub []byte) (bool, error) {
	var exists int64
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM leaf_mutes WHERE leaf_pub = ?`, leafPub).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}
