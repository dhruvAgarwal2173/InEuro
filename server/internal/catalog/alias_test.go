package catalog

import (
	"strings"
	"testing"
)

func TestTradeNamesAreFoundAsWholeWords(t *testing.T) {
	list := []Alias{
		{Term: "diya", Targets: []string{"8306", "94055000"}},
		{Term: "coco peat", Targets: []string{"53050040"}},
		{Term: "tee", Targets: []string{"6109"}},
		{Term: "brass lamp", Targets: []string{"94055000", "7419"}},
	}
	for phrase, want := range map[string]string{
		"Brass Diyas":         "8306 94055000",      // plural, capitals
		"coco-peat blocks":    "53050040",           // punctuation between the words
		"steel sheets":        "",                   // "tee" inside "steel" or "sheets" is not the word tee
		"brass lamp and diya": "8306 94055000 7419", // two names, each target once
		"":                    "",
	} {
		if got := strings.Join(AliasTargets(list, phrase), " "); got != want {
			t.Errorf("%q: got %q, want %q", phrase, got, want)
		}
	}
}
