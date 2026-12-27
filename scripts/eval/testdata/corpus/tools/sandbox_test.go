package tools

import "testing"

func TestCreateSandbox(t *testing.T) {
	registry := &Registry{}
	manager := NewSandboxManager(registry)
	if got := manager.CreateSandbox("dev", "php:8.4"); got != "sandbox-dev" {
		t.Fatalf("got %q", got)
	}
}
