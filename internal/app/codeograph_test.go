package app

import "testing"

// The identity methods need no Wails application.
func TestIdentity(t *testing.T) {
	c := &Codeograph{}
	if got := c.Name(); got != "Codeograph" {
		t.Errorf("Name() = %q", got)
	}
	if got := c.Description(); got == "" {
		t.Error("Description() is empty")
	}
	if got := c.Version(); got != defaultVersion {
		t.Errorf("Version() = %q, want %q", got, defaultVersion)
	}
}

func TestAppTile(t *testing.T) {
	s := &AppTile{app: &Codeograph{}}
	if s.Name() != name || s.Version() != version {
		t.Errorf("AppTile = %q %q, want %q %q", s.Name(), s.Version(), name, version)
	}
}
