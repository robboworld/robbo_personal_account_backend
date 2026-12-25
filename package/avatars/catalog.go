package avatars

import (
	"errors"
	"strings"
)

const (
	Ava1 = "ava1"
	Ava2 = "ava2"
)

// ValidIDs is the whitelist of static avatar ids shipped with the frontend
// (frontend/src/constants/avatars.js, public/avatars/).
var ValidIDs = map[string]struct{}{
	Ava1: {}, Ava2: {},
	"ava3": {}, "ava4": {}, "ava5": {}, "ava6": {},
	// IDs 7–10 were retired. Never reuse them for another profile image.
	"ava11": {}, "ava12": {}, "ava13": {}, "ava14": {},
	"ava15": {}, "ava16": {}, "ava17": {}, "ava18": {},
	"ava19": {}, "ava20": {}, "ava21": {}, "ava22": {},
	"ava23": {}, "ava24": {}, "ava25": {},
}

// ErrInvalidAvatarID is returned when avatarId is not empty and not in ValidIDs.
var ErrInvalidAvatarID = errors.New("invalid avatar id")

// IsValidAvatarID reports whether id is a shipped avatar.
func IsValidAvatarID(id string) bool {
	_, ok := ValidIDs[strings.TrimSpace(id)]
	return ok
}

// NormalizeAvatarID returns trimmed id, or "" for clear/unset.
// Non-empty invalid ids return ErrInvalidAvatarID.
func NormalizeAvatarID(id string) (string, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return "", nil
	}
	if !IsValidAvatarID(id) {
		return "", ErrInvalidAvatarID
	}
	return id, nil
}
