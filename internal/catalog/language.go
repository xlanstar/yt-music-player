package catalog

import "context"

type languageKey struct{}

// WithLanguage has a Source asked with ctx answer in language, a BCP 47 tag
// as the front-ends' (locales), if it can.
func WithLanguage(ctx context.Context, language string) context.Context {
	if language == "" {
		return ctx
	}
	return context.WithValue(ctx, languageKey{}, language)
}

// Language is the language WithLanguage put in ctx, "" for the Source's own.
func Language(ctx context.Context) string {
	language, _ := ctx.Value(languageKey{}).(string)
	return language
}
