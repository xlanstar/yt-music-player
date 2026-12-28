package ytmusic

import (
	"context"
	"fmt"
	"strings"
)

// suggestionsResponse is get_search_suggestions', the only one whose
// contents are a list. Its entries of other renderers are results.
type suggestionsResponse struct {
	Contents []struct {
		Section struct {
			Contents []struct {
				Typed *suggestion `json:"searchSuggestionRenderer"`
				// Past is a past search of the account's.
				Past *suggestion `json:"historySuggestionRenderer"`
			} `json:"contents"`
		} `json:"searchSuggestionsSectionRenderer"`
	} `json:"contents"`
}

type suggestion struct {
	NavigationEndpoint struct {
		Search struct {
			Query string `json:"query"`
		} `json:"searchEndpoint"`
	} `json:"navigationEndpoint"`
}

// SearchSuggestions returns the searches YouTube Music completes text to,
// signed in the account's past ones too. Its errors, which are logged,
// leave text out.
func (c *Client) SearchSuggestions(ctx context.Context, text string) ([]string, error) {
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	c.load()
	resp, err := publicCall[suggestionsResponse](ctx, c.api, "music/get_search_suggestions", map[string]any{"input": text})
	if err != nil {
		return nil, fmt.Errorf("ytmusic: search suggestions: %w", err)
	}
	return resp.queries(), nil
}

func (r *suggestionsResponse) queries() []string {
	var queries []string
	for _, section := range r.Contents {
		for _, entry := range section.Section.Contents {
			for _, s := range [...]*suggestion{entry.Typed, entry.Past} {
				if s != nil && s.NavigationEndpoint.Search.Query != "" {
					queries = append(queries, s.NavigationEndpoint.Search.Query)
				}
			}
		}
	}
	return queries
}
