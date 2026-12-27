package adapter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecnm/struktura/pkg/model"
)

func TestVueSFCContract(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	files := map[string]string{
		"components/Child.vue": `<template>
  <span>child</span>
</template>

<script setup lang="ts">
const label = () => 'child'
</script>
`,
		"components/Parent.vue": `<template>
  <Child />
</template>

<script setup lang="ts">
import Child from './Child.vue'
</script>
`,
		"components/FlashMessage.vue": `<template>
  <TransitionGroup>
    <Message />
  </TransitionGroup>
</template>

<script setup lang="ts">
import { computed } from 'vue'
const visibleMessages = computed(() => [])
const getSeverity = (type: string) => type
</script>
`,
	}
	for rel, content := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir %q: %v", rel, err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %q: %v", rel, err)
		}
	}

	session := newTestSession(t)
	ctx := testContext(t)

	search := decodeToolResult[model.SearchSymbolsResponse](t, callTool(t, ctx, session, "search_symbols", map[string]any{
		"root":         root,
		"query":        "FlashMessage",
		"token_budget": 2000,
	}))
	foundComponent := false
	for _, item := range search.Items {
		if item.Kind == model.SearchMatchSymbol && item.Symbol == "FlashMessage" && item.TagKind == model.KindDef &&
			item.File == "components/FlashMessage.vue" {
			foundComponent = true
		}
	}
	if !foundComponent {
		t.Fatalf("search did not find Vue component definition: %#v", search.Items)
	}

	outline := decodeToolResult[model.FileOutlineResponse](t, callTool(t, ctx, session, "file_outline", map[string]any{
		"root":         root,
		"file":         "components/FlashMessage.vue",
		"token_budget": 2000,
	}))
	haveComponent, haveFunction := false, false
	for _, item := range outline.Items {
		if item.Symbol == "FlashMessage" {
			haveComponent = true
		}
		if item.Symbol == "getSeverity" {
			haveFunction = true
		}
	}
	if !haveComponent || !haveFunction {
		t.Fatalf("Vue outline missing component/script symbols: %+v", outline.Items)
	}

	body := decodeToolResult[model.SymbolBodyResponse](t, callTool(t, ctx, session, "symbol_body", map[string]any{
		"root":   root,
		"file":   "components/FlashMessage.vue",
		"symbol": "getSeverity",
	}))
	if len(body.Lines) == 0 || !strings.Contains(strings.Join(body.Lines, "\n"), "getSeverity") {
		t.Fatalf("unexpected Vue symbol body: %+v", body)
	}

	neighborhood := decodeToolResult[model.NeighborhoodResponse](t, callTool(t, ctx, session, "neighborhood", map[string]any{
		"root":         root,
		"target":       "Child",
		"hops":         1,
		"token_budget": 2000,
	}))
	foundCaller := false
	for _, item := range neighborhood.Items {
		if item.Direction == model.NeighborCaller && item.File == "components/Parent.vue" && item.Symbol == "Child" {
			foundCaller = true
		}
	}
	if !foundCaller {
		t.Fatalf("Vue neighborhood missing Parent.vue -> Child: %+v", neighborhood.Items)
	}
}

func TestExternalFrontendVueRegression(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping optional frontend checkout regression in short mode")
	}
	envSrc := os.Getenv("STRUKTURA_ENV_SRC")
	if envSrc == "" {
		t.Skip("skipping optional frontend checkout regression: STRUKTURA_ENV_SRC is not set")
	}
	root := filepath.Join(envSrc, "js-packages")
	if _, err := os.Stat(filepath.Join(root, "packages/ui/src/components/FlashMessage.vue")); err != nil {
		t.Skipf("frontend checkout not present at %s: %v", root, err)
	}

	session := newTestSession(t)
	ctx := testContext(t)

	search := decodeToolResult[model.SearchSymbolsResponse](t, callTool(t, ctx, session, "search_symbols", map[string]any{
		"root":         root,
		"query":        "FlashMessage",
		"token_budget": 2000,
	}))
	foundSymbol, foundFile := false, false
	for _, item := range search.Items {
		if item.File != "packages/ui/src/components/FlashMessage.vue" {
			continue
		}
		if item.Kind == model.SearchMatchSymbol && item.Symbol == "FlashMessage" && item.TagKind == model.KindDef {
			foundSymbol = true
		}
		if item.Kind == model.SearchMatchFile {
			foundFile = true
		}
	}
	if !foundSymbol || !foundFile {
		t.Fatalf("frontend FlashMessage search missing symbol/file: %#v", search.Items)
	}

	outline := decodeToolResult[model.FileOutlineResponse](t, callTool(t, ctx, session, "file_outline", map[string]any{
		"root":         root,
		"file":         "packages/ui/src/components/FlashMessage.vue",
		"token_budget": 2000,
	}))
	if len(outline.Items) == 0 {
		t.Fatalf("frontend FlashMessage outline is empty: %+v", outline)
	}
}
