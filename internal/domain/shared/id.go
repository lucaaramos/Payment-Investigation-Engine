package shared

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"
)

var ErrInvalidID = errors.New("invalid ID format")

type TransferID string

func NewTransferID() TransferID {
	return TransferID(generateUUIDv7())
}

func ParseTransferID(s string) (TransferID, error) {
	if len(s) != 36 {
		return "", ErrInvalidID
	}
	return TransferID(s), nil
}

func (id TransferID) String() string { return string(id) }
func (id TransferID) IsZero() bool   { return id == "" }

type InvestigationID string

func NewInvestigationID() InvestigationID {
	return InvestigationID(generateUUIDv7())
}

func ParseInvestigationID(s string) (InvestigationID, error) {
	if len(s) != 36 {
		return "", ErrInvalidID
	}
	return InvestigationID(s), nil
}

func (id InvestigationID) String() string { return string(id) }
func (id InvestigationID) IsZero() bool   { return id == "" }

type SourceResultID string

func NewSourceResultID() SourceResultID {
	return SourceResultID(generateUUIDv7())
}

func (id SourceResultID) String() string { return string(id) }

type EventID string

func NewEventID() EventID {
	return EventID(generateUUIDv7())
}

func (id EventID) String() string { return string(id) }

type SourceName string

const (
	SourceInternal  SourceName = "internal"
	SourceProviderA SourceName = "provider_a"
	SourceProviderB SourceName = "provider_b"
)

func (s SourceName) String() string { return string(s) }
func (s SourceName) IsValid() bool {
	switch s {
	case SourceInternal, SourceProviderA, SourceProviderB:
		return true
	default:
		return false
	}
}

type CorrelationID string

func NewCorrelationID() CorrelationID {
	return CorrelationID(generateUUIDv7())
}

func (c CorrelationID) String() string { return string(c) }

func generateUUIDv7() string {
	// UUID v7: 48-bit timestamp (ms) + 74 bits random + version/variant
	// Simplified: use timestamp + random for now
	ms := time.Now().UnixMilli()
	buf := make([]byte, 16)
	// timestamp (6 bytes, big endian)
	buf[0] = byte((ms >> 40) & 0xff)
	buf[1] = byte((ms >> 32) & 0xff)
	buf[2] = byte((ms >> 24) & 0xff)
	buf[3] = byte((ms >> 16) & 0xff)
	buf[4] = byte((ms >> 8) & 0xff)
	buf[5] = byte(ms & 0xff)
	// random (10 bytes)
	if _, err := rand.Read(buf[6:]); err != nil {
		// fallback to random
		if _, err := rand.Read(buf); err != nil {
			panic("crypto/rand failed: " + err.Error())
		}
	}
	// set version (4 bits) = 7
	buf[6] = (buf[6] & 0x0f) | 0x70
	// set variant (2 bits) = 10
	buf[8] = (buf[8] & 0x3f) | 0x80
	return hex.EncodeToString(buf[:4]) + "-" +
		hex.EncodeToString(buf[4:6]) + "-" +
		hex.EncodeToString(buf[6:8]) + "-" +
		hex.EncodeToString(buf[8:10]) + "-" +
		hex.EncodeToString(buf[10:])
}

type TimeProvider interface {
	Now() time.Time
}

type RealTimeProvider struct{}

func (RealTimeProvider) Now() time.Time { return time.Now() }
