// Canonical signing bytes and session cryptography (docs/01, docs/09):
// enrollment digest, session-key derivation, bound-command tags.
package cryptoutil

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"strings"
)

func CanonicalEnrollment(kind string, id int, label string, scopes []string, pub []byte) []byte {
	var b bytes.Buffer
	b.WriteString("pilOt/enroll/v1")
	b.WriteString(kind)
	var ib [2]byte
	binary.LittleEndian.PutUint16(ib[:], uint16(id)) // #nosec G115 -- wire field u16; ids validated <=255 at allocation
	b.Write(ib[:])
	b.WriteString(label)
	b.WriteString(strings.Join(scopes, ","))
	b.Write(pub)
	return b.Bytes()
}

func EnrollmentDigest(kind string, id int, label string, scopes []string, pub []byte) []byte {
	sum := sha256.Sum256(CanonicalEnrollment(kind, id, label, scopes, pub))
	return sum[:]
}

func SessionKey(irKey []byte, sessionID string) []byte {
	raw, err := hex.DecodeString(strings.TrimPrefix(sessionID, "ses_"))
	if err != nil {
		raw = []byte(sessionID) // malformed id: derive from the literal (never matches a real peer)
	}
	m := hmac.New(sha256.New, irKey)
	m.Write([]byte("pilOt/session/v1"))
	m.Write(raw)
	return m.Sum(nil)
}

// LeaseProofMessage is the ring's lease-possession signing message:
// lease_id (LE u64) || nonce_0.
func LeaseProofMessage(leaseID uint64, nonce0 []byte) []byte {
	var lb [8]byte
	binary.LittleEndian.PutUint64(lb[:], leaseID)
	return append(lb[:], nonce0...)
}

// ChallengeMessage is the ring's bind-challenge signing message:
// nonce || device_id (u8) || action (u8) || lease_id (LE u64).
func ChallengeMessage(nonce []byte, deviceID, action int, leaseID uint64) []byte {
	msg := make([]byte, 0, len(nonce)+10)
	msg = append(msg, nonce...)
	// #nosec G115 -- ids/actions are wire u8 fields, validated at enrollment
	msg = append(msg, byte(deviceID), byte(action))
	var lb [8]byte
	binary.LittleEndian.PutUint64(lb[:], leaseID)
	return append(msg, lb[:]...)
}

func CommandTag(sessKey []byte, sessionID string, seq int, action int, arg []byte) []byte {
	m := hmac.New(sha256.New, sessKey)
	m.Write([]byte(sessionID))
	var sb [8]byte
	binary.LittleEndian.PutUint64(sb[:], uint64(seq)) // #nosec G115 -- seq validated > last accepted before tagging
	m.Write(sb[:])
	m.Write([]byte{byte(action)}) // #nosec G115 -- action validated against the v0 action set
	m.Write(arg)
	return m.Sum(nil)[:16]
}
