package protocol

const ProtocolVersion uint16 = 2

type SignedObject struct {
	Kind      string
	Signer    []byte
	Payload   []byte
	Signature []byte
}
