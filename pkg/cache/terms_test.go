package cache

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTermsKeyIsolation(t *testing.T) {
	scope := TermsScope{Endpoint: "https://terms.test/isrequired", Site: "lightwell", Login: "User", Event: "network", Version: "1"}
	seen := map[string]bool{TermsKey(scope): true}
	for _, field := range []string{"endpoint", "site", "login", "event", "version"} {
		other := scope
		switch field {
		case "endpoint":
			other.Endpoint += "/other"
		case "site":
			other.Site += ":other"
		case "login":
			other.Login = "user"
		case "event":
			other.Event = "academic"
		case "version":
			other.Version = "2"
		}
		key := TermsKey(other)
		assert.False(t, seen[key], field)
		assert.NotContains(t, key, "User")
		seen[key] = true
	}
	assert.NotEqual(t, TermsKey(TermsScope{Site: "a:b", Login: "c"}), TermsKey(TermsScope{Site: "a", Login: "b:c"}))
}

func TestNoOpTerms(t *testing.T) {
	noop := NewNoOpCache()
	require.NoError(t, noop.SetTermsNotRequired(t.Context(), TermsScope{Login: "user"}, 0))
	hit, err := noop.GetTermsNotRequired(t.Context(), TermsScope{Login: "user"})
	assert.False(t, hit)
	require.ErrorIs(t, err, ErrNotFound)
}
