package filehistory

import (
	"bytes"
	"unicode/utf8"
)

// binarySampleBytes 是 IsBinary 抽样的前缀长度。
const binarySampleBytes = 8192

// IsBinary 按内容判断 data 像不像二进制（diff 与历史版本显示用的启发式）。
//
// 只看前 8192 字节：出现 NUL 一定是二进制；除 \t \n \r \f \v 之外的 C0 控制字符与 DEL
// 超过三成是二进制；抽样不是合法 UTF-8 是二进制——但文件比抽样长时，容忍抽样末尾被
// 截断的半个多字节字符。空内容不是二进制。
func IsBinary(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	n := len(data)
	if n > binarySampleBytes {
		n = binarySampleBytes
	}
	sample := data[:n]

	// 一个 NUL 就够定性。
	if bytes.IndexByte(sample, 0x00) >= 0 {
		return true
	}

	nonText := 0
	for _, b := range sample {
		switch b {
		case '\t', '\n', '\r', '\f', 0x0b:
			continue
		}
		if b < 0x20 || b == 0x7f { // 其余 C0 控制字符、DEL
			nonText++
		}
		// >=0x20 的可打印 ASCII 与 >=0x80（多半是 UTF-8 的首字节 / 续字节）算文本。
	}
	if nonText*100 > n*30 {
		return true
	}

	if !utf8.Valid(sample) {
		// 整个（小）文件都抽进来了：不是合法 UTF-8 就是二进制。
		if len(data) <= binarySampleBytes {
			return true
		}
		// 抽样只是大文件的前缀：容忍末尾截断的一个字符，去掉至多 3 个尾字节再验。
		end := len(sample)
		for k := 1; k <= 3 && end-k >= 0; k++ {
			if utf8.Valid(sample[:end-k]) {
				return false
			}
		}
		return true
	}
	return false
}

// IsText 是整份严格判定：全部字节是合法 UTF-8 且不含 NUL。与 IsBinary 不是互补关系——
// IsBinary 只抽样前 8192 字节，适合决定「diff 怎么显示」；IsText 适合决定「能不能当文本
// 原样处理」。
func IsText(data []byte) bool {
	return utf8.Valid(data) && bytes.IndexByte(data, 0x00) < 0
}
