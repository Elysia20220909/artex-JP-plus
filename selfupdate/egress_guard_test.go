package selfupdate

import (
	"testing"

	"github.com/Autumn-27/artex/egresstest"
)

// TestMain (exchange_test.go) runs the package under egresstest, so a test that
// hands Stage or FetchLatest a plain &http.Client{} cannot reach GitHub.
func TestEgressGuardInstalled(t *testing.T) { egresstest.RequireGuarded(t, nil) }
