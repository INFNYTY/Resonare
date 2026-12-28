package protocol

import "github.com/fxamacker/cbor/v2"

var (
	encMode cbor.EncMode
	decMode cbor.DecMode
)

func init() {
	var err error
	encMode, err = cbor.EncOptions{
		Sort:        cbor.SortCoreDeterministic,
		ShortestFloat: cbor.ShortestFloat16,
		Time:        cbor.TimeUnix,
	}.EncMode()
	if err != nil {
		panic(err)
	}

	decMode, err = cbor.DecOptions{
		DupMapKey:         cbor.DupMapKeyEnforcedAPF,
		MaxNestedLevels:   MaxCBORNesting,
		MaxArrayElements:  MaxCBORElements,
		MaxMapPairs:       MaxCBORElements,
		IndefLength:       cbor.IndefLengthForbidden,
		DefaultMapType:    nil,
	}.DecMode()
	if err != nil {
		panic(err)
	}
}

func MarshalCBOR(v any) ([]byte, error) {
	return encMode.Marshal(v)
}

func UnmarshalCBOR(data []byte, v any) error {
	if len(data) > MaxWireFrameBytes {
		return ErrFrameTooLarge
	}
	return decMode.Unmarshal(data, v)
}
