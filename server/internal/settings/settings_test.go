package settings

import "testing"

func TestOnlySensibleValuesAreAccepted(t *testing.T) {
	for _, c := range []struct {
		key  string
		v    int
		good bool
	}{
		{"voice_silence_ms", 2000, true}, {"voice_silence_ms", 0, true}, {"voice_silence_ms", 800, true},
		{"voice_silence_ms", 200, false}, // would cut people off between words
		{"voice_silence_ms", 60000, false}, {"voice_silence_ms", -1, false},
		{"voice_no_speech_ms", 8000, true}, {"voice_no_speech_ms", 1000, false},
		{"something_else", 5, false},
	} {
		if err := Check(c.key, c.v); (err == nil) != c.good {
			t.Errorf("%s=%d: %v", c.key, c.v, err)
		}
	}
}
