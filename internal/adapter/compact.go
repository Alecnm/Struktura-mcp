package adapter

import (
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/alecnm/struktura/pkg/model"
)

// compactToolResult keeps the full typed response in MCP structuredContent while
// giving the model a compact, budget-aligned text rendering. This avoids the
// 1.5-3x JSON-key overhead of serializing full response structs into the model
// context while preserving machine-readable results for structured clients.
func compactToolResult[T any](text string, out T) (*mcp.CallToolResult, T, error) {
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: text}},
	}, out, nil
}

func formatCompactSearchSymbols(resp model.SearchSymbolsResponse) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# query=%s truncated=%t tokens=%d items=%d\n", resp.Query, resp.Truncated, resp.TokenCount, len(resp.Items))
	for _, item := range resp.Items {
		if item.Kind == model.SearchMatchFile {
			fmt.Fprintf(&b, "file\t%s\n", item.File)
			continue
		}
		fmt.Fprintf(&b, "symbol\t%s:%d\t%s\t%s\n", item.File, item.Line, item.Symbol, item.TagKind)
	}
	for _, warning := range resp.Warnings {
		fmt.Fprintf(&b, "# warning: %s\n", warning)
	}
	return b.String()
}

func formatCompactBuildContext(resp model.BuildContextResponse) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# tokens=%d truncated=%t items=%d\n", resp.TokenCount, resp.Truncated, len(resp.Items))
	for i, item := range resp.Items {
		if i > 0 {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "[%s", item.Kind)
		if item.Detail != "" {
			fmt.Fprintf(&b, ":%s", item.Detail)
		}
		fmt.Fprintf(&b, "] %s", item.File)
		if item.Line > 0 {
			fmt.Fprintf(&b, ":%d", item.Line)
			if item.EndLine > item.Line {
				fmt.Fprintf(&b, "-%d", item.EndLine)
			}
		}
		if item.Symbol != "" {
			fmt.Fprintf(&b, " %s", item.Symbol)
		}
		if item.Confidence != "" {
			fmt.Fprintf(&b, " confidence=%s", item.Confidence)
		}
		if item.Text != "" {
			b.WriteByte('\n')
			b.WriteString(item.Text)
		}
	}
	for _, warning := range resp.Warnings {
		fmt.Fprintf(&b, "\n# warning: %s", warning)
	}
	return b.String()
}

func formatCompactOutline(resp model.FileOutlineResponse) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# file=%s truncated=%t tokens=%d\n", resp.File, resp.Truncated, resp.TokenCount)
	for _, item := range resp.Items {
		fmt.Fprintf(&b, "%s\t%d-%d\t%s", item.Kind, item.Line, item.EndLine, item.Symbol)
		if item.Receiver != "" {
			fmt.Fprintf(&b, "\treceiver=%s", item.Receiver)
		}
		if item.Interface {
			b.WriteString("\tinterface=true")
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func formatCompactSymbolBody(resp model.SymbolBodyResponse) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s:%d-%d %s tokens=%d truncated=%t\n", resp.File, resp.StartLine, resp.EndLine, resp.Symbol, resp.TokenCount, resp.Truncated)
	b.WriteString(strings.Join(resp.Lines, "\n"))
	if len(resp.Lines) > 0 {
		b.WriteByte('\n')
	}
	return b.String()
}

func formatCompactNeighborhood(resp model.NeighborhoodResponse) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# target=%s truncated=%t tokens=%d items=%d\n", resp.Target, resp.Truncated, resp.TokenCount, len(resp.Items))
	for _, item := range resp.Items {
		fmt.Fprintf(&b, "%s\t%s:%d\t%s\tweight=%.4f\thops=%d", item.Direction, item.File, item.Line, item.Symbol, item.Weight, item.Hops)
		if item.Confidence != "" {
			fmt.Fprintf(&b, "\tconfidence=%s", item.Confidence)
		}
		b.WriteByte('\n')
	}
	for _, warning := range resp.Warnings {
		fmt.Fprintf(&b, "# warning: %s\n", warning)
	}
	return b.String()
}

func formatCompactImpact(resp model.ImpactAnalysisResponse) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# target=%s truncated=%t tokens=%d items=%d\n", resp.Target, resp.Truncated, resp.TokenCount, len(resp.Items))
	for _, item := range resp.Items {
		fmt.Fprintf(&b, "impact\t%s\thops=%d", item.File, item.Hops)
		if item.Weight > 0 {
			fmt.Fprintf(&b, "\tweight=%.2f", item.Weight)
		}
		if len(item.Symbols) > 0 {
			fmt.Fprintf(&b, "\tsymbols=%s", strings.Join(item.Symbols, ","))
		}
		if item.Test {
			b.WriteString("\ttest=true")
		}
		if item.Confidence != "" {
			fmt.Fprintf(&b, "\tconfidence=%s", item.Confidence)
		}
		b.WriteByte('\n')
	}
	for _, test := range resp.RelatedTests {
		fmt.Fprintf(&b, "related_test\t%s\n", test)
	}
	for _, warning := range resp.Warnings {
		fmt.Fprintf(&b, "# warning: %s\n", warning)
	}
	return b.String()
}

func formatCompactRepoMap(resp generateRepoMapResult) string {
	var b strings.Builder
	b.WriteString(resp.RenderedMap)
	if !strings.HasSuffix(resp.RenderedMap, "\n") {
		b.WriteByte('\n')
	}
	for _, warning := range resp.Warnings {
		fmt.Fprintf(&b, "# warning: %s\n", warning)
	}
	return b.String()
}
