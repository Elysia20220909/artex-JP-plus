package server

import (
	"testing"

	"github.com/Autumn-27/artex/egresstest"
)

// TestMain (testmain_test.go) runs the package under egresstest, so tests can
// only reach loopback through http.DefaultTransport and its clones.
func TestEgressGuardInstalled(t *testing.T) { egresstest.RequireGuarded(t, nil) }
