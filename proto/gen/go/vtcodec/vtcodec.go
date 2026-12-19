// Package vtcodec provides a reflection-free ConnectRPC Binary Protobuf Codec
// powered by planetscale/vtprotobuf generated MarshalToSizedBufferVT / UnmarshalVT methods,
// seamlessly falling back to google.golang.org/protobuf/proto for external messages.
package vtcodec

import (
	"fmt"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"
)

const codecNameProto = "proto"

type vtSizedMarshaler interface {
	SizeVT() int
	MarshalToSizedBufferVT(dAtA []byte) (int, error)
}

type vtMarshaler interface {
	MarshalVT() ([]byte, error)
}

type vtUnmarshaler interface {
	UnmarshalVT(dAtA []byte) error
}

// Codec implements connect.Codec and connect.StableCodec without runtime reflection.
type Codec struct{}

var _ connect.Codec = (*Codec)(nil)

// NewOption returns a connect.HandlerOption and connect.ClientOption registering the zero-reflection Codec.
func NewOption() connect.Option {
	return connect.WithCodec(&Codec{})
}

func (c *Codec) Name() string {
	return codecNameProto
}

func (c *Codec) IsBinary() bool {
	return true
}

// Marshal encodes message using vtprotobuf's precomputed size + backward buffer writer when available.
func (c *Codec) Marshal(message any) ([]byte, error) {
	if sm, ok := message.(vtSizedMarshaler); ok {
		size := sm.SizeVT()
		if size == 0 {
			return nil, nil
		}
		buf := make([]byte, size)
		n, err := sm.MarshalToSizedBufferVT(buf)
		if err != nil {
			return nil, err
		}
		return buf[len(buf)-n:], nil
	}
	if vm, ok := message.(vtMarshaler); ok {
		return vm.MarshalVT()
	}
	pm, ok := message.(proto.Message)
	if !ok {
		return nil, fmt.Errorf("vtcodec: %T does not implement vtMarshaler or proto.Message", message)
	}
	return proto.Marshal(pm)
}

// MarshalAppend appends marshaled bytes to dst without extra intermediate slice allocation.
func (c *Codec) MarshalAppend(dst []byte, message any) ([]byte, error) {
	if sm, ok := message.(vtSizedMarshaler); ok {
		size := sm.SizeVT()
		if size == 0 {
			return dst, nil
		}
		start := len(dst)
		total := start + size
		if cap(dst) < total {
			grown := make([]byte, total)
			copy(grown, dst)
			dst = grown
		} else {
			dst = dst[:total]
		}
		n, err := sm.MarshalToSizedBufferVT(dst[start:total])
		if err != nil {
			return dst[:start], err
		}
		if n < size {
			copy(dst[start:start+n], dst[total-n:total])
			return dst[:start+n], nil
		}
		return dst, nil
	}
	pm, ok := message.(proto.Message)
	if !ok {
		return dst, fmt.Errorf("vtcodec: %T does not implement vtSizedMarshaler or proto.Message", message)
	}
	return (proto.MarshalOptions{}).MarshalAppend(dst, pm)
}

// MarshalStable produces deterministic canonical binary output.
func (c *Codec) MarshalStable(message any) ([]byte, error) {
	pm, ok := message.(proto.Message)
	if !ok {
		return c.Marshal(message)
	}
	return (proto.MarshalOptions{Deterministic: true}).Marshal(pm)
}

// Unmarshal decodes data into message using vtprotobuf's zero-reflection UnmarshalVT when available.
func (c *Codec) Unmarshal(data []byte, message any) error {
	if pm, ok := message.(proto.Message); ok {
		proto.Reset(pm)
	}
	if vu, ok := message.(vtUnmarshaler); ok {
		return vu.UnmarshalVT(data)
	}
	pm, ok := message.(proto.Message)
	if !ok {
		return fmt.Errorf("vtcodec: %T does not implement vtUnmarshaler or proto.Message", message)
	}
	return proto.Unmarshal(data, pm)
}
