package filehistory

import (
	"bytes"
	"errors"
	"fmt"
	"sync"

	"github.com/klauspost/compress/zstd"
)

// 对象仓里的内容压缩存放。
//
// 对象的名字是原始内容的 sha256（引用串、账本、索引、回收都只认它），文件里的字节换一种
// 装法：开头 8 个字节的标记 "VTLZSTD1" + 一个 zstd 帧。读的时候看开头认装法。
//
//   - 写：小于 1024 字节的、压不动的（压完没省下一成）原样存；其余压缩存。原始内容自己
//     恰好以标记开头的一律包一层（哪怕没省空间）——这样「以标记开头」只有一个意思。
//   - 读：以标记开头就解压；解不开时再看原始字节的 sha256 对不对得上名字（对得上 = 它其实
//     是一份恰好长成这样的原样对象，原样返回），都对不上才报损坏。

// objectCodecMagic 是压缩对象文件开头的标记。
var objectCodecMagic = []byte("VTLZSTD1")

const (
	// objectCompressMinBytes：比它小的不压（压缩的固定开销与一个文件系统簇相比没有意义）。
	objectCompressMinBytes = 1024
	// objectCompressMinSaving：至少省下这么大比例才值得压缩存放（压不动的图片 / 压缩包原样存）。
	objectCompressMinSaving = 0.10
)

var objectZstdEncoder = sync.OnceValues(func() (*zstd.Encoder, error) {
	// EncodeAll 可以并发调；并发度设 1 是因为每次只压一个对象，不值得为它起一组 worker。
	return zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedDefault), zstd.WithEncoderConcurrency(1))
})

var objectZstdDecoder = sync.OnceValues(func() (*zstd.Decoder, error) {
	// 解压上限 = 对象上限的四倍余量：一个对象解出来不可能比对象仓允许存的还大，超了就是坏数据。
	return zstd.NewReader(nil, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(uint64(maxObjectBytes)*4+1<<20))
})

// encodeObjectBytes 把原始内容变成要落盘的字节（压缩的或原样的）。
func encodeObjectBytes(data []byte) ([]byte, error) {
	startsWithMagic := bytes.HasPrefix(data, objectCodecMagic)
	if len(data) < objectCompressMinBytes && !startsWithMagic {
		return data, nil
	}
	encoder, err := objectZstdEncoder()
	if err != nil {
		return nil, fmt.Errorf("filehistory: zstd encoder: %w", err)
	}
	packed := encoder.EncodeAll(data, append(make([]byte, 0, len(data)/3+len(objectCodecMagic)+64), objectCodecMagic...))
	if !startsWithMagic && float64(len(packed)) > float64(len(data))*(1-objectCompressMinSaving) {
		return data, nil
	}
	return packed, nil
}

// decodeObjectBytes 把落盘的字节还原成原始内容。wantSHA 用来认出「恰好以标记开头的原样对象」。
func decodeObjectBytes(stored []byte, wantSHA string) ([]byte, error) {
	if !bytes.HasPrefix(stored, objectCodecMagic) {
		return stored, nil
	}
	decoder, err := objectZstdDecoder()
	if err != nil {
		return nil, fmt.Errorf("filehistory: zstd decoder: %w", err)
	}
	data, decodeErr := decoder.DecodeAll(stored[len(objectCodecMagic):], nil)
	if decodeErr == nil {
		return data, nil
	}
	// 解不开：也许它是一份恰好以标记开头的原样对象。名字对得上就原样返回。
	if wantSHA != "" && sha256Hex(stored) == wantSHA {
		return stored, nil
	}
	return nil, errors.Join(errors.New("filehistory: object file corrupt: compressed payload cannot be decoded"), decodeErr)
}
