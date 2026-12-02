// Package id 生成 26 字符、按时间近似有序的 ID（48 位毫秒时间戳 + 80 位随机，Crockford Base32）。
package id

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"
)

const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

func New() string { return newAt(time.Now()) }

func newAt(t time.Time) string {
	var b [16]byte
	ms := uint64(t.UnixMilli())
	for i := 5; i >= 0; i-- {
		b[i] = byte(ms)
		ms >>= 8
	}
	if _, err := rand.Read(b[6:]); err != nil {
		panic(err)
	}
	return encode(b)
}

// encode 把 128 位按 5 位一组编码成 26 个字符（首字符只用到 3 位）。
func encode(b [16]byte) string {
	out := make([]byte, 26)
	var acc uint64
	bits, j := 0, 25
	for i := 15; i >= 0; i-- {
		acc |= uint64(b[i]) << bits
		bits += 8
		for bits >= 5 && j >= 0 {
			out[j] = alphabet[acc&31]
			acc >>= 5
			bits -= 5
			j--
		}
	}
	if j >= 0 {
		out[j] = alphabet[acc&31]
	}
	return string(out)
}

// decode 是 encode 的逆运算；非法字符或长度返回 false。
func decode(s string) ([16]byte, bool) {
	var b [16]byte
	if len(s) != 26 || s[0] > '7' {
		return b, false
	}
	var acc uint64
	bits, j := 0, 15
	for i := 25; i >= 0; i-- {
		v := strings.IndexByte(alphabet, s[i])
		if v < 0 {
			return b, false
		}
		acc |= uint64(v) << bits
		bits += 5
		for bits >= 8 && j >= 0 {
			b[j] = byte(acc)
			acc >>= 8
			bits -= 8
			j--
		}
	}
	return b, true
}

// ToUUID 把 26 字符 ID 无损转成 UUID 字符串（小写，8-4-4-4-12）。
// 用作 StoreKit 的 appAccountToken：App 购买时带上，服务端收到交易可反查用户。
func ToUUID(s string) (string, bool) {
	b, ok := decode(s)
	if !ok {
		return "", false
	}
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:], true
}

// FromUUID 是 ToUUID 的逆运算，大小写不敏感。
func FromUUID(u string) (string, bool) {
	if len(u) != 36 || u[8] != '-' || u[13] != '-' || u[18] != '-' || u[23] != '-' {
		return "", false
	}
	raw, err := hex.DecodeString(strings.ReplaceAll(u, "-", ""))
	if err != nil || len(raw) != 16 {
		return "", false
	}
	var b [16]byte
	copy(b[:], raw)
	return encode(b), true
}
