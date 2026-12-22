package check

import "testing"

func TestMatch(t *testing.T) {
	for _, c := range []struct {
		pat, name string
		want      bool
	}{
		{"**/auth/**", "internal/auth/login.go", true},
		{"**/auth/**", "auth/x.go", true},
		{"**/auth*", "services/authn.go", true},
		{"**/auth*", "internal/auth/login.go", false},
		{"**/*oauth*", "a/b/my_oauth_client.go", true},
		{"**/*secret*", "secrets.yaml", true},
		{"**/migrations/**", "db/migrations/001.sql", true},
		{".github/workflows/**", ".github/workflows/ci.yml", true},
		{".github/workflows/**", "x/.github/workflows/ci.yml", false},
		{"**/go.mod", "go.mod", true},
		{"**/go.mod", "services/api/go.mod", true},
		{"**/go.mod", "services/api/go.mod.bak", false},
		{"**/go.mod", "main.go", false},
	} {
		if got := Match(c.pat, c.name); got != c.want {
			t.Errorf("Match(%q, %q) = %v, want %v", c.pat, c.name, got, c.want)
		}
	}
}
