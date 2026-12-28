package server

import "github.com/INFNYTY/resonare/pkg/protocol"

func encodeEventFrame(event string, data any) ([]byte, error) {
	var rawData []byte
	if data != nil {
		var err error
		rawData, err = protocol.MarshalCBOR(data)
		if err != nil {
			return nil, err
		}
	}
	return protocol.MarshalCBOR(protocol.WireFrame{
		Kind: protocol.FrameKindEvent,
		Event: &protocol.ServerEvent{
			Event: event,
			Data:  rawData,
		},
	})
}

func extractMessageID(obj *protocol.SignedObject) [16]byte {
	var id [16]byte
	if obj == nil {
		return id
	}
	switch obj.Kind {
	case protocol.SignKindChannelMessage:
		var p protocol.ChannelMessagePayload
		if protocol.UnmarshalCBOR(obj.Payload, &p) == nil {
			return p.MessageID
		}
	case protocol.SignKindCardMessage:
		var p protocol.CardMessagePayload
		if protocol.UnmarshalCBOR(obj.Payload, &p) == nil {
			return p.MessageID
		}
	case protocol.SignKindEncryptedDM:
		var p protocol.EncryptedDMPayload
		if protocol.UnmarshalCBOR(obj.Payload, &p) == nil {
			return p.MessageID
		}
	}
	return id
}

func extractPayloadChannelID(obj *protocol.SignedObject) ([16]byte, bool) {
	var id [16]byte
	if obj == nil {
		return id, false
	}
	switch obj.Kind {
	case protocol.SignKindChannelMessage:
		var p protocol.ChannelMessagePayload
		if protocol.UnmarshalCBOR(obj.Payload, &p) == nil {
			return p.ChannelID, true
		}
	case protocol.SignKindCardMessage:
		var p protocol.CardMessagePayload
		if protocol.UnmarshalCBOR(obj.Payload, &p) == nil {
			return p.ChannelID, true
		}
	case protocol.SignKindEncryptedDM:
		var p protocol.EncryptedDMPayload
		if protocol.UnmarshalCBOR(obj.Payload, &p) == nil {
			return p.ChannelID, true
		}
	}
	return id, false
}

func isAllowedMessageKind(kind string) bool {
	switch kind {
	case protocol.SignKindChannelMessage, protocol.SignKindCardMessage, protocol.SignKindEncryptedDM:
		return true
	default:
		return false
	}
}
