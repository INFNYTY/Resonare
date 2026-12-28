package store

import "errors"

const (
	StatusActive  = "active"
	StatusRevoked = "revoked"
	StatusRetired = "retired"

	MemberStateActive       = "active"
	MemberStateShadowFrozen = "shadow_frozen"

	DefaultSQLitePragmas = "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
)

var (
	ErrNotFound           = errors.New("store: not found")
	ErrConflict           = errors.New("store: conflict")
	ErrForbidden          = errors.New("store: forbidden")
	ErrInviteExhausted    = errors.New("store: invite exhausted")
	ErrInviteExpired      = errors.New("store: invite expired")
	ErrInviteRevoked      = errors.New("store: invite revoked")
	ErrRootRevoked        = errors.New("store: root revoked")
	ErrChannelBanned      = errors.New("store: channel banned")
	ErrInvalidToken       = errors.New("store: invalid token")
	ErrCannotLeaveAsOwner = errors.New("store: owner must transfer role before leaving")
)
