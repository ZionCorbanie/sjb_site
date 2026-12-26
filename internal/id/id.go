// Package id provides small random identifier helpers without external
// dependencies.
package id

import (
	"crypto/rand"
	"encoding/hex"
)

func randomBytes(buf []byte) {
	if _, err := rand.Read(buf); err != nil {
		panic("id: random source unavailable: " + err.Error())
	}
}

// NewUUID returns a random RFC 4122 version 4 UUID.
func NewUUID() string {
	var raw [16]byte
	randomBytes(raw[:])
	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80

	var out [36]byte
	hex.Encode(out[0:8], raw[0:4])
	out[8] = '-'
	hex.Encode(out[9:13], raw[4:6])
	out[13] = '-'
	hex.Encode(out[14:18], raw[6:8])
	out[18] = '-'
	hex.Encode(out[19:23], raw[8:10])
	out[23] = '-'
	hex.Encode(out[24:36], raw[10:16])
	return string(out[:])
}

// NewShort returns a compact 16-character random hex identifier.
func NewShort() string {
	var raw [8]byte
	randomBytes(raw[:])
	return hex.EncodeToString(raw[:])
}

// IsUUID reports whether value has the canonical hyphenated UUID shape.
func IsUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for i := 0; i < len(value); i++ {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if value[i] != '-' {
				return false
			}
			continue
		}
		c := value[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}
