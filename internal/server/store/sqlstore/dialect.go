package sqlstore

import "strconv"

type Dialect struct {
	Name        string
	Placeholder func(index int) string
	Migrations  []string
}

func questionMark(_ int) string {
	return "?"
}

func dollarParam(index int) string {
	return "$" + strconv.Itoa(index)
}

var SQLiteDialect = Dialect{
	Name:        "sqlite",
	Placeholder: questionMark,
	Migrations: []string{
		`CREATE TABLE IF NOT EXISTS server_policies (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			version INTEGER NOT NULL,
			allow_dm_e2ee INTEGER NOT NULL,
			require_bot_declaration INTEGER NOT NULL,
			allow_public_create INTEGER NOT NULL,
			buffer_retention_sec INTEGER NOT NULL,
			signed_policy_bytes BLOB NOT NULL,
			updated_at_ms INTEGER NOT NULL
		) STRICT`,
		`CREATE TABLE IF NOT EXISTS invites (
			invite_id BLOB PRIMARY KEY,
			token_hash BLOB NOT NULL UNIQUE,
			max_uses INTEGER NOT NULL,
			used_count INTEGER NOT NULL DEFAULT 0,
			expires_at_ms INTEGER NOT NULL,
			revoked INTEGER NOT NULL DEFAULT 0,
			created_at_ms INTEGER NOT NULL
		) STRICT`,
		`CREATE TABLE IF NOT EXISTS root_identities (
			root_pub BLOB PRIMARY KEY,
			status TEXT NOT NULL,
			bot_declared INTEGER NOT NULL DEFAULT 0,
			created_at_ms INTEGER NOT NULL
		) STRICT`,
		`CREATE TABLE IF NOT EXISTS leaf_identities (
			leaf_pub BLOB PRIMARY KEY,
			root_pub BLOB NOT NULL REFERENCES root_identities(root_pub),
			agreement_pub BLOB NOT NULL,
			status TEXT NOT NULL,
			cosigned_bytes BLOB NOT NULL,
			created_at_ms INTEGER NOT NULL
		) STRICT`,
		`CREATE TABLE IF NOT EXISTS profiles (
			leaf_pub BLOB PRIMARY KEY REFERENCES leaf_identities(leaf_pub),
			revision INTEGER NOT NULL,
			signed_profile_bytes BLOB NOT NULL,
			updated_at_ms INTEGER NOT NULL
		) STRICT`,
		`CREATE TABLE IF NOT EXISTS channels (
			channel_id BLOB PRIMARY KEY,
			host_server TEXT NOT NULL,
			slug TEXT NOT NULL UNIQUE,
			kind TEXT NOT NULL,
			title TEXT NOT NULL,
			join_token_hash BLOB,
			join_policy TEXT NOT NULL DEFAULT 'token',
			allow_same_root INTEGER NOT NULL DEFAULT 0,
			next_seq INTEGER NOT NULL DEFAULT 0,
			created_at_ms INTEGER NOT NULL
		) STRICT`,
		`CREATE TABLE IF NOT EXISTS channel_members (
			channel_id BLOB NOT NULL REFERENCES channels(channel_id) ON DELETE CASCADE,
			leaf_pub BLOB NOT NULL REFERENCES leaf_identities(leaf_pub),
			root_pub BLOB NOT NULL REFERENCES root_identities(root_pub),
			role TEXT NOT NULL,
			joined_seq INTEGER NOT NULL,
			state TEXT NOT NULL,
			PRIMARY KEY (channel_id, leaf_pub)
		) STRICT`,
		`CREATE INDEX IF NOT EXISTS idx_channel_members_root ON channel_members(channel_id, root_pub)`,
		`CREATE TABLE IF NOT EXISTS channel_root_bans (
			channel_id BLOB NOT NULL REFERENCES channels(channel_id) ON DELETE CASCADE,
			root_pub BLOB NOT NULL REFERENCES root_identities(root_pub),
			banned_at_ms INTEGER NOT NULL,
			PRIMARY KEY (channel_id, root_pub)
		) STRICT`,
		`CREATE TABLE IF NOT EXISTS buffered_deltas (
			channel_id BLOB NOT NULL REFERENCES channels(channel_id) ON DELETE CASCADE,
			channel_seq INTEGER NOT NULL,
			server_time_ms INTEGER NOT NULL,
			target_leaf BLOB,
			message_id BLOB,
			sender_leaf BLOB,
			sealed_bytes BLOB NOT NULL,
			expires_at_ms INTEGER NOT NULL,
			PRIMARY KEY (channel_id, channel_seq)
		) STRICT`,
		`CREATE INDEX IF NOT EXISTS idx_buffered_deltas_expires ON buffered_deltas(expires_at_ms)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_buffered_deltas_msg ON buffered_deltas(channel_id, message_id) WHERE message_id IS NOT NULL`,
		`CREATE TABLE IF NOT EXISTS root_blocks (
			blocker_root BLOB NOT NULL REFERENCES root_identities(root_pub),
			blocked_root BLOB NOT NULL REFERENCES root_identities(root_pub),
			created_at_ms INTEGER NOT NULL,
			PRIMARY KEY (blocker_root, blocked_root)
		) STRICT`,
		`CREATE TABLE IF NOT EXISTS dm_sessions (
			channel_id BLOB PRIMARY KEY REFERENCES channels(channel_id) ON DELETE CASCADE,
			initiator_leaf BLOB NOT NULL REFERENCES leaf_identities(leaf_pub),
			initiator_root BLOB NOT NULL REFERENCES root_identities(root_pub),
			target_leaf BLOB NOT NULL REFERENCES leaf_identities(leaf_pub),
			target_root BLOB NOT NULL REFERENCES root_identities(root_pub),
			state TEXT NOT NULL,
			silent_rejected INTEGER NOT NULL DEFAULT 0,
			expires_at_ms INTEGER NOT NULL,
			created_at_ms INTEGER NOT NULL
		) STRICT`,
		`CREATE INDEX IF NOT EXISTS idx_dm_sessions_expires ON dm_sessions(expires_at_ms)`,
		`CREATE TABLE IF NOT EXISTS media_objects (
			object_id BLOB PRIMARY KEY,
			channel_id BLOB NOT NULL REFERENCES channels(channel_id) ON DELETE CASCADE,
			storage_key TEXT NOT NULL,
			content_type TEXT NOT NULL,
			size_bytes INTEGER NOT NULL,
			upload_state TEXT NOT NULL DEFAULT 'committed',
			uploader_leaf BLOB,
			expires_at_ms INTEGER NOT NULL,
			created_at_ms INTEGER NOT NULL
		) STRICT`,
		`CREATE INDEX IF NOT EXISTS idx_media_objects_expires ON media_objects(expires_at_ms)`,
		`CREATE TABLE IF NOT EXISTS media_fingerprints (
			sha256 BLOB PRIMARY KEY,
			storage_key TEXT NOT NULL,
			content_type TEXT NOT NULL,
			size_bytes INTEGER NOT NULL,
			expires_at_ms INTEGER NOT NULL,
			created_at_ms INTEGER NOT NULL
		) STRICT`,
		`CREATE INDEX IF NOT EXISTS idx_media_fingerprints_expires ON media_fingerprints(expires_at_ms)`,
		`CREATE INDEX IF NOT EXISTS idx_media_objects_storage_key ON media_objects(storage_key)`,
		`CREATE TABLE IF NOT EXISTS audit_logs (
			audit_id BLOB PRIMARY KEY,
			action TEXT NOT NULL,
			actor TEXT NOT NULL,
			target TEXT NOT NULL,
			detail_json TEXT NOT NULL,
			created_at_ms INTEGER NOT NULL
		) STRICT`,
		`CREATE INDEX IF NOT EXISTS idx_audit_logs_created ON audit_logs(created_at_ms)`,
	},
}

