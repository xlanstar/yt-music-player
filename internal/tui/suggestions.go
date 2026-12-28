package tui

import "slices"

// suggestState is the searches suggested under the search's input: picked
// is the one the arrows are on, "" none, and list how far they scrolled.
type suggestState struct {
	picked string
	list   listState
}

// suggest has the searches that complete text suggested; "" closes the list.
func (m *model) suggest(text string) {
	m.suggested = suggestState{}
	m.loader.Suggest(text)
}

// suggestions are the searches that show under the input, while typing on
// a screen with a row for them.
func (m *model) suggestions() []string {
	if !m.isTyping || m.isHelp || layout(m.layoutIn()).body.Dy() < 2 {
		return nil
	}
	return m.loader.Suggestions()
}

// pickSuggestion moves by delta among the suggestions, and before the
// first back to the text typed.
func (m *model) pickSuggestion(delta int) bool {
	s := m.suggestions()
	if len(s) == 0 {
		return false
	}
	at := min(max(slices.Index(s, m.suggested.picked)+delta, -1), len(s)-1)
	m.suggested.picked = ""
	if at >= 0 {
		m.suggested.picked = s[at]
	}
	return true
}

// takeSuggestion puts s in the input, searches for it at once, and stops
// typing, so that the keys browse what it finds.
func (m *model) takeSuggestion(s string) {
	m.query, m.search = s, listState{}
	m.loader.SearchNow(s)
	m.stopTyping()
}

// suggestionPage lists the suggestions, scrolled to the one picked, on half
// of the free rows at most, one at least, so that results show too.
func (m *model) suggestionPage(free int) (p page, rows int) {
	s := m.suggestions()
	if len(s) == 0 {
		return page{}, 0
	}
	rows = min(len(s), max(free/2, 1))
	l := &m.suggested.list
	p = page{list: l, n: len(s), at: func(i int) item { return item{kind: itemSuggestion, text: s[i]} }}
	picked := slices.Index(s, m.suggested.picked)
	l.cursor = picked
	l.fit(p.n, rows, p.selectable)
	l.cursor = picked // -1 for none, which fit moves to the first
	return p, rows
}
