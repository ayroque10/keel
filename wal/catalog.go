package wal

import (
	"fmt"
	"unicode/utf8"
)

// SystemSpace is reserved for the engine's own catalog (name <-> id mapping).
// User Put and Delete records may never target it.
const SystemSpace uint32 = 0

// MaxSpaceNameSize bounds the length of a keyspace name in bytes.
const MaxSpaceNameSize = 255

// validateSpaceName enforces: 1..255 bytes, valid UTF-8, no control characters.
func validateSpaceName(name string) error {
	if name == "" {
		return fmt.Errorf("%w: space name must not be empty", ErrInvalid)
	}
	if len(name) > MaxSpaceNameSize {
		return fmt.Errorf("%w: space name is %d bytes, max %d", ErrInvalid, len(name), MaxSpaceNameSize)
	}
	if !utf8.ValidString(name) {
		return fmt.Errorf("%w: space name is not valid UTF-8", ErrInvalid)
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("%w: space name contains a control character", ErrInvalid)
		}
	}
	return nil
}
