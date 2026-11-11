package db

import (
	"strings"
	"testing"
)

// .onion はスコープに入れない。検査は DB に触れる前に行うので、ストア無しで確かめられる。
func TestAddAgentScopeRejectsOnion(t *testing.T) {
	s := &AssetStore{}
	for _, c := range []struct{ kind, value string }{
		{"root_domain", "abcdefghijklmnop.onion"},
		{"subdomain", "www.abcdefghijklmnop.onion:8080"},
		{"subdomain", "http://abcdefghijklmnop.onion/path"},
		{"ip", "abcdefghijklmnop.onion"},
	} {
		_, err := s.AddAgentScope(1, c.kind, c.value, "", "manual")
		if err == nil || !strings.Contains(err.Error(), ".onion") {
			t.Errorf("AddAgentScope(%s, %q) err = %v, want an .onion refusal", c.kind, c.value, err)
		}
	}
}
