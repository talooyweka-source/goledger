package models

import (
	"crypto/rand"
	"fmt"
)

// newID returns a random RFC 4122 version 4 UUID.
// It is used by the models' BeforeCreate hooks so primary keys are always set.
func newID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate id: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 10
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// assignID sets id to a fresh UUID when it is empty.
func assignID(id *string) error {
	if *id != "" {
		return nil
	}

	generated, err := newID()
	if err != nil {
		return err
	}
	*id = generated
	return nil
}
