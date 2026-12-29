package parser

import (
	"encoding/json"
	"strings"

	"github.com/Peqchji/go-propgen/internal/ir"
)

const (
	lineBreak         = "\n"
	spaceSep          = " "
	sliceDefaultSep   = ","
	jsonArrayPrefix   = "["
	commentPrefix     = "#"
	zeroLiteral       = "0"
	directiveRequired = "@required"
	directiveSecret   = "@secret"
)

var nonScalarKinds = []ir.Kind{
	ir.KindObject,
	ir.KindSlice,
	ir.KindAny,
}

func unifyNodes(a, b ir.Node) ir.Node {
	if a.Kind == ir.KindObject && b.Kind == ir.KindObject {
		return ir.Node{
			Kind:     ir.KindObject,
			Children: mergeChildren(a.Children, b.Children),
		}
	}

	if a.Kind == ir.KindSlice && b.Kind == ir.KindSlice {
		if a.Elem == nil {
			return b
		}

		if b.Elem == nil {
			return a
		}

		elem := unifyNodes(*a.Elem, *b.Elem)
		return ir.Node{
			Kind: ir.KindSlice,
			Elem: &elem,
		}
	}

	return ir.Node{
		Kind: ir.UnifyKinds(a.Kind, b.Kind),
	}
}

func mergeChildren(base, incoming []*ir.Node) []*ir.Node {
	merged := make([]*ir.Node, 0, len(base)+len(incoming))
	indexByKey := make(map[string]int, len(base)+len(incoming))

	for _, n := range base {
		cp := *n
		indexByKey[cp.Key] = len(merged)
		merged = append(merged, &cp)
	}

	for _, inc := range incoming {
		idx, exists := indexByKey[inc.Key]
		if !exists {
			cp := *inc
			indexByKey[cp.Key] = len(merged)
			merged = append(merged, &cp)
			continue
		}

		existing := *merged[idx]
		unified := unifyNodes(existing, *inc)
		existing.Kind = unified.Kind
		existing.Elem = unified.Elem
		existing.Children = unified.Children
		existing.Required = existing.Required || inc.Required
		existing.Secret = existing.Secret || inc.Secret
		if existing.Comment == "" {
			existing.Comment = inc.Comment
		}
		merged[idx] = &existing
	}

	return merged
}

// markSecret marks everything below a secret node as secret too, so that a
// directive on an object or list also covers the values inside it.
func markSecret(n *ir.Node) {
	if n == nil {
		return
	}

	n.Secret = true
	markSecret(n.Elem)
	for _, child := range n.Children {
		markSecret(child)
	}
}

// encodeListDefault joins list items with commas. Items that wouldn't survive
// being split and trimmed again are encoded as a JSON array of strings instead.
func encodeListDefault(items []string) string {
	joined := strings.Join(items, sliceDefaultSep)

	ambiguous := strings.HasPrefix(joined, jsonArrayPrefix)
	for _, item := range items {
		if item == "" || item != strings.TrimSpace(item) || strings.Contains(item, sliceDefaultSep) {
			ambiguous = true
		}
	}
	if !ambiguous {
		return joined
	}

	encoded, err := json.Marshal(items)
	if err != nil {
		// Marshaling a []string can't fail.
		panic(err)
	}

	return string(encoded)
}

func extractComment(blocks ...string) (doc string, required bool, secret bool) {
	var parts []string

	for _, block := range blocks {
		if block == "" {
			continue
		}
		for _, rawLine := range strings.Split(block, lineBreak) {
			line := strings.TrimSpace(rawLine)
			line = strings.TrimLeft(line, commentPrefix)
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}

			if strings.Contains(line, directiveRequired) {
				required = true
				line = strings.ReplaceAll(line, directiveRequired, "")
			}

			if strings.Contains(line, directiveSecret) {
				secret = true
				line = strings.ReplaceAll(line, directiveSecret, "")
			}

			clean := strings.Join(strings.Fields(line), spaceSep)
			if clean != "" {
				parts = append(parts, clean)
			}
		}
	}

	return strings.Join(parts, spaceSep), required, secret
}