var PostgresDialect = Dialect{
	Name:        "postgres",
	Placeholder: dollarParam,
	Migrations: []string{
		`CREATE TABLE IF NOT EXISTS server_policies (
			id BIGINT PRIMARY KEY CHECK (id = 1),
			version BIGINT NOT NULL,
			allow_dm_e2ee BIGINT NOT NULL,
			require_bot_declaration BIGINT NOT NULL,
			allow_public_create BIGINT NOT NULL,
			buffer_retention_sec BIGINT NOT NULL,
			signed_policy_bytes BYTEA NOT NULL,
			updated_at_ms BIGINT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS invites (
			invite_id BYTEA PRIMARY KEY,
			token_hash BYTEA NOT NULL UNIQUE,
			max_uses BIGINT NOT NULL,
			used_count BIGINT NOT NULL DEFAULT 0,
			expires_at_ms BIGINT NOT NULL,
			revoked BIGINT NOT NULL DEFAULT 0,
			created_at_ms BIGINT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS root_identities (
			root_pub BYTEA PRIMARY KEY,
			status TEXT NOT NULL,
			bot_declared BIGINT NOT NULL DEFAULT 0,
			created_at_ms BIGINT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS leaf_identities (
			leaf_pub BYTEA PRIMARY KEY,
			root_pub BYTEA NOT NULL REFERENCES root_identities(root_pub),
			agreement_pub BYTEA NOT NULL,
			status TEXT NOT NULL,
			cosigned_bytes BYTEA NOT NULL,
			created_at_ms BIGINT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS profiles (
			leaf_pub BYTEA PRIMARY KEY REFERENCES leaf_identities(leaf_pub),
			revision BIGINT NOT NULL,
			signed_profile_bytes BYTEA NOT NULL,
			updated_at_ms BIGINT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS channels (
			channel_id BYTEA PRIMARY KEY,
			host_server TEXT NOT NULL,
			slug TEXT NOT NULL UNIQUE,
			kind TEXT NOT NULL,
			title TEXT NOT NULL,
			join_token_hash BYTEA,
			join_policy TEXT NOT NULL DEFAULT 'token',
			allow_same_root BIGINT NOT NULL DEFAULT 0,
			next_seq BIGINT NOT NULL DEFAULT 0,
			created_at_ms BIGINT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS channel_members (
			channel_id BYTEA NOT NULL REFERENCES channels(channel_id) ON DELETE CASCADE,
			leaf_pub BYTEA NOT NULL REFERENCES leaf_identities(leaf_pub),
			root_pub BYTEA NOT NULL REFERENCES root_identities(root_pub),
			role TEXT NOT NULL,
			joined_seq BIGINT NOT NULL,
			state TEXT NOT NULL,
			PRIMARY KEY (channel_id, leaf_pub)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_channel_members_root ON channel_members(channel_id, root_pub)`,
		`CREATE TABLE IF NOT EXISTS channel_root_bans (
			channel_id BYTEA NOT NULL REFERENCES channels(channel_id) ON DELETE CASCADE,
			root_pub BYTEA NOT NULL REFERENCES root_identities(root_pub),
			banned_at_ms BIGINT NOT NULL,
			PRIMARY KEY (channel_id, root_pub)
		)`,
		`CREATE TABLE IF NOT EXISTS buffered_deltas (
			channel_id BYTEA NOT NULL REFERENCES channels(channel_id) ON DELETE CASCADE,
			channel_seq BIGINT NOT NULL,
			server_time_ms BIGINT NOT NULL,
			target_leaf BYTEA,
			message_id BYTEA,
			sender_leaf BYTEA,
			sealed_bytes BYTEA NOT NULL,
			expires_at_ms BIGINT NOT NULL,
			PRIMARY KEY (channel_id, channel_seq)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_buffered_deltas_expires ON buffered_deltas(expires_at_ms)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_buffered_deltas_msg ON buffered_deltas(channel_id, message_id) WHERE message_id IS NOT NULL`,
		`CREATE TABLE IF NOT EXISTS root_blocks (
			blocker_root BYTEA NOT NULL REFERENCES root_identities(root_pub),
			blocked_root BYTEA NOT NULL REFERENCES root_identities(root_pub),
			created_at_ms BIGINT NOT NULL,
			PRIMARY KEY (blocker_root, blocked_root)
		)`,
		`CREATE TABLE IF NOT EXISTS dm_sessions (
			channel_id BYTEA PRIMARY KEY REFERENCES channels(channel_id) ON DELETE CASCADE,
			initiator_leaf BYTEA NOT NULL REFERENCES leaf_identities(leaf_pub),
			initiator_root BYTEA NOT NULL REFERENCES root_identities(root_pub),
			target_leaf BYTEA NOT NULL REFERENCES leaf_identities(leaf_pub),
			target_root BYTEA NOT NULL REFERENCES root_identities(root_pub),
			state TEXT NOT NULL,
			silent_rejected BIGINT NOT NULL DEFAULT 0,
			expires_at_ms BIGINT NOT NULL,
			created_at_ms BIGINT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_dm_sessions_expires ON dm_sessions(expires_at_ms)`,
		`CREATE TABLE IF NOT EXISTS media_objects (
			object_id BYTEA PRIMARY KEY,
			channel_id BYTEA NOT NULL REFERENCES channels(channel_id) ON DELETE CASCADE,
			storage_key TEXT NOT NULL,
			content_type TEXT NOT NULL,
			size_bytes BIGINT NOT NULL,
			upload_state TEXT NOT NULL DEFAULT 'committed',
			uploader_leaf BYTEA,
			expires_at_ms BIGINT NOT NULL,
			created_at_ms BIGINT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_media_objects_expires ON media_objects(expires_at_ms)`,
		`CREATE TABLE IF NOT EXISTS media_fingerprints (
			sha256 BYTEA PRIMARY KEY,
			storage_key TEXT NOT NULL,
			content_type TEXT NOT NULL,
			size_bytes BIGINT NOT NULL,
			expires_at_ms BIGINT NOT NULL,
			created_at_ms BIGINT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_media_fingerprints_expires ON media_fingerprints(expires_at_ms)`,
		`CREATE INDEX IF NOT EXISTS idx_media_objects_storage_key ON media_objects(storage_key)`,
		`CREATE TABLE IF NOT EXISTS audit_logs (
			audit_id BYTEA PRIMARY KEY,
			action TEXT NOT NULL,
			actor TEXT NOT NULL,
			target TEXT NOT NULL,
			detail_json TEXT NOT NULL,
			created_at_ms BIGINT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_audit_logs_created ON audit_logs(created_at_ms)`,
	},
}
