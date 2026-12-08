package locales

import (
	"encoding/json/v2"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// argument matches an ICU argument's name: {name}, {name, plural, …}.
var argument = regexp.MustCompile(`\{\s*([A-Za-z_]\w*)\s*[,}]`)

// TestCatalogsMatch holds every catalog to the source's messages and their
// arguments; mygo generate only warns of a missing one.
func TestCatalogsMatch(t *testing.T) {
	source := catalog(t, "en.json")
	names, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range names {
		name := e.Name()
		if name == "en.json" || !strings.HasSuffix(name, ".json") {
			continue
		}
		other := catalog(t, name)
		for _, key := range slices.Sorted(maps.Keys(source)) {
			msg, ok := other[key]
			if !ok {
				t.Errorf("%s: %s missing", name, key)
				continue
			}
			if got, want := arguments(msg), arguments(source[key]); !slices.Equal(got, want) {
				t.Errorf("%s: %s takes %v, en.json %v", name, key, got, want)
			}
		}
		for key := range other {
			if _, ok := source[key]; !ok {
				t.Errorf("%s: %s not in en.json", name, key)
			}
		}
	}
}

// catalog reads a catalog's messages, without the source's @ metadata.
func catalog(t *testing.T, name string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	var all map[string]any
	if err := json.Unmarshal(data, &all); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	msgs := map[string]string{}
	for key, v := range all {
		if strings.HasPrefix(key, "@") {
			continue
		}
		s, ok := v.(string)
		if !ok {
			t.Fatalf("%s: %s is not a string", name, key)
		}
		msgs[key] = s
	}
	return msgs
}

func arguments(msg string) []string {
	var names []string
	for _, m := range argument.FindAllStringSubmatch(msg, -1) {
		names = append(names, m[1])
	}
	slices.Sort(names)
	return slices.Compact(names)
}
