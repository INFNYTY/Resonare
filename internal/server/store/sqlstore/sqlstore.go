package sqlstore

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/INFNYTY/resonare/internal/server/store"
	"github.com/INFNYTY/resonare/pkg/protocol"
)

type Adapter struct {
	db      *sql.DB
	dialect Dialect
}

func New(db *sql.DB, dialect Dialect) *Adapter {
	return &Adapter{db: db, dialect: dialect}
}

func (a *Adapter) p(n int) string {
	return a.dialect.Placeholder(n)
}

func (a *Adapter) Migrate(ctx context.Context) error {
	for _, stmt := range a.dialect.Migrations {
		if _, err := a.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("sqlstore migrate (%s): %w", a.dialect.Name, err)
		}
	}
	a.ensureOptionalColumns(ctx)
	return nil
}

func (a *Adapter) ensureOptionalColumns(ctx context.Context) {
	if a.dialect.Name == "postgres" {
		_, _ = a.db.ExecContext(ctx, `ALTER TABLE media_objects ADD COLUMN IF NOT EXISTS upload_state TEXT NOT NULL DEFAULT 'committed'`)
		_, _ = a.db.ExecContext(ctx, `ALTER TABLE media_objects ADD COLUMN IF NOT EXISTS uploader_leaf BYTEA`)
		_, _ = a.db.ExecContext(ctx, `ALTER TABLE channels ADD COLUMN IF NOT EXISTS join_policy TEXT NOT NULL DEFAULT 'token'`)
		_, _ = a.db.ExecContext(ctx, `ALTER TABLE channels ADD COLUMN IF NOT EXISTS allow_same_root BIGINT NOT NULL DEFAULT 0`)
		return
	}
	_, _ = a.db.ExecContext(ctx, `ALTER TABLE media_objects ADD COLUMN upload_state TEXT NOT NULL DEFAULT 'committed'`)
	_, _ = a.db.ExecContext(ctx, `ALTER TABLE media_objects ADD COLUMN uploader_leaf BLOB`)
	_, _ = a.db.ExecContext(ctx, `ALTER TABLE channels ADD COLUMN join_policy TEXT NOT NULL DEFAULT 'token'`)
	_, _ = a.db.ExecContext(ctx, `ALTER TABLE channels ADD COLUMN allow_same_root INTEGER NOT NULL DEFAULT 0`)
}

func (a *Adapter) Close() error {
	return a.db.Close()
}

func boolToInt(v bool) int64 {
	if v {
		return 1
	}
	return 0
}

func intToBool(v int64) bool {
	return v != 0
}

func toID(raw []byte) [16]byte {
	var id [16]byte
	copy(id[:], raw)
	return id
}

func toHash(raw []byte) [32]byte {
	var h [32]byte
	copy(h[:], raw)
	return h
}

