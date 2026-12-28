package ytmusic

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

func TestSearchSuggestions(t *testing.T) {
	got, err := fixtureClient(t).SearchSuggestions(t.Context(), typedText)
	if err != nil {
		t.Fatal(err)
	}
	// The results among them (musicResponsiveListItemRenderer) are left out.
	want := []string{
		"daft punk", "daft punk harder better faster stronger", "daft punk get lucky",
		"daft punk pentatonix", "daft punk veridis quo", "daft punk one more time",
	}
	if !slices.Equal(got, want) {
		t.Errorf("suggested %q, want %q", got, want)
	}
}

func TestSearchSuggestionsAnswers(t *testing.T) {
	for _, tc := range []struct {
		name, text, file string
		want             []string
	}{
		{"past searches", typedText, "testdata/signed_in/search_suggestions.json", []string{"daft punk aerodynamic", "daft punk"}},
		{"none", "zzz", "testdata/signed_in/like.json", nil},
		// No request goes out: the server would fail it.
		{"blank", " \t", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := serverClient(t, func(w http.ResponseWriter, r *http.Request) {
				endpoint, body := readRequest(t, r)
				if endpoint != "music/get_search_suggestions" || body["input"] != tc.text || tc.file == "" {
					t.Errorf("asked %s %v", endpoint, body)
				}
				http.ServeFile(w, r, tc.file)
			})
			got, err := c.SearchSuggestions(t.Context(), tc.text)
			if err != nil || !slices.Equal(got, tc.want) {
				t.Errorf("suggested %q, %v, want %q", got, err, tc.want)
			}
		})
	}
}

// The errors are logged, and must not hold what is typed.
func TestSearchSuggestionsErrorsHideText(t *testing.T) {
	c := serverClient(t, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "no", http.StatusInternalServerError)
	})
	_, err := c.SearchSuggestions(t.Context(), "secret")
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("err = %v, want one without the text", err)
	}
}
