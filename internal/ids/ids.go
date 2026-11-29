// Package ids mints and validates every identifier in mailio.
//
// A software-only identifier is a ULID: a prefix naming what it is, then 26 Crockford
// characters over 16 bytes. See docs/conventions.md.
package ids

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"strings"
)

// Alphabet is Crockford's base32, lowercased.
//
// It omits i, l, o and u, so an id cannot be misread between similar glyphs or accidentally
// spell a word. Lowercase because an id is read inside a URL.
const Alphabet = "0123456789abcdefghjkmnpqrstvwxyz"

// Prefixes.
const (
	Domain  = "dm_"
	Account = "ac_"
	Admin   = "ad_"
	// Credential is one of an account's logins and its password.
	Credential = "cr_"
	// Relay is a server outbound mail can be handed to.
	Relay = "rl_"
	// Session is one sign-in to the admin interface, named by a hash of what keys it.
	Session = "se_"
	// Invitation is a link somebody sets an admin's password from: a new admin's, or a reset's.
	Invitation = "iv_"
)

const ulidLen = 26

// New mints a prefixed ULID: a 6-byte big-endian millisecond timestamp then 10 random bytes,
// so ORDER BY id is a time order.
func New(prefix string, unixMilli int64) string {
	var b [16]byte
	binary.BigEndian.PutUint64(b[:8], uint64(unixMilli)<<16)
	rand.Read(b[6:])
	return prefix + encode32(b[:], ulidLen)
}

// Derive names something by a hash of of, as long as a minted id so Valid takes it: for a row keyed
// by a secret's hash, whose id may be shown where the hash itself should not be.
func Derive(prefix string, of []byte) string {
	sum := sha256.Sum256(of)
	return prefix + encode32(sum[:17], ulidLen)
}

// Valid reports whether id is a well-formed identifier of the given prefix.
//
// Called before a value reaches a query, so a typo is a refusal naming the problem rather than
// an empty result that looks like a missing row.
func Valid(prefix, id string) bool {
	body, ok := strings.CutPrefix(id, prefix)
	if !ok || len(body) != ulidLen {
		return false
	}
	for i := 0; i < len(body); i++ {
		if !strings.ContainsRune(Alphabet, rune(body[i])) {
			return false
		}
	}
	return true
}

// encode32 renders b as n characters of the alphabet, most significant first.
func encode32(b []byte, n int) string {
	out := make([]byte, n)
	var acc, bits uint32
	i := n
	for j := len(b) - 1; j >= 0; j-- {
		acc |= uint32(b[j]) << bits
		bits += 8
		for bits >= 5 && i > 0 {
			i--
			out[i] = Alphabet[acc&31]
			acc >>= 5
			bits -= 5
		}
	}
	for i > 0 {
		i--
		out[i] = Alphabet[acc&31]
		acc >>= 5
	}
	return string(out)
}