func nullableBytes(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return b
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	var sqlStater interface{ SQLState() string }
	if errors.As(err, &sqlStater) && sqlStater.SQLState() == "23505" {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed") ||
		strings.Contains(msg, "duplicate key value violates unique constraint") ||
		strings.Contains(msg, "SQLSTATE 23505")
}

func (a *Adapter) GetPolicy(ctx context.Context) (store.PolicyRecord, error) {
	var rec store.PolicyRecord
	var version int64
	var allowDM, requireBot, allowPub int64
	err := a.db.QueryRowContext(
		ctx,
		`SELECT version, allow_dm_e2ee, require_bot_declaration, allow_public_create, buffer_retention_sec, signed_policy_bytes, updated_at_ms
		 FROM server_policies WHERE id = 1`,
	).Scan(&version, &allowDM, &requireBot, &allowPub, &rec.BufferRetentionSec, &rec.SignedPolicyBytes, &rec.UpdatedAtMs)
	if errors.Is(err, sql.ErrNoRows) {
		return rec, store.ErrNotFound
	}
	if err != nil {
		return rec, err
	}
	rec.Version = uint64(version)
	rec.AllowDME2EE = intToBool(allowDM)
	rec.RequireBotDeclaration = intToBool(requireBot)
	rec.AllowPublicCreate = intToBool(allowPub)
	rec.AllowPrivateCreate = true
	if len(rec.SignedPolicyBytes) > 0 {
		var signed protocol.SignedObject
		if protocol.UnmarshalCBOR(rec.SignedPolicyBytes, &signed) == nil {
			var payload protocol.ServerPolicyPayload
			if protocol.UnmarshalCBOR(signed.Payload, &payload) == nil {
				rec.AllowPrivateCreate = payload.AllowPrivateCreate
				rec.MediaRetentionSec = payload.MediaRetentionSec
				rec.MaxLeavesPerRoot = payload.MaxLeavesPerRoot
				rec.MaxChannelsPerRoot = payload.MaxChannelsPerRoot
				rec.MaxPersonalPerLeaf = payload.MaxPersonalPerLeaf
				rec.MaxMediaBytes = payload.MaxMediaBytes
				rec.MaxChannelCreatePerHour = payload.MaxChannelCreatePerHour
			}
		}
	}
	return rec, nil
}

func (a *Adapter) PutPolicy(ctx context.Context, p store.PolicyRecord) error {
	query := fmt.Sprintf(
		`INSERT INTO server_policies (id, version, allow_dm_e2ee, require_bot_declaration, allow_public_create, buffer_retention_sec, signed_policy_bytes, updated_at_ms)
		 VALUES (1, %s, %s, %s, %s, %s, %s, %s)
		 ON CONFLICT (id) DO UPDATE SET
		   version = EXCLUDED.version,
		   allow_dm_e2ee = EXCLUDED.allow_dm_e2ee,
		   require_bot_declaration = EXCLUDED.require_bot_declaration,
		   allow_public_create = EXCLUDED.allow_public_create,
		   buffer_retention_sec = EXCLUDED.buffer_retention_sec,
		   signed_policy_bytes = EXCLUDED.signed_policy_bytes,
		   updated_at_ms = EXCLUDED.updated_at_ms`,
		a.p(1), a.p(2), a.p(3), a.p(4), a.p(5), a.p(6), a.p(7),
	)
	_, err := a.db.ExecContext(
		ctx, query,
		int64(p.Version), boolToInt(p.AllowDME2EE), boolToInt(p.RequireBotDeclaration),
		boolToInt(p.AllowPublicCreate), p.BufferRetentionSec, p.SignedPolicyBytes, p.UpdatedAtMs,
	)
	return err
}

func (a *Adapter) CreateInvite(ctx context.Context, inv store.InviteRecord) error {
	query := fmt.Sprintf(
		`INSERT INTO invites (invite_id, token_hash, max_uses, used_count, expires_at_ms, revoked, created_at_ms)
		 VALUES (%s, %s, %s, %s, %s, %s, %s)`,
		a.p(1), a.p(2), a.p(3), a.p(4), a.p(5), a.p(6), a.p(7),
	)
	_, err := a.db.ExecContext(
		ctx, query,
		inv.InviteID[:], inv.TokenHash[:], inv.MaxUses, inv.UsedCount,
		inv.ExpiresAtMs, boolToInt(inv.Revoked), inv.CreatedAtMs,
	)
	if isUniqueViolation(err) {
		return store.ErrConflict
	}
	return err
}

func (a *Adapter) RedeemInviteAndBindRoot(ctx context.Context, tokenHash [32]byte, rootPub []byte, botDeclared bool, nowMs int64) error {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var inviteID []byte
	var maxUses, usedCount, expiresAtMs, revoked int64
	selInvite := fmt.Sprintf(
		`SELECT invite_id, max_uses, used_count, expires_at_ms, revoked FROM invites WHERE token_hash = %s`,
		a.p(1),
	)
	err = tx.QueryRowContext(ctx, selInvite, tokenHash[:]).Scan(&inviteID, &maxUses, &usedCount, &expiresAtMs, &revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return store.ErrInvalidToken
	}
	if err != nil {
		return err
	}
	if intToBool(revoked) {
		return store.ErrInviteRevoked
	}
	if expiresAtMs > 0 && nowMs >= expiresAtMs {
		return store.ErrInviteExpired
	}
	if maxUses > 0 && usedCount >= maxUses {
		return store.ErrInviteExhausted
	}

	var existingStatus string
	selRoot := fmt.Sprintf(`SELECT status FROM root_identities WHERE root_pub = %s`, a.p(1))
	err = tx.QueryRowContext(ctx, selRoot, rootPub).Scan(&existingStatus)
	if err == nil {
		if existingStatus == store.StatusRevoked {
			return store.ErrRootRevoked
		}
		return store.ErrConflict
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	updInvite := fmt.Sprintf(
		`UPDATE invites SET used_count = used_count + 1 WHERE invite_id = %s AND revoked = 0 AND (max_uses <= 0 OR used_count < max_uses)`,
		a.p(1),
	)
	res, err := tx.ExecContext(ctx, updInvite, inviteID)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return store.ErrInviteExhausted
	}

	insRoot := fmt.Sprintf(
		`INSERT INTO root_identities (root_pub, status, bot_declared, created_at_ms) VALUES (%s, %s, %s, %s)`,
		a.p(1), a.p(2), a.p(3), a.p(4),
	)
	if _, err := tx.ExecContext(ctx, insRoot, rootPub, store.StatusActive, boolToInt(botDeclared), nowMs); err != nil {
		if isUniqueViolation(err) {
			return store.ErrConflict
		}
		return err
	}
	return tx.Commit()
}

func (a *Adapter) RevokeInvite(ctx context.Context, inviteID [16]byte) error {
	query := fmt.Sprintf(`UPDATE invites SET revoked = 1 WHERE invite_id = %s`, a.p(1))
	res, err := a.db.ExecContext(ctx, query, inviteID[:])
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (a *Adapter) DeleteExpiredInvites(ctx context.Context, nowMs int64) (int64, error) {
	query := fmt.Sprintf(`DELETE FROM invites WHERE expires_at_ms > 0 AND expires_at_ms <= %s`, a.p(1))
	res, err := a.db.ExecContext(ctx, query, nowMs)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (a *Adapter) GetRoot(ctx context.Context, rootPub []byte) (store.RootRecord, error) {
	var rec store.RootRecord
	var botInt int64
	query := fmt.Sprintf(
		`SELECT root_pub, status, bot_declared, created_at_ms FROM root_identities WHERE root_pub = %s`,
		a.p(1),
	)
	err := a.db.QueryRowContext(ctx, query, rootPub).Scan(&rec.RootPub, &rec.Status, &botInt, &rec.CreatedAtMs)
	if errors.Is(err, sql.ErrNoRows) {
		return rec, store.ErrNotFound
	}
	rec.BotDeclared = intToBool(botInt)
	return rec, err
}

func (a *Adapter) RevokeRoot(ctx context.Context, rootPub []byte) error {
	query := fmt.Sprintf(`UPDATE root_identities SET status = %s WHERE root_pub = %s`, a.p(1), a.p(2))
	res, err := a.db.ExecContext(ctx, query, store.StatusRevoked, rootPub)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (a *Adapter) RegisterLeaf(ctx context.Context, leaf store.LeafRecord) error {
	status := leaf.Status
	if status == "" {
		status = store.StatusActive
	}
	query := fmt.Sprintf(
		`INSERT INTO leaf_identities (leaf_pub, root_pub, agreement_pub, status, cosigned_bytes, created_at_ms)
		 VALUES (%s, %s, %s, %s, %s, %s)`,
		a.p(1), a.p(2), a.p(3), a.p(4), a.p(5), a.p(6),
	)
	_, err := a.db.ExecContext(ctx, query, leaf.LeafPub, leaf.RootPub, leaf.AgreementPub, status, leaf.CosignedBytes, leaf.CreatedAtMs)
	if isUniqueViolation(err) {
		return store.ErrConflict
	}
	return err
}

func (a *Adapter) GetLeaf(ctx context.Context, leafPub []byte) (store.LeafRecord, error) {
	var rec store.LeafRecord
	query := fmt.Sprintf(
		`SELECT leaf_pub, root_pub, agreement_pub, status, cosigned_bytes, created_at_ms
		 FROM leaf_identities WHERE leaf_pub = %s`,
		a.p(1),
	)
	err := a.db.QueryRowContext(ctx, query, leafPub).Scan(
		&rec.LeafPub, &rec.RootPub, &rec.AgreementPub, &rec.Status, &rec.CosignedBytes, &rec.CreatedAtMs,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return rec, store.ErrNotFound
	}
	return rec, err
}

func (a *Adapter) ListActiveLeavesByRoot(ctx context.Context, rootPub []byte) ([]store.LeafRecord, error) {
	query := fmt.Sprintf(
		`SELECT leaf_pub, root_pub, agreement_pub, status, cosigned_bytes, created_at_ms
		 FROM leaf_identities WHERE root_pub = %s AND status = %s ORDER BY created_at_ms ASC`,
		a.p(1), a.p(2),
	)
	rows, err := a.db.QueryContext(ctx, query, rootPub, store.StatusActive)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []store.LeafRecord
	for rows.Next() {
		var rec store.LeafRecord
		if err := rows.Scan(&rec.LeafPub, &rec.RootPub, &rec.AgreementPub, &rec.Status, &rec.CosignedBytes, &rec.CreatedAtMs); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (a *Adapter) RetireLeaf(ctx context.Context, leafPub []byte) error {
	query := fmt.Sprintf(`UPDATE leaf_identities SET status = %s WHERE leaf_pub = %s`, a.p(1), a.p(2))
	res, err := a.db.ExecContext(ctx, query, store.StatusRetired, leafPub)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (a *Adapter) UpsertProfile(ctx context.Context, prof store.ProfileRecord) error {
	if prof.Revision > math.MaxInt64 {
		return store.ErrConflict
	}
	query := fmt.Sprintf(
		`INSERT INTO profiles (leaf_pub, revision, signed_profile_bytes, updated_at_ms)
		 VALUES (%s, %s, %s, %s)
		 ON CONFLICT (leaf_pub) DO UPDATE SET
		   revision = EXCLUDED.revision,
		   signed_profile_bytes = EXCLUDED.signed_profile_bytes,
		   updated_at_ms = EXCLUDED.updated_at_ms
		 WHERE profiles.revision < EXCLUDED.revision`,
		a.p(1), a.p(2), a.p(3), a.p(4),
	)
	res, err := a.db.ExecContext(ctx, query, prof.LeafPub, int64(prof.Revision), prof.SignedProfileBytes, prof.UpdatedAtMs)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return store.ErrConflict
	}
	return nil
}

func (a *Adapter) GetProfile(ctx context.Context, leafPub []byte) (store.ProfileRecord, error) {
	var rec store.ProfileRecord
	var rev int64
	query := fmt.Sprintf(
		`SELECT leaf_pub, revision, signed_profile_bytes, updated_at_ms FROM profiles WHERE leaf_pub = %s`,
		a.p(1),
	)
	err := a.db.QueryRowContext(ctx, query, leafPub).Scan(&rec.LeafPub, &rev, &rec.SignedProfileBytes, &rec.UpdatedAtMs)
	if errors.Is(err, sql.ErrNoRows) {
		return rec, store.ErrNotFound
	}
	rec.Revision = uint64(rev)
	return rec, err
}

func (a *Adapter) CreateChannel(ctx context.Context, ch store.ChannelRecord, owner store.MemberRecord) error {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	joinPolicy := ch.JoinPolicy
	if joinPolicy == "" {
		joinPolicy = protocol.JoinPolicyToken
	}
	insCh := fmt.Sprintf(
		`INSERT INTO channels (channel_id, host_server, slug, kind, title, join_token_hash, join_policy, allow_same_root, next_seq, created_at_ms)
		 VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s)`,
		a.p(1), a.p(2), a.p(3), a.p(4), a.p(5), a.p(6), a.p(7), a.p(8), a.p(9), a.p(10),
	)
	if _, err := tx.ExecContext(
		ctx, insCh,
		ch.ChannelID[:], ch.HostServer, ch.Slug, ch.Kind, ch.Title,
		nullableBytes(ch.JoinTokenHash), joinPolicy, boolToInt(ch.AllowSameRoot), int64(ch.NextSeq), ch.CreatedAtMs,
	); err != nil {
		if isUniqueViolation(err) {
			return store.ErrConflict
		}
		return err
	}

	state := owner.State
	if state == "" {
		state = store.MemberStateActive
	}
	insMem := fmt.Sprintf(
		`INSERT INTO channel_members (channel_id, leaf_pub, root_pub, role, joined_seq, state)
		 VALUES (%s, %s, %s, %s, %s, %s)`,
		a.p(1), a.p(2), a.p(3), a.p(4), a.p(5), a.p(6),
	)
	if _, err := tx.ExecContext(ctx, insMem, ch.ChannelID[:], owner.LeafPub, owner.RootPub, owner.Role, int64(owner.JoinedSeq), state); err != nil {
		return err
	}
	return tx.Commit()
}

func (a *Adapter) UpdateChannel(ctx context.Context, channelID [16]byte, title string, joinPolicy string, allowSameRoot bool, updateTokenHash bool, tokenHash []byte) (store.ChannelRecord, error) {
	if joinPolicy == "" {
		joinPolicy = protocol.JoinPolicyToken
	}
	var err error
	if updateTokenHash {
		query := fmt.Sprintf(
			`UPDATE channels SET title = %s, join_policy = %s, allow_same_root = %s, join_token_hash = %s WHERE channel_id = %s`,
			a.p(1), a.p(2), a.p(3), a.p(4), a.p(5),
		)
		_, err = a.db.ExecContext(ctx, query, title, joinPolicy, boolToInt(allowSameRoot), nullableBytes(tokenHash), channelID[:])
	} else {
		query := fmt.Sprintf(
			`UPDATE channels SET title = %s, join_policy = %s, allow_same_root = %s WHERE channel_id = %s`,
			a.p(1), a.p(2), a.p(3), a.p(4),
		)
		_, err = a.db.ExecContext(ctx, query, title, joinPolicy, boolToInt(allowSameRoot), channelID[:])
	}
	if err != nil {
		return store.ChannelRecord{}, err
	}
	return a.GetChannelByID(ctx, channelID)
}

func (a *Adapter) DeleteChannel(ctx context.Context, channelID [16]byte) error {
	query := fmt.Sprintf(`DELETE FROM channels WHERE channel_id = %s`, a.p(1))
	res, err := a.db.ExecContext(ctx, query, channelID[:])
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return store.ErrNotFound
	}
	return nil
}

func scanChannel(scanner interface{ Scan(...any) error }) (store.ChannelRecord, error) {
	var rec store.ChannelRecord
	var idRaw, hashRaw []byte
	var allowSameRoot, nextSeq int64
	if err := scanner.Scan(&idRaw, &rec.HostServer, &rec.Slug, &rec.Kind, &rec.Title, &hashRaw, &rec.JoinPolicy, &allowSameRoot, &nextSeq, &rec.CreatedAtMs); err != nil {
		return rec, err
	}
	rec.ChannelID = toID(idRaw)
	rec.JoinTokenHash = hashRaw
	if rec.JoinPolicy == "" {
		rec.JoinPolicy = protocol.JoinPolicyToken
	}
	rec.AllowSameRoot = intToBool(allowSameRoot)
	rec.NextSeq = uint64(nextSeq)
	return rec, nil
}

func (a *Adapter) GetChannelByID(ctx context.Context, channelID [16]byte) (store.ChannelRecord, error) {
	query := fmt.Sprintf(
		`SELECT channel_id, host_server, slug, kind, title, join_token_hash, join_policy, allow_same_root, next_seq, created_at_ms
		 FROM channels WHERE channel_id = %s`,
		a.p(1),
	)
	rec, err := scanChannel(a.db.QueryRowContext(ctx, query, channelID[:]))
	if errors.Is(err, sql.ErrNoRows) {
		return rec, store.ErrNotFound
	}
	return rec, err
}

func (a *Adapter) ResolveChannelBySlug(ctx context.Context, slug string) (store.ChannelRecord, error) {
	query := fmt.Sprintf(
		`SELECT channel_id, host_server, slug, kind, title, join_token_hash, join_policy, allow_same_root, next_seq, created_at_ms
		 FROM channels WHERE slug = %s`,
		a.p(1),
	)
	rec, err := scanChannel(a.db.QueryRowContext(ctx, query, slug))
	if errors.Is(err, sql.ErrNoRows) {
		return rec, store.ErrNotFound
	}
	return rec, err
}

func (a *Adapter) ListPublicChannels(ctx context.Context) ([]store.ChannelRecord, error) {
	query := fmt.Sprintf(
		`SELECT channel_id, host_server, slug, kind, title, join_token_hash, join_policy, allow_same_root, next_seq, created_at_ms
		 FROM channels WHERE kind = %s ORDER BY created_at_ms ASC`,
		a.p(1),
	)
	rows, err := a.db.QueryContext(ctx, query, protocol.ChannelKindPublic)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []store.ChannelRecord
	for rows.Next() {
		rec, err := scanChannel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (a *Adapter) ListChannelsByRoot(ctx context.Context, rootPub []byte) ([]store.ChannelRecord, error) {
	query := fmt.Sprintf(
		`SELECT DISTINCT c.channel_id, c.host_server, c.slug, c.kind, c.title, c.join_token_hash, c.join_policy, c.allow_same_root, c.next_seq, c.created_at_ms
		 FROM channels c
		 JOIN channel_members m ON m.channel_id = c.channel_id
		 WHERE m.root_pub = %s AND m.state = %s
		 ORDER BY c.created_at_ms ASC`,
		a.p(1), a.p(2),
	)
	rows, err := a.db.QueryContext(ctx, query, rootPub, store.MemberStateActive)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []store.ChannelRecord
	for rows.Next() {
		rec, err := scanChannel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (a *Adapter) JoinChannel(ctx context.Context, m store.MemberRecord) (uint64, error) {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var banExists int64
	banQuery := fmt.Sprintf(`SELECT 1 FROM channel_root_bans WHERE channel_id = %s AND root_pub = %s`, a.p(1), a.p(2))
	err = tx.QueryRowContext(ctx, banQuery, m.ChannelID[:], m.RootPub).Scan(&banExists)
	if err == nil {
		return 0, store.ErrChannelBanned
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}

	var nextSeq int64
	seqQuery := fmt.Sprintf(`SELECT next_seq FROM channels WHERE channel_id = %s`, a.p(1))
	err = tx.QueryRowContext(ctx, seqQuery, m.ChannelID[:]).Scan(&nextSeq)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, store.ErrNotFound
	}
	if err != nil {
		return 0, err
	}

	role := m.Role
	if role == "" {
		role = protocol.MemberRoleMember
	}
	state := m.State
	if state == "" {
		state = store.MemberStateActive
	}
	ins := fmt.Sprintf(
		`INSERT INTO channel_members (channel_id, leaf_pub, root_pub, role, joined_seq, state)
		 VALUES (%s, %s, %s, %s, %s, %s)`,
		a.p(1), a.p(2), a.p(3), a.p(4), a.p(5), a.p(6),
	)
	if _, err := tx.ExecContext(ctx, ins, m.ChannelID[:], m.LeafPub, m.RootPub, role, nextSeq, state); err != nil {
		if isUniqueViolation(err) {
			return 0, store.ErrConflict
		}
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return uint64(nextSeq), nil
}

func roleRank(role string) int {
	switch role {
	case protocol.MemberRoleOwner:
		return 3
	case protocol.MemberRoleAdmin:
		return 2
	case protocol.MemberRoleMember:
		return 1
	default:
		return 0
	}
}

func (a *Adapter) LeaveChannel(ctx context.Context, channelID [16]byte, leafPub []byte) error {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var role, kind string
	sel := fmt.Sprintf(
		`SELECT m.role, c.kind FROM channel_members m
		 JOIN channels c ON c.channel_id = m.channel_id
		 WHERE m.channel_id = %s AND m.leaf_pub = %s`,
		a.p(1), a.p(2),
	)
	err = tx.QueryRowContext(ctx, sel, channelID[:], leafPub).Scan(&role, &kind)
	if errors.Is(err, sql.ErrNoRows) {
		return store.ErrNotFound
	}
	if err != nil {
		return err
	}
	if role == protocol.MemberRoleOwner && (kind == protocol.ChannelKindPublic || kind == protocol.ChannelKindPrivate || kind == protocol.ChannelKindPersonal) {
		return store.ErrCannotLeaveAsOwner
	}
	if kind == protocol.ChannelKindDM {
		return store.ErrForbidden
	}

	del := fmt.Sprintf(`DELETE FROM channel_members WHERE channel_id = %s AND leaf_pub = %s`, a.p(1), a.p(2))
	if _, err := tx.ExecContext(ctx, del, channelID[:], leafPub); err != nil {
		return err
	}
	return tx.Commit()
}

func (a *Adapter) SetMemberRole(ctx context.Context, channelID [16]byte, actorLeaf, targetLeaf []byte, newRole string) error {
	if roleRank(newRole) == 0 {
		return store.ErrForbidden
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var actorRole string
	selRole := fmt.Sprintf(`SELECT role FROM channel_members WHERE channel_id = %s AND leaf_pub = %s AND state = %s`, a.p(1), a.p(2), a.p(3))
	if err := tx.QueryRowContext(ctx, selRole, channelID[:], actorLeaf, store.MemberStateActive).Scan(&actorRole); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.ErrForbidden
		}
		return err
	}
	if actorRole != protocol.MemberRoleOwner {
		return store.ErrForbidden
	}

	var targetRole string
	if err := tx.QueryRowContext(ctx, selRole, channelID[:], targetLeaf, store.MemberStateActive).Scan(&targetRole); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.ErrNotFound
		}
		return err
	}
	if bytes.Equal(actorLeaf, targetLeaf) && newRole != protocol.MemberRoleOwner {
		return store.ErrForbidden
	}

	upd := fmt.Sprintf(`UPDATE channel_members SET role = %s WHERE channel_id = %s AND leaf_pub = %s`, a.p(1), a.p(2), a.p(3))
	if _, err := tx.ExecContext(ctx, upd, newRole, channelID[:], targetLeaf); err != nil {
		return err
	}
	if newRole == protocol.MemberRoleOwner && !bytes.Equal(actorLeaf, targetLeaf) {
		if _, err := tx.ExecContext(ctx, upd, protocol.MemberRoleAdmin, channelID[:], actorLeaf); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (a *Adapter) BanLeafWithShadowFreeze(ctx context.Context, channelID [16]byte, actorLeaf, targetLeaf []byte, nowMs int64) (store.BanResult, error) {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return store.BanResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var actorRole string
	var actorRoot []byte
	selActor := fmt.Sprintf(`SELECT role, root_pub FROM channel_members WHERE channel_id = %s AND leaf_pub = %s AND state = %s`, a.p(1), a.p(2), a.p(3))
	if err := tx.QueryRowContext(ctx, selActor, channelID[:], actorLeaf, store.MemberStateActive).Scan(&actorRole, &actorRoot); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.BanResult{}, store.ErrForbidden
		}
		return store.BanResult{}, err
	}
	actorRank := roleRank(actorRole)
	if actorRank < roleRank(protocol.MemberRoleAdmin) {
		return store.BanResult{}, store.ErrForbidden
	}

	var targetRole string
	var targetRoot []byte
	selTarget := fmt.Sprintf(`SELECT role, root_pub FROM channel_members WHERE channel_id = %s AND leaf_pub = %s`, a.p(1), a.p(2))
	if err := tx.QueryRowContext(ctx, selTarget, channelID[:], targetLeaf).Scan(&targetRole, &targetRoot); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.BanResult{}, store.ErrNotFound
		}
		return store.BanResult{}, err
	}
	if roleRank(targetRole) >= actorRank && !bytes.Equal(actorRoot, targetRoot) {
		return store.BanResult{}, store.ErrForbidden
	}
	if bytes.Equal(actorRoot, targetRoot) && (bytes.Equal(actorLeaf, targetLeaf) || roleRank(targetRole) >= actorRank) {
		return store.BanResult{}, store.ErrForbidden
	}

	maxTargetRank := roleRank(targetRole)
	rootRolesQuery := fmt.Sprintf(`SELECT role FROM channel_members WHERE channel_id = %s AND root_pub = %s AND state = %s`, a.p(1), a.p(2), a.p(3))
	rows, err := tx.QueryContext(ctx, rootRolesQuery, channelID[:], targetRoot, store.MemberStateActive)
	if err != nil {
		return store.BanResult{}, err
	}
	for rows.Next() {
		var r string
		if err := rows.Scan(&r); err != nil {
			_ = rows.Close()
			return store.BanResult{}, err
		}
		if rk := roleRank(r); rk > maxTargetRank {
			maxTargetRank = rk
		}
	}
	if err := rows.Close(); err != nil {
		return store.BanResult{}, err
	}

	delTarget := fmt.Sprintf(`DELETE FROM channel_members WHERE channel_id = %s AND leaf_pub = %s`, a.p(1), a.p(2))
	if _, err := tx.ExecContext(ctx, delTarget, channelID[:], targetLeaf); err != nil {
		return store.BanResult{}, err
	}

	if bytes.Equal(actorRoot, targetRoot) {
		if err := tx.Commit(); err != nil {
			return store.BanResult{}, err
		}
		return store.BanResult{
			TargetRemoved: true,
		}, nil
	}

	if maxTargetRank >= actorRank {
		if err := tx.Commit(); err != nil {
			return store.BanResult{}, err
		}
		return store.BanResult{
			TargetRemoved:     true,
			HighPrivAlertRoot: append([]byte(nil), targetRoot...),
		}, nil
	}

	insBan := fmt.Sprintf(
		`INSERT INTO channel_root_bans (channel_id, root_pub, banned_at_ms) VALUES (%s, %s, %s)
		 ON CONFLICT (channel_id, root_pub) DO NOTHING`,
		a.p(1), a.p(2), a.p(3),
	)
	if _, err := tx.ExecContext(ctx, insBan, channelID[:], targetRoot, nowMs); err != nil {
		return store.BanResult{}, err
	}
	freezeSiblings := fmt.Sprintf(
		`UPDATE channel_members SET state = %s WHERE channel_id = %s AND root_pub = %s AND state = %s`,
		a.p(1), a.p(2), a.p(3), a.p(4),
	)
	if _, err := tx.ExecContext(ctx, freezeSiblings, store.MemberStateShadowFrozen, channelID[:], targetRoot, store.MemberStateActive); err != nil {
		return store.BanResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return store.BanResult{}, err
	}
	return store.BanResult{
		TargetRemoved:    true,
		ShadowFrozenRoot: append([]byte(nil), targetRoot...),
	}, nil
}

func (a *Adapter) IsRootBanned(ctx context.Context, channelID [16]byte, rootPub []byte) (bool, error) {
	var exists int64
	query := fmt.Sprintf(`SELECT 1 FROM channel_root_bans WHERE channel_id = %s AND root_pub = %s`, a.p(1), a.p(2))
	err := a.db.QueryRowContext(ctx, query, channelID[:], rootPub).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (a *Adapter) SharesContextChannel(ctx context.Context, viewerRoot, targetLeaf []byte, contextChannelID [16]byte) (bool, error) {
	var exists int64
	query := fmt.Sprintf(
		`SELECT 1 FROM channel_members v
		 JOIN channel_members t ON t.channel_id = v.channel_id
		 WHERE v.channel_id = %s AND v.root_pub = %s AND v.state = %s
		   AND t.leaf_pub = %s AND t.state = %s
		 LIMIT 1`,
		a.p(1), a.p(2), a.p(3), a.p(4), a.p(5),
	)
	err := a.db.QueryRowContext(ctx, query, contextChannelID[:], viewerRoot, store.MemberStateActive, targetLeaf, store.MemberStateActive).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func scanMember(scanner interface{ Scan(...any) error }) (store.MemberRecord, error) {
	var rec store.MemberRecord
	var chRaw []byte
	var joinedSeq int64
	if err := scanner.Scan(&chRaw, &rec.LeafPub, &rec.RootPub, &rec.Role, &joinedSeq, &rec.State); err != nil {
		return rec, err
	}
	rec.ChannelID = toID(chRaw)
	rec.JoinedSeq = uint64(joinedSeq)
	return rec, nil
}

func (a *Adapter) GetMember(ctx context.Context, channelID [16]byte, leafPub []byte) (store.MemberRecord, error) {
	query := fmt.Sprintf(
		`SELECT channel_id, leaf_pub, root_pub, role, joined_seq, state
		 FROM channel_members WHERE channel_id = %s AND leaf_pub = %s`,
		a.p(1), a.p(2),
	)
	rec, err := scanMember(a.db.QueryRowContext(ctx, query, channelID[:], leafPub))
	if errors.Is(err, sql.ErrNoRows) {
		return rec, store.ErrNotFound
	}
	return rec, err
}

func (a *Adapter) ListActiveMembers(ctx context.Context, channelID [16]byte) ([]store.MemberRecord, error) {
	query := fmt.Sprintf(
		`SELECT channel_id, leaf_pub, root_pub, role, joined_seq, state
		 FROM channel_members WHERE channel_id = %s AND state = %s
		 ORDER BY joined_seq ASC`,
		a.p(1), a.p(2),
	)
	rows, err := a.db.QueryContext(ctx, query, channelID[:], store.MemberStateActive)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []store.MemberRecord
	for rows.Next() {
		rec, err := scanMember(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (a *Adapter) ListActiveMembersByRoot(ctx context.Context, channelID [16]byte, rootPub []byte) ([]store.MemberRecord, error) {
	query := fmt.Sprintf(
		`SELECT channel_id, leaf_pub, root_pub, role, joined_seq, state
		 FROM channel_members WHERE channel_id = %s AND root_pub = %s AND state = %s`,
		a.p(1), a.p(2), a.p(3),
	)
	rows, err := a.db.QueryContext(ctx, query, channelID[:], rootPub, store.MemberStateActive)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []store.MemberRecord
	for rows.Next() {
		rec, err := scanMember(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (a *Adapter) CreateDMSession(ctx context.Context, ch store.ChannelRecord, dm store.DMSessionRecord) error {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	insCh := fmt.Sprintf(
		`INSERT INTO channels (channel_id, host_server, slug, kind, title, join_token_hash, next_seq, created_at_ms)
		 VALUES (%s, %s, %s, %s, %s, NULL, 0, %s)`,
		a.p(1), a.p(2), a.p(3), a.p(4), a.p(5), a.p(6),
	)
	if _, err := tx.ExecContext(ctx, insCh, ch.ChannelID[:], ch.HostServer, ch.Slug, protocol.ChannelKindDM, ch.Title, ch.CreatedAtMs); err != nil {
		return err
	}

	insMem := fmt.Sprintf(
		`INSERT INTO channel_members (channel_id, leaf_pub, root_pub, role, joined_seq, state)
		 VALUES (%s, %s, %s, %s, 0, %s)`,
		a.p(1), a.p(2), a.p(3), a.p(4), a.p(5),
	)
	if _, err := tx.ExecContext(ctx, insMem, ch.ChannelID[:], dm.InitiatorLeaf, dm.InitiatorRoot, protocol.MemberRoleMember, store.MemberStateActive); err != nil {
		return err
	}
	if !dm.SilentRejected {
		if _, err := tx.ExecContext(ctx, insMem, ch.ChannelID[:], dm.TargetLeaf, dm.TargetRoot, protocol.MemberRoleMember, store.MemberStateActive); err != nil {
			return err
		}
	}

	insDM := fmt.Sprintf(
		`INSERT INTO dm_sessions (channel_id, initiator_leaf, initiator_root, target_leaf, target_root, state, silent_rejected, expires_at_ms, created_at_ms)
		 VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s)`,
		a.p(1), a.p(2), a.p(3), a.p(4), a.p(5), a.p(6), a.p(7), a.p(8), a.p(9),
	)
	if _, err := tx.ExecContext(
		ctx, insDM,
		dm.ChannelID[:], dm.InitiatorLeaf, dm.InitiatorRoot, dm.TargetLeaf, dm.TargetRoot,
		dm.State, boolToInt(dm.SilentRejected), dm.ExpiresAtMs, dm.CreatedAtMs,
	); err != nil {
		return err
	}
	return tx.Commit()
}

func scanDMSession(scanner interface{ Scan(...any) error }) (store.DMSessionRecord, error) {
	var rec store.DMSessionRecord
	var chRaw []byte
	var silent int64
	if err := scanner.Scan(
		&chRaw, &rec.InitiatorLeaf, &rec.InitiatorRoot, &rec.TargetLeaf, &rec.TargetRoot,
		&rec.State, &silent, &rec.ExpiresAtMs, &rec.CreatedAtMs,
	); err != nil {
		return rec, err
	}
	rec.ChannelID = toID(chRaw)
	rec.SilentRejected = intToBool(silent)
	return rec, nil
}

func (a *Adapter) GetDMSession(ctx context.Context, channelID [16]byte) (store.DMSessionRecord, error) {
	query := fmt.Sprintf(
		`SELECT channel_id, initiator_leaf, initiator_root, target_leaf, target_root, state, silent_rejected, expires_at_ms, created_at_ms
		 FROM dm_sessions WHERE channel_id = %s`,
		a.p(1),
	)
	rec, err := scanDMSession(a.db.QueryRowContext(ctx, query, channelID[:]))
	if errors.Is(err, sql.ErrNoRows) {
		return rec, store.ErrNotFound
	}
	return rec, err
}

func (a *Adapter) AcceptDMSession(ctx context.Context, channelID [16]byte, targetRoot []byte, nowMs int64) (store.DMSessionRecord, error) {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return store.DMSessionRecord{}, err
	}
	defer func() { _ = tx.Rollback() }()

	sel := fmt.Sprintf(
		`SELECT channel_id, initiator_leaf, initiator_root, target_leaf, target_root, state, silent_rejected, expires_at_ms, created_at_ms
		 FROM dm_sessions WHERE channel_id = %s`,
		a.p(1),
	)
	rec, err := scanDMSession(tx.QueryRowContext(ctx, sel, channelID[:]))
	if errors.Is(err, sql.ErrNoRows) {
		return rec, store.ErrNotFound
	}
	if err != nil {
		return rec, err
	}
	if !bytes.Equal(rec.TargetRoot, targetRoot) || rec.State != protocol.DMStatePending || rec.SilentRejected || (rec.ExpiresAtMs > 0 && nowMs >= rec.ExpiresAtMs) {
		return rec, store.ErrForbidden
	}
	upd := fmt.Sprintf(`UPDATE dm_sessions SET state = %s WHERE channel_id = %s AND state = %s`, a.p(1), a.p(2), a.p(3))
	res, err := tx.ExecContext(ctx, upd, protocol.DMStateActive, channelID[:], protocol.DMStatePending)
	if err != nil {
		return rec, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return rec, store.ErrForbidden
	}
	rec.State = protocol.DMStateActive
	return rec, tx.Commit()
}

func (a *Adapter) RejectDMSession(ctx context.Context, channelID [16]byte, targetRoot []byte, silent bool) (store.DMSessionRecord, error) {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return store.DMSessionRecord{}, err
	}
	defer func() { _ = tx.Rollback() }()

	sel := fmt.Sprintf(
		`SELECT channel_id, initiator_leaf, initiator_root, target_leaf, target_root, state, silent_rejected, expires_at_ms, created_at_ms
		 FROM dm_sessions WHERE channel_id = %s`,
		a.p(1),
	)
	rec, err := scanDMSession(tx.QueryRowContext(ctx, sel, channelID[:]))
	if errors.Is(err, sql.ErrNoRows) {
		return rec, store.ErrNotFound
	}
	if err != nil {
		return rec, err
	}
	if !bytes.Equal(rec.TargetRoot, targetRoot) || rec.State != protocol.DMStatePending {
		return rec, store.ErrForbidden
	}

	delDeltas := fmt.Sprintf(`DELETE FROM buffered_deltas WHERE channel_id = %s`, a.p(1))
	if _, err := tx.ExecContext(ctx, delDeltas, channelID[:]); err != nil {
		return rec, err
	}

	if silent {
		upd := fmt.Sprintf(`UPDATE dm_sessions SET silent_rejected = 1 WHERE channel_id = %s`, a.p(1))
		if _, err := tx.ExecContext(ctx, upd, channelID[:]); err != nil {
			return rec, err
		}
		delTargetMem := fmt.Sprintf(`DELETE FROM channel_members WHERE channel_id = %s AND root_pub = %s`, a.p(1), a.p(2))
		if _, err := tx.ExecContext(ctx, delTargetMem, channelID[:], targetRoot); err != nil {
			return rec, err
		}
		rec.SilentRejected = true
	} else {
		upd := fmt.Sprintf(`UPDATE dm_sessions SET state = %s WHERE channel_id = %s`, a.p(1), a.p(2))
		if _, err := tx.ExecContext(ctx, upd, protocol.DMStateRejected, channelID[:]); err != nil {
			return rec, err
		}
		rec.State = protocol.DMStateRejected
	}
	return rec, tx.Commit()
}

func (a *Adapter) DestroyDMSession(ctx context.Context, channelID [16]byte, actorRoot []byte) (store.DMSessionRecord, error) {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return store.DMSessionRecord{}, err
	}
	defer func() { _ = tx.Rollback() }()

	sel := fmt.Sprintf(
		`SELECT channel_id, initiator_leaf, initiator_root, target_leaf, target_root, state, silent_rejected, expires_at_ms, created_at_ms
		 FROM dm_sessions WHERE channel_id = %s`,
		a.p(1),
	)
	rec, err := scanDMSession(tx.QueryRowContext(ctx, sel, channelID[:]))
	if errors.Is(err, sql.ErrNoRows) {
		return rec, store.ErrNotFound
	}
	if err != nil {
		return rec, err
	}
	if !bytes.Equal(rec.InitiatorRoot, actorRoot) && !bytes.Equal(rec.TargetRoot, actorRoot) {
		return rec, store.ErrForbidden
	}
	upd := fmt.Sprintf(`UPDATE dm_sessions SET state = %s WHERE channel_id = %s`, a.p(1), a.p(2))
	if _, err := tx.ExecContext(ctx, upd, protocol.DMStateDestroyed, channelID[:]); err != nil {
		return rec, err
	}
	rec.State = protocol.DMStateDestroyed
	return rec, tx.Commit()
}

func (a *Adapter) SweepExpiredDMSessions(ctx context.Context, nowMs int64) ([]store.DMSessionRecord, error) {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	sel := fmt.Sprintf(
		`SELECT channel_id, initiator_leaf, initiator_root, target_leaf, target_root, state, silent_rejected, expires_at_ms, created_at_ms
		 FROM dm_sessions WHERE state = %s AND expires_at_ms <= %s`,
		a.p(1), a.p(2),
	)
	rows, err := tx.QueryContext(ctx, sel, protocol.DMStatePending, nowMs)
	if err != nil {
		return nil, err
	}
	var expired []store.DMSessionRecord
	for rows.Next() {
		rec, err := scanDMSession(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		expired = append(expired, rec)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	upd := fmt.Sprintf(`UPDATE dm_sessions SET state = %s WHERE channel_id = %s AND state = %s`, a.p(1), a.p(2), a.p(3))
	delDeltas := fmt.Sprintf(`DELETE FROM buffered_deltas WHERE channel_id = %s`, a.p(1))
	var actuallyExpired []store.DMSessionRecord
	for i := range expired {
		res, err := tx.ExecContext(ctx, upd, protocol.DMStateExpired, expired[i].ChannelID[:], protocol.DMStatePending)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, delDeltas, expired[i].ChannelID[:]); err != nil {
			return nil, err
		}
		expired[i].State = protocol.DMStateExpired
		actuallyExpired = append(actuallyExpired, expired[i])
	}
	return actuallyExpired, tx.Commit()
}

func (a *Adapter) AddRootBlock(ctx context.Context, blockerRoot, blockedRoot []byte, nowMs int64) error {
	query := fmt.Sprintf(
		`INSERT INTO root_blocks (blocker_root, blocked_root, created_at_ms) VALUES (%s, %s, %s)
		 ON CONFLICT (blocker_root, blocked_root) DO NOTHING`,
		a.p(1), a.p(2), a.p(3),
	)
	_, err := a.db.ExecContext(ctx, query, blockerRoot, blockedRoot, nowMs)
	return err
}

func (a *Adapter) RemoveRootBlock(ctx context.Context, blockerRoot, blockedRoot []byte) error {
	query := fmt.Sprintf(`DELETE FROM root_blocks WHERE blocker_root = %s AND blocked_root = %s`, a.p(1), a.p(2))
	_, err := a.db.ExecContext(ctx, query, blockerRoot, blockedRoot)
	return err
}

func (a *Adapter) IsRootBlocked(ctx context.Context, blockerRoot, blockedRoot []byte) (bool, error) {
	var exists int64
	query := fmt.Sprintf(`SELECT 1 FROM root_blocks WHERE blocker_root = %s AND blocked_root = %s`, a.p(1), a.p(2))
	err := a.db.QueryRowContext(ctx, query, blockerRoot, blockedRoot).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (a *Adapter) AppendDelta(ctx context.Context, channelID [16]byte, targetLeaf []byte, messageID [16]byte, senderLeaf []byte, serverTimeMs, expiresAtMs int64, seal func(seq uint64) ([]byte, error)) (store.DeltaRecord, error) {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return store.DeltaRecord{}, err
	}
	defer func() { _ = tx.Rollback() }()

	updSeq := fmt.Sprintf(`UPDATE channels SET next_seq = next_seq + 1 WHERE channel_id = %s`, a.p(1))
	res, err := tx.ExecContext(ctx, updSeq, channelID[:])
	if err != nil {
		return store.DeltaRecord{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return store.DeltaRecord{}, err
	}
	if n == 0 {
		return store.DeltaRecord{}, store.ErrNotFound
	}

	var seq int64
	selSeq := fmt.Sprintf(`SELECT next_seq FROM channels WHERE channel_id = %s`, a.p(1))
	if err := tx.QueryRowContext(ctx, selSeq, channelID[:]).Scan(&seq); err != nil {
		return store.DeltaRecord{}, err
	}

	sealed, err := seal(uint64(seq))
	if err != nil {
		return store.DeltaRecord{}, err
	}

	var msgIDArg any
	if messageID != ([16]byte{}) {
		msgIDArg = messageID[:]
	}
	ins := fmt.Sprintf(
		`INSERT INTO buffered_deltas (channel_id, channel_seq, server_time_ms, target_leaf, message_id, sender_leaf, sealed_bytes, expires_at_ms)
		 VALUES (%s, %s, %s, %s, %s, %s, %s, %s)`,
		a.p(1), a.p(2), a.p(3), a.p(4), a.p(5), a.p(6), a.p(7), a.p(8),
	)
	if _, err := tx.ExecContext(ctx, ins, channelID[:], seq, serverTimeMs, nullableBytes(targetLeaf), msgIDArg, nullableBytes(senderLeaf), sealed, expiresAtMs); err != nil {
		if isUniqueViolation(err) {
			return store.DeltaRecord{}, store.ErrConflict
		}
		return store.DeltaRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return store.DeltaRecord{}, err
	}
	return store.DeltaRecord{
		ChannelID:    channelID,
		ChannelSeq:   uint64(seq),
		ServerTimeMs: serverTimeMs,
		TargetLeaf:   append([]byte(nil), targetLeaf...),
		MessageID:    messageID,
		SenderLeaf:   append([]byte(nil), senderLeaf...),
		SealedBytes:  sealed,
		ExpiresAtMs:  expiresAtMs,
	}, nil
}

func (a *Adapter) RetractDelta(ctx context.Context, channelID, targetMessageID [16]byte, senderLeaf []byte, serverTimeMs, expiresAtMs int64, sealNotice func(seq uint64) ([]byte, error)) (store.DeltaRecord, error) {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return store.DeltaRecord{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var origSender []byte
	selOrig := fmt.Sprintf(`SELECT sender_leaf FROM buffered_deltas WHERE channel_id = %s AND message_id = %s`, a.p(1), a.p(2))
	err = tx.QueryRowContext(ctx, selOrig, channelID[:], targetMessageID[:]).Scan(&origSender)
	if err == nil {
		if !bytes.Equal(origSender, senderLeaf) {
			return store.DeltaRecord{}, store.ErrForbidden
		}
		del := fmt.Sprintf(`DELETE FROM buffered_deltas WHERE channel_id = %s AND message_id = %s AND sender_leaf = %s`, a.p(1), a.p(2), a.p(3))
		if _, err := tx.ExecContext(ctx, del, channelID[:], targetMessageID[:], senderLeaf); err != nil {
			return store.DeltaRecord{}, err
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return store.DeltaRecord{}, err
	}

	updSeq := fmt.Sprintf(`UPDATE channels SET next_seq = next_seq + 1 WHERE channel_id = %s`, a.p(1))
	res, err := tx.ExecContext(ctx, updSeq, channelID[:])
	if err != nil {
		return store.DeltaRecord{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return store.DeltaRecord{}, store.ErrNotFound
	}
	var seq int64
	selSeq := fmt.Sprintf(`SELECT next_seq FROM channels WHERE channel_id = %s`, a.p(1))
	if err := tx.QueryRowContext(ctx, selSeq, channelID[:]).Scan(&seq); err != nil {
		return store.DeltaRecord{}, err
	}
	sealed, err := sealNotice(uint64(seq))
	if err != nil {
		return store.DeltaRecord{}, err
	}
	ins := fmt.Sprintf(
		`INSERT INTO buffered_deltas (channel_id, channel_seq, server_time_ms, target_leaf, message_id, sender_leaf, sealed_bytes, expires_at_ms)
		 VALUES (%s, %s, %s, NULL, NULL, %s, %s, %s)`,
		a.p(1), a.p(2), a.p(3), a.p(4), a.p(5), a.p(6),
	)
	if _, err := tx.ExecContext(ctx, ins, channelID[:], seq, serverTimeMs, senderLeaf, sealed, expiresAtMs); err != nil {
		return store.DeltaRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return store.DeltaRecord{}, err
	}
	return store.DeltaRecord{
		ChannelID:    channelID,
		ChannelSeq:   uint64(seq),
		ServerTimeMs: serverTimeMs,
		SenderLeaf:   append([]byte(nil), senderLeaf...),
		SealedBytes:  sealed,
		ExpiresAtMs:  expiresAtMs,
	}, nil
}

func (a *Adapter) PutMediaObject(ctx context.Context, obj store.MediaObjectRecord) error {
	state := obj.UploadState
	if state == "" {
		state = "committed"
	}
	query := fmt.Sprintf(
		`INSERT INTO media_objects (object_id, channel_id, storage_key, content_type, size_bytes, upload_state, uploader_leaf, expires_at_ms, created_at_ms)
		 VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s)`,
		a.p(1), a.p(2), a.p(3), a.p(4), a.p(5), a.p(6), a.p(7), a.p(8), a.p(9),
	)
	_, err := a.db.ExecContext(ctx, query, obj.ObjectID[:], obj.ChannelID[:], obj.StorageKey, obj.ContentType, obj.SizeBytes, state, nullableBytes(obj.UploaderLeaf), obj.ExpiresAtMs, obj.CreatedAtMs)
	return err
}

func (a *Adapter) GetMediaObject(ctx context.Context, objectID [16]byte) (store.MediaObjectRecord, error) {
	var rec store.MediaObjectRecord
	var oRaw, cRaw []byte
	query := fmt.Sprintf(
		`SELECT object_id, channel_id, storage_key, content_type, size_bytes, upload_state, uploader_leaf, expires_at_ms, created_at_ms
		 FROM media_objects WHERE object_id = %s`,
		a.p(1),
	)
	err := a.db.QueryRowContext(ctx, query, objectID[:]).Scan(&oRaw, &cRaw, &rec.StorageKey, &rec.ContentType, &rec.SizeBytes, &rec.UploadState, &rec.UploaderLeaf, &rec.ExpiresAtMs, &rec.CreatedAtMs)
	if errors.Is(err, sql.ErrNoRows) {
		return rec, store.ErrNotFound
	}
	rec.ObjectID = toID(oRaw)
	rec.ChannelID = toID(cRaw)
	return rec, err
}

func (a *Adapter) UpdateMediaObjectByKey(ctx context.Context, storageKey string, sizeBytes int64, uploadState string) (bool, error) {
	query := fmt.Sprintf(
		`UPDATE media_objects SET size_bytes = %s, upload_state = %s WHERE storage_key = %s AND upload_state = %s`,
		a.p(1), a.p(2), a.p(3), a.p(4),
	)
	res, err := a.db.ExecContext(ctx, query, sizeBytes, uploadState, storageKey, "pending")
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (a *Adapter) CommitMediaObject(ctx context.Context, objectID [16]byte, sizeBytes int64, expiresAtMs int64) error {
	query := fmt.Sprintf(
		`UPDATE media_objects SET size_bytes = %s, upload_state = %s, expires_at_ms = %s WHERE object_id = %s`,
		a.p(1), a.p(2), a.p(3), a.p(4),
	)
	res, err := a.db.ExecContext(ctx, query, sizeBytes, "committed", expiresAtMs, objectID[:])
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (a *Adapter) DeleteMediaObject(ctx context.Context, objectID [16]byte) error {
	query := fmt.Sprintf(`DELETE FROM media_objects WHERE object_id = %s`, a.p(1))
	_, err := a.db.ExecContext(ctx, query, objectID[:])
	return err
}

func (a *Adapter) CreateDedupMediaObject(ctx context.Context, sha [32]byte, nowMs int64, obj store.MediaObjectRecord) (store.MediaObjectRecord, bool, error) {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return store.MediaObjectRecord{}, false, err
	}
	defer func() { _ = tx.Rollback() }()

	var fp store.MediaFingerprintRecord
	var shaRaw []byte
	selFP := fmt.Sprintf(
		`SELECT sha256, storage_key, content_type, size_bytes, expires_at_ms, created_at_ms
		 FROM media_fingerprints WHERE sha256 = %s AND (expires_at_ms = 0 OR expires_at_ms > %s)`,
		a.p(1), a.p(2),
	)
	err = tx.QueryRowContext(ctx, selFP, sha[:], nowMs).Scan(&shaRaw, &fp.StorageKey, &fp.ContentType, &fp.SizeBytes, &fp.ExpiresAtMs, &fp.CreatedAtMs)
	if errors.Is(err, sql.ErrNoRows) {
		return store.MediaObjectRecord{}, false, nil
	}
	if err != nil {
		return store.MediaObjectRecord{}, false, err
	}

	updFP := fmt.Sprintf(
		`UPDATE media_fingerprints SET expires_at_ms = %s WHERE sha256 = %s AND expires_at_ms < %s`,
		a.p(1), a.p(2), a.p(3),
	)
	if _, err := tx.ExecContext(ctx, updFP, obj.ExpiresAtMs, sha[:], obj.ExpiresAtMs); err != nil {
		return store.MediaObjectRecord{}, false, err
	}

	obj.StorageKey = fp.StorageKey
	obj.ContentType = fp.ContentType
	obj.SizeBytes = fp.SizeBytes
	obj.UploadState = "committed"

	ins := fmt.Sprintf(
		`INSERT INTO media_objects (object_id, channel_id, storage_key, content_type, size_bytes, upload_state, uploader_leaf, expires_at_ms, created_at_ms)
		 VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s)`,
		a.p(1), a.p(2), a.p(3), a.p(4), a.p(5), a.p(6), a.p(7), a.p(8), a.p(9),
	)
	if _, err := tx.ExecContext(ctx, ins, obj.ObjectID[:], obj.ChannelID[:], obj.StorageKey, obj.ContentType, obj.SizeBytes, obj.UploadState, nullableBytes(obj.UploaderLeaf), obj.ExpiresAtMs, obj.CreatedAtMs); err != nil {
		return store.MediaObjectRecord{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return store.MediaObjectRecord{}, false, err
	}
	return obj, true, nil
}

func (a *Adapter) DeleteExpiredMediaObjects(ctx context.Context, nowMs int64) ([]store.MediaObjectRecord, error) {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	sel := fmt.Sprintf(
		`SELECT object_id, channel_id, storage_key, content_type, size_bytes, expires_at_ms, created_at_ms
		 FROM media_objects WHERE expires_at_ms > 0 AND expires_at_ms <= %s`,
		a.p(1),
	)
	rows, err := tx.QueryContext(ctx, sel, nowMs)
	if err != nil {
		return nil, err
	}
	var out []store.MediaObjectRecord
	for rows.Next() {
		var rec store.MediaObjectRecord
		var oRaw, cRaw []byte
		if err := rows.Scan(&oRaw, &cRaw, &rec.StorageKey, &rec.ContentType, &rec.SizeBytes, &rec.ExpiresAtMs, &rec.CreatedAtMs); err != nil {
			_ = rows.Close()
			return nil, err
		}
		rec.ObjectID = toID(oRaw)
		rec.ChannelID = toID(cRaw)
		out = append(out, rec)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	del := fmt.Sprintf(`DELETE FROM media_objects WHERE expires_at_ms > 0 AND expires_at_ms <= %s`, a.p(1))
	if _, err := tx.ExecContext(ctx, del, nowMs); err != nil {
		return nil, err
	}
	return out, tx.Commit()
}

func (a *Adapter) CountActiveLeavesByRoot(ctx context.Context, rootPub []byte) (int64, error) {
	query := fmt.Sprintf(`SELECT COUNT(*) FROM leaf_identities WHERE root_pub = %s AND status = %s`, a.p(1), a.p(2))
	var n int64
	err := a.db.QueryRowContext(ctx, query, rootPub, store.StatusActive).Scan(&n)
	return n, err
}

func (a *Adapter) CountOwnedChannelsByRoot(ctx context.Context, rootPub []byte) (int64, error) {
	query := fmt.Sprintf(
		`SELECT COUNT(DISTINCT m.channel_id)
		 FROM channel_members m
		 JOIN channels c ON c.channel_id = m.channel_id
		 WHERE m.root_pub = %s AND m.role = %s AND m.state = %s AND c.kind IN (%s, %s)`,
		a.p(1), a.p(2), a.p(3), a.p(4), a.p(5),
	)
	var n int64
	err := a.db.QueryRowContext(ctx, query, rootPub, protocol.MemberRoleOwner, store.MemberStateActive, protocol.ChannelKindPublic, protocol.ChannelKindPrivate).Scan(&n)
	return n, err
}

func (a *Adapter) CountOwnedPersonalByLeaf(ctx context.Context, leafPub []byte) (int64, error) {
	query := fmt.Sprintf(
		`SELECT COUNT(DISTINCT m.channel_id)
		 FROM channel_members m
		 JOIN channels c ON c.channel_id = m.channel_id
		 WHERE m.leaf_pub = %s AND m.role = %s AND m.state = %s AND c.kind = %s`,
		a.p(1), a.p(2), a.p(3), a.p(4),
	)
	var n int64
	err := a.db.QueryRowContext(ctx, query, leafPub, protocol.MemberRoleOwner, store.MemberStateActive, protocol.ChannelKindPersonal).Scan(&n)
	return n, err
}

func (a *Adapter) PutMediaFingerprint(ctx context.Context, fp store.MediaFingerprintRecord) error {
	query := fmt.Sprintf(
		`INSERT INTO media_fingerprints (sha256, storage_key, content_type, size_bytes, expires_at_ms, created_at_ms)
		 VALUES (%s, %s, %s, %s, %s, %s)
		 ON CONFLICT (sha256) DO UPDATE SET
		   storage_key = CASE WHEN media_fingerprints.expires_at_ms > 0 AND media_fingerprints.expires_at_ms <= EXCLUDED.created_at_ms THEN EXCLUDED.storage_key ELSE media_fingerprints.storage_key END,
		   content_type = CASE WHEN media_fingerprints.expires_at_ms > 0 AND media_fingerprints.expires_at_ms <= EXCLUDED.created_at_ms THEN EXCLUDED.content_type ELSE media_fingerprints.content_type END,
		   size_bytes = CASE WHEN media_fingerprints.expires_at_ms > 0 AND media_fingerprints.expires_at_ms <= EXCLUDED.created_at_ms THEN EXCLUDED.size_bytes ELSE media_fingerprints.size_bytes END,
		   expires_at_ms = CASE WHEN EXCLUDED.expires_at_ms > media_fingerprints.expires_at_ms THEN EXCLUDED.expires_at_ms ELSE media_fingerprints.expires_at_ms END`,
		a.p(1), a.p(2), a.p(3), a.p(4), a.p(5), a.p(6),
	)
	_, err := a.db.ExecContext(ctx, query, fp.SHA256[:], fp.StorageKey, fp.ContentType, fp.SizeBytes, fp.ExpiresAtMs, fp.CreatedAtMs)
	return err
}

func (a *Adapter) GetMediaFingerprintBySHA256(ctx context.Context, sha [32]byte, nowMs int64) (store.MediaFingerprintRecord, error) {
	var rec store.MediaFingerprintRecord
	var shaRaw []byte
	query := fmt.Sprintf(
		`SELECT sha256, storage_key, content_type, size_bytes, expires_at_ms, created_at_ms
		 FROM media_fingerprints WHERE sha256 = %s AND (expires_at_ms = 0 OR expires_at_ms > %s)`,
		a.p(1), a.p(2),
	)
	err := a.db.QueryRowContext(ctx, query, sha[:], nowMs).Scan(&shaRaw, &rec.StorageKey, &rec.ContentType, &rec.SizeBytes, &rec.ExpiresAtMs, &rec.CreatedAtMs)
	if errors.Is(err, sql.ErrNoRows) {
		return rec, store.ErrNotFound
	}
	rec.SHA256 = toHash(shaRaw)
	return rec, err
}

func (a *Adapter) ExtendMediaFingerprintTTL(ctx context.Context, sha [32]byte, expiresAtMs int64) error {
	query := fmt.Sprintf(
		`UPDATE media_fingerprints SET expires_at_ms = %s WHERE sha256 = %s AND expires_at_ms < %s`,
		a.p(1), a.p(2), a.p(3),
	)
	_, err := a.db.ExecContext(ctx, query, expiresAtMs, sha[:], expiresAtMs)
	return err
}

func (a *Adapter) DeleteExpiredMediaFingerprints(ctx context.Context, nowMs int64) (int64, error) {
	query := fmt.Sprintf(`DELETE FROM media_fingerprints WHERE expires_at_ms > 0 AND expires_at_ms <= %s`, a.p(1))
	res, err := a.db.ExecContext(ctx, query, nowMs)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (a *Adapter) CountActiveMediaByStorageKey(ctx context.Context, storageKey string, nowMs int64) (int64, error) {
	var objCount, fpCount int64
	q1 := fmt.Sprintf(`SELECT COUNT(*) FROM media_objects WHERE storage_key = %s AND (expires_at_ms = 0 OR expires_at_ms > %s)`, a.p(1), a.p(2))
	if err := a.db.QueryRowContext(ctx, q1, storageKey, nowMs).Scan(&objCount); err != nil {
		return 0, err
	}
	q2 := fmt.Sprintf(`SELECT COUNT(*) FROM media_fingerprints WHERE storage_key = %s AND (expires_at_ms = 0 OR expires_at_ms > %s)`, a.p(1), a.p(2))
	if err := a.db.QueryRowContext(ctx, q2, storageKey, nowMs).Scan(&fpCount); err != nil {
		return 0, err
	}
	return objCount + fpCount, nil
}

func (a *Adapter) ReadSyncSnapshot(ctx context.Context, channelID [16]byte, viewerLeaf []byte, sinceSeq uint64, limit int) (uint64, bool, []store.MemberRecord, []store.DeltaRecord, error) {
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return 0, false, nil, nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var joinedSeq int64
	var state string
	memQuery := fmt.Sprintf(
		`SELECT joined_seq, state FROM channel_members WHERE channel_id = %s AND leaf_pub = %s`,
		a.p(1), a.p(2),
	)
	err = tx.QueryRowContext(ctx, memQuery, channelID[:], viewerLeaf).Scan(&joinedSeq, &state)
	if errors.Is(err, sql.ErrNoRows) || state != store.MemberStateActive {
		return 0, false, nil, nil, store.ErrNotFound
	}
	if err != nil {
		return 0, false, nil, nil, err
	}

	var chKind string
	var atSeq int64
	seqQuery := fmt.Sprintf(`SELECT kind, next_seq FROM channels WHERE channel_id = %s`, a.p(1))
	if err := tx.QueryRowContext(ctx, seqQuery, channelID[:]).Scan(&chKind, &atSeq); err != nil {
		return 0, false, nil, nil, err
	}

	allMembersQuery := fmt.Sprintf(
		`SELECT channel_id, leaf_pub, root_pub, role, joined_seq, state
		 FROM channel_members WHERE channel_id = %s AND state IN (%s, %s)
		 ORDER BY joined_seq ASC`,
		a.p(1), a.p(2), a.p(3),
	)
	mRows, err := tx.QueryContext(ctx, allMembersQuery, channelID[:], store.MemberStateActive, store.MemberStateShadowFrozen)
	if err != nil {
		return 0, false, nil, nil, err
	}
	var members []store.MemberRecord
	for mRows.Next() {
		rec, err := scanMember(mRows)
		if err != nil {
			_ = mRows.Close()
			return 0, false, nil, nil, err
		}
		members = append(members, rec)
	}
	if err := mRows.Close(); err != nil {
		return 0, false, nil, nil, err
	}
	if err := mRows.Err(); err != nil {
		return 0, false, nil, nil, err
	}

	floor := int64(sinceSeq)
	if chKind != protocol.ChannelKindPersonal && joinedSeq > floor {
		floor = joinedSeq
	}
	if limit <= 0 {
		limit = 200
	}

	deltaQuery := fmt.Sprintf(
		`SELECT channel_id, channel_seq, server_time_ms, target_leaf, sealed_bytes, expires_at_ms
		 FROM buffered_deltas
		 WHERE channel_id = %s AND channel_seq > %s AND channel_seq <= %s
		   AND (target_leaf IS NULL OR target_leaf = %s)
		 ORDER BY channel_seq ASC
		 LIMIT %s`,
		a.p(1), a.p(2), a.p(3), a.p(4), a.p(5),
	)
	dRows, err := tx.QueryContext(ctx, deltaQuery, channelID[:], floor, atSeq, viewerLeaf, limit+1)
	if err != nil {
		return 0, false, nil, nil, err
	}
	var deltas []store.DeltaRecord
	for dRows.Next() {
		var rec store.DeltaRecord
		var chRaw []byte
		var seq int64
		if err := dRows.Scan(&chRaw, &seq, &rec.ServerTimeMs, &rec.TargetLeaf, &rec.SealedBytes, &rec.ExpiresAtMs); err != nil {
			_ = dRows.Close()
			return 0, false, nil, nil, err
		}
		rec.ChannelID = toID(chRaw)
		rec.ChannelSeq = uint64(seq)
		deltas = append(deltas, rec)
	}
	if err := dRows.Close(); err != nil {
		return 0, false, nil, nil, err
	}
	if err := dRows.Err(); err != nil {
		return 0, false, nil, nil, err
	}
	hasMore := len(deltas) > limit
	if hasMore {
		deltas = deltas[:limit]
	}
	return uint64(atSeq), hasMore, members, deltas, nil
}

func (a *Adapter) DeleteExpiredDeltas(ctx context.Context, nowMs int64) (int64, error) {
	query := fmt.Sprintf(`DELETE FROM buffered_deltas WHERE expires_at_ms > 0 AND expires_at_ms <= %s`, a.p(1))
	res, err := a.db.ExecContext(ctx, query, nowMs)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (a *Adapter) ListInvites(ctx context.Context) ([]store.InviteRecord, error) {
	rows, err := a.db.QueryContext(
		ctx,
		`SELECT invite_id, token_hash, max_uses, used_count, expires_at_ms, revoked, created_at_ms
		 FROM invites ORDER BY created_at_ms DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []store.InviteRecord
	for rows.Next() {
		var rec store.InviteRecord
		var idRaw, hashRaw []byte
		var rev int64
		if err := rows.Scan(&idRaw, &hashRaw, &rec.MaxUses, &rec.UsedCount, &rec.ExpiresAtMs, &rev, &rec.CreatedAtMs); err != nil {
			return nil, err
		}
		rec.InviteID = toID(idRaw)
		rec.TokenHash = toHash(hashRaw)
		rec.Revoked = intToBool(rev)
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (a *Adapter) ListRoots(ctx context.Context) ([]store.RootRecord, error) {
	rows, err := a.db.QueryContext(
		ctx,
		`SELECT root_pub, status, bot_declared, created_at_ms
		 FROM root_identities ORDER BY created_at_ms DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []store.RootRecord
	for rows.Next() {
		var rec store.RootRecord
		var botInt int64
		if err := rows.Scan(&rec.RootPub, &rec.Status, &botInt, &rec.CreatedAtMs); err != nil {
			return nil, err
		}
		rec.BotDeclared = intToBool(botInt)
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (a *Adapter) ListAllLeaves(ctx context.Context) ([]store.LeafRecord, error) {
	rows, err := a.db.QueryContext(
		ctx,
		`SELECT leaf_pub, root_pub, agreement_pub, status, cosigned_bytes, created_at_ms
		 FROM leaf_identities ORDER BY created_at_ms DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []store.LeafRecord
	for rows.Next() {
		var rec store.LeafRecord
		if err := rows.Scan(&rec.LeafPub, &rec.RootPub, &rec.AgreementPub, &rec.Status, &rec.CosignedBytes, &rec.CreatedAtMs); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (a *Adapter) ListChannels(ctx context.Context) ([]store.ChannelRecord, error) {
	rows, err := a.db.QueryContext(
		ctx,
		`SELECT channel_id, host_server, slug, kind, title, join_token_hash, join_policy, allow_same_root, next_seq, created_at_ms
		 FROM channels ORDER BY created_at_ms DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []store.ChannelRecord
	for rows.Next() {
		rec, err := scanChannel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (a *Adapter) AppendAuditLog(ctx context.Context, rec store.AuditLogRecord) error {
	query := fmt.Sprintf(
		`INSERT INTO audit_logs (audit_id, action, actor, target, detail_json, created_at_ms)
		 VALUES (%s, %s, %s, %s, %s, %s)`,
		a.p(1), a.p(2), a.p(3), a.p(4), a.p(5), a.p(6),
	)
	_, err := a.db.ExecContext(ctx, query, rec.AuditID[:], rec.Action, rec.Actor, rec.Target, rec.DetailJSON, rec.CreatedAtMs)
	return err
}

func (a *Adapter) ListAuditLogs(ctx context.Context, limit int) ([]store.AuditLogRecord, error) {
	if limit <= 0 {
		limit = 100
	}
	query := fmt.Sprintf(
		`SELECT audit_id, action, actor, target, detail_json, created_at_ms
		 FROM audit_logs ORDER BY created_at_ms DESC LIMIT %s`,
		a.p(1),
	)
	rows, err := a.db.QueryContext(ctx, query, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []store.AuditLogRecord
	for rows.Next() {
		var rec store.AuditLogRecord
		var idRaw []byte
		if err := rows.Scan(&idRaw, &rec.Action, &rec.Actor, &rec.Target, &rec.DetailJSON, &rec.CreatedAtMs); err != nil {
			return nil, err
		}
		rec.AuditID = toID(idRaw)
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (a *Adapter) GetAdminStats(ctx context.Context, nowMs int64) (store.AdminStats, error) {
	var st store.AdminStats
	queries := []struct {
		sql  string
		args []any
		dest *int64
	}{
		{fmt.Sprintf(`SELECT COUNT(*) FROM root_identities WHERE status = %s`, a.p(1)), []any{store.StatusActive}, &st.ActiveRoots},
		{fmt.Sprintf(`SELECT COUNT(*) FROM root_identities WHERE status = %s`, a.p(1)), []any{store.StatusRevoked}, &st.RevokedRoots},
		{fmt.Sprintf(`SELECT COUNT(*) FROM leaf_identities WHERE status = %s`, a.p(1)), []any{store.StatusActive}, &st.ActiveLeaves},
		{`SELECT COUNT(*) FROM channels`, nil, &st.Channels},
		{`SELECT COUNT(*) FROM buffered_deltas`, nil, &st.BufferedDeltas},
		{`SELECT COUNT(*) FROM media_objects`, nil, &st.MediaObjects},
		{`SELECT COALESCE(SUM(size_bytes), 0) FROM media_objects`, nil, &st.MediaBytes},
		{
			fmt.Sprintf(
				`SELECT COUNT(*) FROM invites WHERE revoked = 0 AND (expires_at_ms <= 0 OR expires_at_ms > %s) AND (max_uses <= 0 OR used_count < max_uses)`,
				a.p(1),
			),
			[]any{nowMs},
			&st.ActiveInvites,
		},
	}
	for _, q := range queries {
		if err := a.db.QueryRowContext(ctx, q.sql, q.args...).Scan(q.dest); err != nil {
			return st, err
		}
	}
	return st, nil
}

var _ store.Store = (*Adapter)(nil)
