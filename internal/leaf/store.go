package leaf

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"

	"github.com/INFNYTY/resonare/pkg/protocol"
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
	ServerID        string
	ChannelID       [16]byte
	HostServer      string
	Slug            string
	Kind            string
	Title           string
	LeafPub         []byte
	OwnerLeaf       []byte
	JoinPolicy      string
	AllowSameRoot   bool
	HasJoinToken    bool
	SealedJoinToken []byte
	LastSeq         uint64
	SyncedSeq       uint64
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
	db, err := sql.Open(sqliteDriverName, formatSQLiteDSN(dsn))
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
			owner_leaf BLOB,
			join_policy TEXT NOT NULL DEFAULT 'token',
			allow_same_root INTEGER NOT NULL DEFAULT 0,
			has_join_token INTEGER NOT NULL DEFAULT 0,
			sealed_join_token BLOB,
			last_seq INTEGER NOT NULL DEFAULT 0,
			synced_seq INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (server_id, channel_id)
		) STRICT`,
		`CREATE TABLE IF NOT EXISTS dm_media_keys (
			server_id TEXT NOT NULL,
			channel_id BLOB NOT NULL,
			object_id BLOB NOT NULL,
			sealed_key BLOB NOT NULL,
			content_type TEXT NOT NULL,
			PRIMARY KEY (server_id, channel_id, object_id)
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
		`CREATE TABLE IF NOT EXISTS leaf_registrations (
			server_id TEXT NOT NULL,
			leaf_pub BLOB NOT NULL,
			cosigned_bytes BLOB NOT NULL,
			updated_ms INTEGER NOT NULL,
			PRIMARY KEY (server_id, leaf_pub)
		) STRICT`,
		`CREATE TABLE IF NOT EXISTS style_packs (
			pack_id TEXT PRIMARY KEY,
			enabled INTEGER NOT NULL,
			priority INTEGER NOT NULL,
			manifest_json TEXT NOT NULL,
			updated_ms INTEGER NOT NULL
		) STRICT`,
		`CREATE TABLE IF NOT EXISTS style_slot_prefs (
			slot TEXT PRIMARY KEY,
			pack_id TEXT NOT NULL
		) STRICT`,
		`CREATE TABLE IF NOT EXISTS local_users (
			username TEXT PRIMARY KEY,
			password_salt BLOB NOT NULL,
			password_hash BLOB NOT NULL,
			role TEXT NOT NULL,
			allowed_roots_json TEXT NOT NULL,
			created_ms INTEGER NOT NULL
		) STRICT`,
		`CREATE TABLE IF NOT EXISTS local_sessions (
			token_hash BLOB PRIMARY KEY,
			username TEXT NOT NULL REFERENCES local_users(username) ON DELETE CASCADE,
			expires_at_ms INTEGER NOT NULL,
			created_ms INTEGER NOT NULL
		) STRICT`,
		`CREATE TABLE IF NOT EXISTS paired_peers (
			peer_id TEXT PRIMARY KEY,
			peer_pub BLOB NOT NULL,
			addr TEXT NOT NULL,
			label TEXT NOT NULL,
			auto_sync INTEGER NOT NULL DEFAULT 0,
			last_sync_ms INTEGER NOT NULL DEFAULT 0,
			created_ms INTEGER NOT NULL
		) STRICT`,
		`CREATE TABLE IF NOT EXISTS lan_instance (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			instance_id BLOB NOT NULL,
			pub_key BLOB NOT NULL,
			sealed_priv BLOB NOT NULL
		) STRICT`,
		`CREATE TABLE IF NOT EXISTS stickers (
			sha256 TEXT PRIMARY KEY,
			content_type TEXT NOT NULL,
			width INTEGER NOT NULL DEFAULT 0,
			height INTEGER NOT NULL DEFAULT 0,
			alt TEXT NOT NULL DEFAULT '',
			favorite INTEGER NOT NULL DEFAULT 0,
			size_bytes INTEGER NOT NULL DEFAULT 0,
			last_used_ms INTEGER NOT NULL,
			created_ms INTEGER NOT NULL
		) STRICT`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	if err := s.ensureColumn(ctx, "channels", "synced_seq", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := s.ensureColumn(ctx, "channels", "owner_leaf", "BLOB"); err != nil {
		return err
	}
	if err := s.ensureColumn(ctx, "channels", "join_policy", "TEXT NOT NULL DEFAULT 'token'"); err != nil {
		return err
	}
	if err := s.ensureColumn(ctx, "channels", "allow_same_root", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := s.ensureColumn(ctx, "channels", "has_join_token", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if err := s.ensureColumn(ctx, "channels", "sealed_join_token", "BLOB"); err != nil {
		return err
	}
	return nil
}

func (s *localStore) ensureColumn(ctx context.Context, table, column, spec string) error {
	rows, err := s.db.QueryContext(ctx, `PRAGMA table_info(`+table+`)`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			return err
		}
		if name == column {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `ALTER TABLE `+table+` ADD COLUMN `+column+` `+spec)
	return err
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
	var ownerVal any
	if len(ch.OwnerLeaf) > 0 {
		ownerVal = ch.OwnerLeaf
	}
	var sealedVal any
	if len(ch.SealedJoinToken) > 0 {
		sealedVal = ch.SealedJoinToken
	}
	jp := ch.JoinPolicy
	if jp == "" {
		jp = protocol.JoinPolicyToken
	}
	allowSame := int64(0)
	if ch.AllowSameRoot {
		allowSame = 1
	}
	hasTok := int64(0)
	if ch.HasJoinToken {
		hasTok = 1
	}
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO channels (server_id, channel_id, host_server, slug, kind, title, leaf_pub, owner_leaf, join_policy, allow_same_root, has_join_token, sealed_join_token, last_seq, synced_seq)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT (server_id, channel_id) DO UPDATE SET
		   host_server = EXCLUDED.host_server,
		   slug = EXCLUDED.slug,
		   kind = EXCLUDED.kind,
		   title = EXCLUDED.title,
		   leaf_pub = EXCLUDED.leaf_pub,
		   owner_leaf = CASE WHEN EXCLUDED.owner_leaf IS NOT NULL AND length(EXCLUDED.owner_leaf) > 0 THEN EXCLUDED.owner_leaf ELSE channels.owner_leaf END,
		   join_policy = EXCLUDED.join_policy,
		   allow_same_root = EXCLUDED.allow_same_root,
		   has_join_token = EXCLUDED.has_join_token,
		   sealed_join_token = CASE WHEN EXCLUDED.sealed_join_token IS NOT NULL AND length(EXCLUDED.sealed_join_token) > 0 THEN EXCLUDED.sealed_join_token ELSE channels.sealed_join_token END,
		   last_seq = MAX(channels.last_seq, EXCLUDED.last_seq),
		   synced_seq = MAX(channels.synced_seq, EXCLUDED.synced_seq)`,
		ch.ServerID, ch.ChannelID[:], ch.HostServer, ch.Slug, ch.Kind, ch.Title, ch.LeafPub, ownerVal, jp, allowSame, hasTok, sealedVal, int64(ch.LastSeq), int64(ch.SyncedSeq),
	)
	return err
}

func (s *localStore) updateChannelMeta(ctx context.Context, serverID string, channelID [16]byte, title, joinPolicy string, allowSameRoot, hasJoinToken bool, updateSealed bool, sealedToken []byte) error {
	jp := joinPolicy
	if jp == "" {
		jp = protocol.JoinPolicyToken
	}
	allowSame := int64(0)
	if allowSameRoot {
		allowSame = 1
	}
	hasTok := int64(0)
	if hasJoinToken {
		hasTok = 1
	}
	if updateSealed {
		var tokVal any
		if len(sealedToken) > 0 {
			tokVal = sealedToken
		}
		_, err := s.db.ExecContext(
			ctx,
			`UPDATE channels SET title = ?, join_policy = ?, allow_same_root = ?, has_join_token = ?, sealed_join_token = ? WHERE server_id = ? AND channel_id = ?`,
			title, jp, allowSame, hasTok, tokVal, serverID, channelID[:],
		)
		return err
	}
	_, err := s.db.ExecContext(
		ctx,
		`UPDATE channels SET title = ?, join_policy = ?, allow_same_root = ?, has_join_token = ? WHERE server_id = ? AND channel_id = ?`,
		title, jp, allowSame, hasTok, serverID, channelID[:],
	)
	return err
}

func (s *localStore) getChannel(ctx context.Context, serverID string, channelID [16]byte) (ChannelRow, error) {
	var ch ChannelRow
	var rawID []byte
	var allowSame, hasTok, lastSeq, syncedSeq int64
	err := s.db.QueryRowContext(
		ctx,
		`SELECT server_id, channel_id, host_server, slug, kind, title, leaf_pub, owner_leaf, join_policy, allow_same_root, has_join_token, sealed_join_token, last_seq, synced_seq
		 FROM channels WHERE server_id = ? AND channel_id = ?`,
		serverID, channelID[:],
	).Scan(&ch.ServerID, &rawID, &ch.HostServer, &ch.Slug, &ch.Kind, &ch.Title, &ch.LeafPub, &ch.OwnerLeaf, &ch.JoinPolicy, &allowSame, &hasTok, &ch.SealedJoinToken, &lastSeq, &syncedSeq)
	if errors.Is(err, sql.ErrNoRows) {
		return ch, ErrNotFound
	}
	copy(ch.ChannelID[:], rawID)
	if ch.JoinPolicy == "" {
		ch.JoinPolicy = protocol.JoinPolicyToken
	}
	ch.AllowSameRoot = allowSame != 0
	ch.HasJoinToken = hasTok != 0
	ch.LastSeq = uint64(lastSeq)
	ch.SyncedSeq = uint64(syncedSeq)
	return ch, err
}

func (s *localStore) listChannels(ctx context.Context, serverID string) ([]ChannelRow, error) {
	var rows *sql.Rows
	var err error
	if serverID == "" {
		rows, err = s.db.QueryContext(ctx, `SELECT server_id, channel_id, host_server, slug, kind, title, leaf_pub, owner_leaf, join_policy, allow_same_root, has_join_token, sealed_join_token, last_seq, synced_seq FROM channels ORDER BY slug ASC`)
	} else {
		rows, err = s.db.QueryContext(ctx, `SELECT server_id, channel_id, host_server, slug, kind, title, leaf_pub, owner_leaf, join_policy, allow_same_root, has_join_token, sealed_join_token, last_seq, synced_seq FROM channels WHERE server_id = ? ORDER BY slug ASC`, serverID)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []ChannelRow
	for rows.Next() {
		var ch ChannelRow
		var rawID []byte
		var allowSame, hasTok, lastSeq, syncedSeq int64
		if err := rows.Scan(&ch.ServerID, &rawID, &ch.HostServer, &ch.Slug, &ch.Kind, &ch.Title, &ch.LeafPub, &ch.OwnerLeaf, &ch.JoinPolicy, &allowSame, &hasTok, &ch.SealedJoinToken, &lastSeq, &syncedSeq); err != nil {
			return nil, err
		}
		copy(ch.ChannelID[:], rawID)
		if ch.JoinPolicy == "" {
			ch.JoinPolicy = protocol.JoinPolicyToken
		}
		ch.AllowSameRoot = allowSame != 0
		ch.HasJoinToken = hasTok != 0
		ch.LastSeq = uint64(lastSeq)
		ch.SyncedSeq = uint64(syncedSeq)
		out = append(out, ch)
	}
	return out, rows.Err()
}

func (s *localStore) updateChannelSeq(ctx context.Context, serverID string, channelID [16]byte, seq uint64) error {
	_, err := s.db.ExecContext(
		ctx,
		`UPDATE channels SET last_seq = MAX(last_seq, ?), synced_seq = MAX(synced_seq, ?) WHERE server_id = ? AND channel_id = ?`,
		int64(seq), int64(seq), serverID, channelID[:],
	)
	return err
}

func (s *localStore) updateChannelMaxSeq(ctx context.Context, serverID string, channelID [16]byte, seq uint64) error {
	_, err := s.db.ExecContext(
		ctx,
		`UPDATE channels SET last_seq = MAX(last_seq, ?), synced_seq = CASE WHEN synced_seq + 1 = ? THEN ? ELSE synced_seq END WHERE server_id = ? AND channel_id = ?`,
		int64(seq), int64(seq), int64(seq), serverID, channelID[:],
	)
	return err
}

func (s *localStore) upsertDMMediaKey(ctx context.Context, serverID string, channelID, objectID [16]byte, sealedKey []byte, contentType string) error {
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO dm_media_keys (server_id, channel_id, object_id, sealed_key, content_type)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT (server_id, channel_id, object_id) DO UPDATE SET
		   sealed_key = EXCLUDED.sealed_key,
		   content_type = EXCLUDED.content_type`,
		serverID, channelID[:], objectID[:], sealedKey, contentType,
	)
	return err
}

func (s *localStore) getDMMediaKey(ctx context.Context, serverID string, channelID, objectID [16]byte) ([]byte, string, error) {
	var sealed []byte
	var ct string
	err := s.db.QueryRowContext(
		ctx,
		`SELECT sealed_key, content_type FROM dm_media_keys WHERE server_id = ? AND channel_id = ? AND object_id = ?`,
		serverID, channelID[:], objectID[:],
	).Scan(&sealed, &ct)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", ErrNotFound
	}
	return sealed, ct, err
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
	if err := s.updateChannelMaxSeq(ctx, m.ServerID, m.ChannelID, m.ChannelSeq); err != nil {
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

func (s *localStore) listAllMessages(ctx context.Context) ([]MessageRow, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT server_id, channel_id, message_id, channel_seq, server_time_ms, sender_leaf, target_leaf, kind, text, raw_signed, retracted
		 FROM messages ORDER BY server_id ASC, channel_id ASC, channel_seq ASC`,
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

func (s *localStore) upsertDMKey(ctx context.Context, row DMKeyRow) error {
	if row.State == "destroyed" {
		_, err := s.db.ExecContext(
			ctx,
			`INSERT INTO dm_keys (server_id, channel_id, sealed_key, peer_leaf, peer_agree_pub, state)
			 VALUES (?, ?, NULL, ?, ?, ?)
			 ON CONFLICT (server_id, channel_id) DO UPDATE SET
			   sealed_key = NULL,
			   peer_leaf = EXCLUDED.peer_leaf,
			   peer_agree_pub = COALESCE(EXCLUDED.peer_agree_pub, dm_keys.peer_agree_pub),
			   state = EXCLUDED.state`,
			row.ServerID, row.ChannelID[:], row.PeerLeaf, row.PeerAgreePub, row.State,
		)
		return err
	}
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
	if err != nil {
		return err
	}
	if state == "destroyed" {
		_, _ = s.db.ExecContext(
			ctx,
			`DELETE FROM dm_media_keys WHERE server_id = ? AND channel_id = ?`,
			serverID, channelID[:],
		)
		_, _ = s.db.ExecContext(
			ctx,
			`UPDATE messages SET text = '', raw_signed = X'' WHERE server_id = ? AND channel_id = ?`,
			serverID, channelID[:],
		)
	}
	return nil
}

func (s *localStore) updateDMKeyState(ctx context.Context, serverID string, channelID [16]byte, state string) error {
	_, err := s.db.ExecContext(
		ctx,
		`UPDATE dm_keys SET state = ? WHERE server_id = ? AND channel_id = ?`,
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

func (s *localStore) listLeafMutes(ctx context.Context) ([][]byte, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT leaf_pub FROM leaf_mutes ORDER BY created_ms ASC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out [][]byte
	for rows.Next() {
		var pub []byte
		if err := rows.Scan(&pub); err != nil {
			return nil, err
		}
		out = append(out, pub)
	}
	return out, rows.Err()
}

func (s *localStore) deleteChannel(ctx context.Context, serverID string, channelID [16]byte) error {
	_, _ = s.db.ExecContext(ctx, `DELETE FROM messages WHERE server_id = ? AND channel_id = ?`, serverID, channelID[:])
	_, err := s.db.ExecContext(ctx, `DELETE FROM channels WHERE server_id = ? AND channel_id = ?`, serverID, channelID[:])
	return err
}

func (s *localStore) listDMKeys(ctx context.Context) ([]DMKeyRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT server_id, channel_id, sealed_key, peer_leaf, peer_agree_pub, state FROM dm_keys`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []DMKeyRow
	for rows.Next() {
		var row DMKeyRow
		var rawCh []byte
		if err := rows.Scan(&row.ServerID, &rawCh, &row.SealedKey, &row.PeerLeaf, &row.PeerAgreePub, &row.State); err != nil {
			return nil, err
		}
		copy(row.ChannelID[:], rawCh)
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *localStore) upsertLeafRegistration(ctx context.Context, serverID string, leafPub, cosignedBytes []byte, updatedMs int64) error {
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO leaf_registrations (server_id, leaf_pub, cosigned_bytes, updated_ms)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT (server_id, leaf_pub) DO UPDATE SET
		   cosigned_bytes = EXCLUDED.cosigned_bytes,
		   updated_ms = EXCLUDED.updated_ms`,
		serverID, leafPub, cosignedBytes, updatedMs,
	)
	return err
}

func (s *localStore) getLeafRegistration(ctx context.Context, serverID string, leafPub []byte) ([]byte, error) {
	var raw []byte
	err := s.db.QueryRowContext(
		ctx,
		`SELECT cosigned_bytes FROM leaf_registrations WHERE server_id = ? AND leaf_pub = ?`,
		serverID, leafPub,
	).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return raw, err
}

func (s *localStore) ensureLeafRegistrationStub(ctx context.Context, serverID string, leafPub []byte, updatedMs int64) error {
	_, err := s.db.ExecContext(
		ctx,
		`INSERT OR IGNORE INTO leaf_registrations (server_id, leaf_pub, cosigned_bytes, updated_ms)
		 VALUES (?, ?, ?, ?)`,
		serverID, leafPub, []byte{}, updatedMs,
	)
	return err
}

func (s *localStore) listLeafRegistrations(ctx context.Context) (map[string][]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT leaf_pub, server_id FROM leaf_registrations ORDER BY server_id ASC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make(map[string][]string)
	for rows.Next() {
		var leafPub []byte
		var srvID string
		if err := rows.Scan(&leafPub, &srvID); err != nil {
			return nil, err
		}
		k := hex.EncodeToString(leafPub)
		out[k] = append(out[k], srvID)
	}
	return out, rows.Err()
}

type StylePackRow struct {
	PackID       string
	Enabled      bool
	Priority     int
	ManifestJSON string
	UpdatedMs    int64
}

func (s *localStore) upsertStylePack(ctx context.Context, row StylePackRow) error {
	enabled := int64(0)
	if row.Enabled {
		enabled = 1
	}
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO style_packs (pack_id, enabled, priority, manifest_json, updated_ms)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT (pack_id) DO UPDATE SET
		   enabled = EXCLUDED.enabled,
		   priority = EXCLUDED.priority,
		   manifest_json = EXCLUDED.manifest_json,
		   updated_ms = EXCLUDED.updated_ms`,
		row.PackID, enabled, int64(row.Priority), row.ManifestJSON, row.UpdatedMs,
	)
	return err
}

func (s *localStore) deleteStylePack(ctx context.Context, packID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM style_packs WHERE pack_id = ?`, packID)
	return err
}

func (s *localStore) listStylePacks(ctx context.Context) ([]StylePackRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT pack_id, enabled, priority, manifest_json, updated_ms FROM style_packs ORDER BY priority DESC, pack_id ASC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []StylePackRow
	for rows.Next() {
		var r StylePackRow
		var enabled, priority int64
		if err := rows.Scan(&r.PackID, &enabled, &priority, &r.ManifestJSON, &r.UpdatedMs); err != nil {
			return nil, err
		}
		r.Enabled = enabled != 0
		r.Priority = int(priority)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *localStore) setStyleSlotPref(ctx context.Context, slot, packID string) error {
	if packID == "" {
		_, err := s.db.ExecContext(ctx, `DELETE FROM style_slot_prefs WHERE slot = ?`, slot)
		return err
	}
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO style_slot_prefs (slot, pack_id) VALUES (?, ?)
		 ON CONFLICT (slot) DO UPDATE SET pack_id = EXCLUDED.pack_id`,
		slot, packID,
	)
	return err
}

func (s *localStore) listStyleSlotPrefs(ctx context.Context) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT slot, pack_id FROM style_slot_prefs`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make(map[string]string)
	for rows.Next() {
		var slot, packID string
		if err := rows.Scan(&slot, &packID); err != nil {
			return nil, err
		}
		out[slot] = packID
	}
	return out, rows.Err()
}

type LocalUserRow struct {
	Username         string
	PasswordSalt     []byte
	PasswordHash     []byte
	Role             string
	AllowedRootsJSON string
	CreatedMs        int64
}

type LocalSessionRow struct {
	TokenHash   []byte
	Username    string
	ExpiresAtMs int64
	CreatedMs   int64
}

type PairedPeerRow struct {
	PeerID     string
	PeerPub    []byte
	Addr       string
	Label      string
	AutoSync   bool
	LastSyncMs int64
	CreatedMs  int64
}

type LANInstanceRow struct {
	InstanceID [16]byte
	PubKey     []byte
	SealedPriv []byte
}

func (s *localStore) countLocalUsers(ctx context.Context) (int64, error) {
	var n int64
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM local_users`).Scan(&n)
	return n, err
}

