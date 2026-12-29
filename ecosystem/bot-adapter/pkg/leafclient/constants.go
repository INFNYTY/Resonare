package leafclient

const (
	PathHealth          = "/api/health"
	PathWS              = "/api/ws"
	PathLeaves          = "/api/leaves"
	PathServers         = "/api/servers"
	PathChannels        = "/api/channels"
	PathChannelMessages = "/api/channels/messages"
	PathChannelCards    = "/api/channels/cards"
	PathChannelSync     = "/api/channels/sync"
	PathSyncOffer       = "/api/channels/sync/offer"
	PathSyncAccept      = "/api/channels/sync/accept"
	PathRetract         = "/api/messages/retract"

	EventChannelDelta = "channel.delta"
	EventSynced       = "channel.synced"
	EventDMRequest    = "dm.request"
	EventStateChanged = "station.state_changed"

	MaxWSReadBytes = 4 * 1024 * 1024
)