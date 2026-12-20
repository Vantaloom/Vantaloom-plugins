package arena

import (
	"github.com/klauspost/compress/zstd"
)

// ZstdCodec wraps concurrency-safe stateless zstd block compression & decompression
// (with optional pre-trained dictionary for small repetitive JSON/log/diff blobs in Packfiles).
type ZstdCodec struct {
	enc *zstd.Encoder
	dec *zstd.Decoder
}

// NewZstdCodec creates a concurrent-safe ZstdCodec. If dict is non-empty, both encoder and decoder bind it.
func NewZstdCodec(dict []byte) (*ZstdCodec, error) {
	encOpts := []zstd.EOption{
		zstd.WithEncoderLevel(zstd.SpeedFastest),
		zstd.WithEncoderConcurrency(1),
	}
	decOpts := []zstd.DOption{
		zstd.WithDecoderConcurrency(0),
	}
	if len(dict) > 0 {
		encOpts = append(encOpts, zstd.WithEncoderDict(dict))
		decOpts = append(decOpts, zstd.WithDecoderDicts(dict))
	}
	enc, err := zstd.NewWriter(nil, encOpts...)
	if err != nil {
		return nil, err
	}
	dec, err := zstd.NewReader(nil, decOpts...)
	if err != nil {
		_ = enc.Close()
		return nil, err
	}
	return &ZstdCodec{enc: enc, dec: dec}, nil
}

// Encode appends the compressed representation of src onto dst. Safe for concurrent calls across goroutines.
func (c *ZstdCodec) Encode(dst, src []byte) []byte {
	return c.enc.EncodeAll(src, dst)
}

// Decode appends the decompressed representation of src onto dst. Safe for concurrent calls across goroutines.
func (c *ZstdCodec) Decode(dst, src []byte) ([]byte, error) {
	return c.dec.DecodeAll(src, dst)
}

func (c *ZstdCodec) Close() {
	if c == nil {
		return
	}
	if c.enc != nil {
		_ = c.enc.Close()
	}
	if c.dec != nil {
		c.dec.Close()
	}
}
