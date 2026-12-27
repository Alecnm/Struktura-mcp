package adapter

import (
	"strings"
	"testing"
)

func TestGenerateRepoMapQueryOverrideDirPolicy(t *testing.T) {
	t.Parallel()

	root := writeFixture(t)
	queryDir := t.TempDir()
	args := map[string]any{
		"root":               root,
		"token_limit":        8192,
		"query_override_dir": queryDir,
	}

	deniedPool := NewPool(PoolOptions{MaxEntries: 2})
	deniedSession := newTestSessionWithPool(t, deniedPool)
	denied := callTool(t, testContext(t), deniedSession, "generate_repo_map", args)
	if !denied.IsError {
		t.Fatalf("query_override_dir was accepted without opt-in: %s", textContent(t, denied))
	}
	if !strings.Contains(textContent(t, denied), "query_override_dir") {
		t.Fatalf("error text missing query_override_dir: %s", textContent(t, denied))
	}

	allowedPool := NewPool(PoolOptions{MaxEntries: 2, AllowQueryOverrideDir: true})
	allowedSession := newTestSessionWithPool(t, allowedPool)
	allowed := callTool(t, testContext(t), allowedSession, "generate_repo_map", args)
	if allowed.IsError {
		t.Fatalf("query_override_dir rejected after opt-in: %s", textContent(t, allowed))
	}
	if !strings.Contains(textContent(t, allowed), "Target") {
		t.Fatalf("map missing Target: %s", textContent(t, allowed))
	}
}
