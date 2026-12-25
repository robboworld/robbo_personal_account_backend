package avatars

import "testing"

func TestShippedAvatarsAreValid(t *testing.T) {
	for _, id := range []string{
		"ava1", "ava2", "ava3", "ava4", "ava5", "ava6", "ava11", "ava12", "ava13", "ava14",
		"ava15", "ava16", "ava17", "ava18", "ava19",
		"ava20", "ava21", "ava22", "ava23", "ava24", "ava25",
	} {
		if !IsValidAvatarID(id) {
			t.Errorf("%s should be valid", id)
		}
	}
	for _, id := range []string{"ava7", "ava8", "ava9", "ava10", "ava26", "../x", "ava0"} {
		if IsValidAvatarID(id) {
			t.Errorf("%s should be invalid", id)
		}
	}
}
