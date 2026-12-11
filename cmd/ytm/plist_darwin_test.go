package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// languagesPlist is testdata/languages.plist, which plutil made of
// languages.xml beside it: `plutil -convert binary1 -o languages.plist
// languages.xml`.
func languagesPlist(tb testing.TB) []byte {
	tb.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "languages.plist"))
	if err != nil {
		tb.Fatal(err)
	}
	return b
}

func TestPlistStrings(t *testing.T) {
	b := languagesPlist(t)
	many := make([]string, 0, 16)
	for _, l := range []string{"00", "01", "02", "03", "04", "05", "06", "07", "08", "09", "10", "11", "12", "13", "14"} {
		many = append(many, "l"+l)
	}
	for _, tc := range []struct {
		key  string
		want []string
		ok   bool
	}{
		{"AppleLanguages", []string{"en-TW", "zh-Hant-TW"}, true},
		// 16 items take a count of their own, and 語言 is UTF-16.
		{"Many", append(many, "語言"), true},
		{"Mixed", nil, false},
		{"AppleLocale", nil, false},
		{"Count", nil, false},
		{"Missing", nil, false},
	} {
		t.Run(tc.key, func(t *testing.T) {
			got, ok := plistStrings(b, tc.key)
			if ok != tc.ok || !slices.Equal(got, tc.want) {
				t.Errorf("plistStrings = %q, %v; want %q, %v", got, ok, tc.want, tc.ok)
			}
		})
	}
}

// TestPlistStringsMalformed checks that a list cut short or with any
// byte changed fails or reads, never panics.
func TestPlistStringsMalformed(t *testing.T) {
	b := languagesPlist(t)
	for n := range len(b) {
		if _, ok := plistStrings(b[:n], "AppleLanguages"); ok {
			t.Errorf("read %d bytes of %d", n, len(b))
		}
	}
	for i := range b {
		for _, c := range []byte{0x00, 0x0F, 0x7F, 0xFF} {
			bad := slices.Clone(b)
			bad[i] = c
			plistStrings(bad, "AppleLanguages")
		}
	}
	if _, ok := plistStrings([]byte("<?xml version=\"1.0\"?><plist/>"), "AppleLanguages"); ok {
		t.Error("read an XML property list")
	}
}

func FuzzPlistStrings(f *testing.F) {
	f.Add(languagesPlist(f))
	f.Fuzz(func(_ *testing.T, b []byte) { plistStrings(b, "AppleLanguages") })
}

// TestSystemLanguagesAsCF checks that the preferences' file names the
// language Core Foundation does.
func TestSystemLanguagesAsCF(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	b, err := os.ReadFile(filepath.Join(home, globalPreferences))
	langs, ok := plistStrings(b, "AppleLanguages")
	if err != nil || !ok {
		t.Skip("no AppleLanguages in", globalPreferences)
	}
	none := func(string) string { return "" }
	got := language(none, func() []string { return langs })
	if want := language(none, preferredLanguages); got != want {
		t.Errorf("the file's %q is %s, Core Foundation's %s", langs, got, want)
	}
}