func (s *localStore) insertLocalUser(ctx context.Context, u LocalUserRow) error {
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO local_users (username, password_salt, password_hash, role, allowed_roots_json, created_ms)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		u.Username, u.PasswordSalt, u.PasswordHash, u.Role, u.AllowedRootsJSON, u.CreatedMs,
	)
	return err
}

func (s *localStore) getLocalUser(ctx context.Context, username string) (LocalUserRow, error) {
	var u LocalUserRow
	err := s.db.QueryRowContext(
		ctx,
		`SELECT username, password_salt, password_hash, role, allowed_roots_json, created_ms FROM local_users WHERE username = ?`,
		username,
	).Scan(&u.Username, &u.PasswordSalt, &u.PasswordHash, &u.Role, &u.AllowedRootsJSON, &u.CreatedMs)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

func (s *localStore) listLocalUsers(ctx context.Context) ([]LocalUserRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT username, password_salt, password_hash, role, allowed_roots_json, created_ms FROM local_users ORDER BY created_ms ASC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []LocalUserRow
	for rows.Next() {
		var u LocalUserRow
		if err := rows.Scan(&u.Username, &u.PasswordSalt, &u.PasswordHash, &u.Role, &u.AllowedRootsJSON, &u.CreatedMs); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *localStore) insertLocalSession(ctx context.Context, sess LocalSessionRow) error {
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO local_sessions (token_hash, username, expires_at_ms, created_ms) VALUES (?, ?, ?, ?)`,
		sess.TokenHash, sess.Username, sess.ExpiresAtMs, sess.CreatedMs,
	)
	return err
}

func (s *localStore) getLocalSession(ctx context.Context, tokenHash []byte) (LocalSessionRow, error) {
	var sess LocalSessionRow
	err := s.db.QueryRowContext(
		ctx,
		`SELECT token_hash, username, expires_at_ms, created_ms FROM local_sessions WHERE token_hash = ?`,
		tokenHash,
	).Scan(&sess.TokenHash, &sess.Username, &sess.ExpiresAtMs, &sess.CreatedMs)
	if errors.Is(err, sql.ErrNoRows) {
		return sess, ErrNotFound
	}
	return sess, err
}

func (s *localStore) deleteLocalSession(ctx context.Context, tokenHash []byte) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM local_sessions WHERE token_hash = ?`, tokenHash)
	return err
}

func (s *localStore) deleteSessionsByUsername(ctx context.Context, username string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM local_sessions WHERE username = ?`, username)
	return err
}

func (s *localStore) countAdminUsers(ctx context.Context) (int64, error) {
	var n int64
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM local_users WHERE role = ?`, LocalRoleAdmin).Scan(&n)
	return n, err
}

func (s *localStore) updateLocalUser(ctx context.Context, username, role, allowedRootsJSON string) error {
	res, err := s.db.ExecContext(
		ctx,
		`UPDATE local_users SET role = ?, allowed_roots_json = ? WHERE username = ?`,
		role, allowedRootsJSON, username,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *localStore) updateLocalUserPassword(ctx context.Context, username string, salt, hash []byte) error {
	res, err := s.db.ExecContext(
		ctx,
		`UPDATE local_users SET password_salt = ?, password_hash = ? WHERE username = ?`,
		salt, hash, username,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *localStore) deleteLocalUser(ctx context.Context, username string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM local_users WHERE username = ?`, username)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *localStore) getLANInstance(ctx context.Context) (LANInstanceRow, error) {
	var row LANInstanceRow
	var rawID []byte
	err := s.db.QueryRowContext(ctx, `SELECT instance_id, pub_key, sealed_priv FROM lan_instance WHERE id = 1`).Scan(&rawID, &row.PubKey, &row.SealedPriv)
	if errors.Is(err, sql.ErrNoRows) {
		return row, ErrNotFound
	}
	copy(row.InstanceID[:], rawID)
	return row, err
}

func (s *localStore) putLANInstance(ctx context.Context, row LANInstanceRow) error {
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO lan_instance (id, instance_id, pub_key, sealed_priv) VALUES (1, ?, ?, ?)
		 ON CONFLICT (id) DO UPDATE SET instance_id = EXCLUDED.instance_id, pub_key = EXCLUDED.pub_key, sealed_priv = EXCLUDED.sealed_priv`,
		row.InstanceID[:], row.PubKey, row.SealedPriv,
	)
	return err
}

func (s *localStore) upsertPairedPeer(ctx context.Context, p PairedPeerRow) error {
	auto := int64(0)
	if p.AutoSync {
		auto = 1
	}
	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO paired_peers (peer_id, peer_pub, addr, label, auto_sync, last_sync_ms, created_ms)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT (peer_id) DO UPDATE SET
		   peer_pub = EXCLUDED.peer_pub,
		   addr = EXCLUDED.addr,
		   label = EXCLUDED.label,
		   auto_sync = EXCLUDED.auto_sync,
		   last_sync_ms = MAX(paired_peers.last_sync_ms, EXCLUDED.last_sync_ms)`,
		p.PeerID, p.PeerPub, p.Addr, p.Label, auto, p.LastSyncMs, p.CreatedMs,
	)
	return err
}

func (s *localStore) getPairedPeer(ctx context.Context, peerID string) (PairedPeerRow, error) {
	var p PairedPeerRow
	var auto int64
	err := s.db.QueryRowContext(
		ctx,
		`SELECT peer_id, peer_pub, addr, label, auto_sync, last_sync_ms, created_ms FROM paired_peers WHERE peer_id = ?`,
		peerID,
	).Scan(&p.PeerID, &p.PeerPub, &p.Addr, &p.Label, &auto, &p.LastSyncMs, &p.CreatedMs)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	p.AutoSync = auto != 0
	return p, err
}

func (s *localStore) listPairedPeers(ctx context.Context) ([]PairedPeerRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT peer_id, peer_pub, addr, label, auto_sync, last_sync_ms, created_ms FROM paired_peers ORDER BY created_ms ASC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []PairedPeerRow
	for rows.Next() {
		var p PairedPeerRow
		var auto int64
		if err := rows.Scan(&p.PeerID, &p.PeerPub, &p.Addr, &p.Label, &auto, &p.LastSyncMs, &p.CreatedMs); err != nil {
			return nil, err
		}
		p.AutoSync = auto != 0
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *localStore) updatePairedPeerSyncTime(ctx context.Context, peerID string, tsMs int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE paired_peers SET last_sync_ms = ? WHERE peer_id = ?`, tsMs, peerID)
	return err
}
