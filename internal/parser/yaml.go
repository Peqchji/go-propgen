package parser

import (
	"fmt"
	"slices"
	"strconv"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/Peqchji/go-propgen/internal/ir"
)

const (
	yamlTagNull  = "!!null"
	yamlTagBool  = "!!bool"
	yamlTagStr   = "!!str"
	yamlTagInt   = "!!int"
	yamlTagFloat = "!!float"
	yamlTagMerge = "!!merge"
)

type YAMLParser struct{}

func NewYAMLParser() *YAMLParser {
	return &YAMLParser{}
}

func (p *YAMLParser) Parse(raw []byte) (*ir.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("yaml unmarshal: %w", err)
	}

	rootIr := &ir.Node{
		GoName: ir.RootGoName,
		Kind:   ir.RootKind,
	}

	if doc.Kind == 0 || len(doc.Content) == 0 {
		return rootIr, nil
	}

	top := doc.Content[0]
	if top.Kind == yaml.ScalarNode && top.ShortTag() == yamlTagNull {
		return rootIr, nil
	}

	if top.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%w, got a %s", ErrExpectedObjectRoot, yamlKindName(top.Kind))
	}

	// Decoding rejects what walking the nodes below can't handle: aliases that
	// contain themselves or expand excessively, and duplicate keys.
	var discard map[string]any
	if err := top.Decode(&discard); err != nil {
		return nil, fmt.Errorf("yaml decode: %w", err)
	}

	children, err := parseMapping(top)
	if err != nil {
		return nil, err
	}
	rootIr.Children = children

	return rootIr, nil
}

func parseMapping(mapNode *yaml.Node) ([]*ir.Node, error) {
	children := make([]*ir.Node, 0, len(mapNode.Content)/2)

	for _, pair := range mappingPairs(mapNode) {
		keyNode, valNode := pair.key, pair.val

		goName := ir.ToPascalCase(keyNode.Value)
		if goName == "" {
			return nil, fmt.Errorf("key %q: %w", keyNode.Value, ErrInvalidKey)
		}

		val, err := parseValue(valNode)
		if err != nil {
			return nil, fmt.Errorf("key %q: %w", keyNode.Value, err)
		}

		doc, req, sec := extractComment(keyNode.HeadComment, keyNode.LineComment, valNode.LineComment)

		child := &ir.Node{
			Key:      keyNode.Value,
			GoName:   goName,
			Kind:     val.Kind,
			Elem:     val.Elem,
			Default:  val.Default,
			Children: val.Children,
			Comment:  doc,
			Required: req,
			Secret:   sec,
		}
		if sec {
			markSecret(child)
		}
		children = append(children, child)
	}

	return children, nil
}

type yamlPair struct {
	key, val *yaml.Node
}

// mappingPairs returns the entries of a mapping with its merge keys ("<<")
// expanded. As in YAML, the mapping's own keys win over merged ones, and
// earlier merges win over later ones.
func mappingPairs(mapNode *yaml.Node) []yamlPair {
	var pairs []yamlPair
	var merged []*yaml.Node
	seen := make(map[string]struct{}, len(mapNode.Content)/2)

	for i := 0; i+1 < len(mapNode.Content); i += 2 {
		key, val := mapNode.Content[i], mapNode.Content[i+1]
		if key.ShortTag() != yamlTagMerge {
			seen[key.Value] = struct{}{}
			pairs = append(pairs, yamlPair{key, val})
			continue
		}

		if source := resolveAlias(val); source.Kind == yaml.SequenceNode {
			merged = append(merged, source.Content...)
		} else {
			merged = append(merged, source)
		}
	}

	for _, source := range merged {
		for _, pair := range mappingPairs(resolveAlias(source)) {
			if _, exists := seen[pair.key.Value]; exists {
				continue
			}
			seen[pair.key.Value] = struct{}{}
			pairs = append(pairs, pair)
		}
	}

	return pairs
}

func resolveAlias(n *yaml.Node) *yaml.Node {
	for n.Kind == yaml.AliasNode {
		n = n.Alias
	}

	return n
}

func yamlKindName(k yaml.Kind) string {
	switch k {
	case yaml.SequenceNode:
		return "list"
	case yaml.ScalarNode:
		return "scalar"
	default:
		return "different node"
	}
}

func parseValue(valNode *yaml.Node) (ir.Node, error) {
	valNode = resolveAlias(valNode)

	switch valNode.Kind {
	case yaml.MappingNode:
		children, err := parseMapping(valNode)
		if err != nil {
			return ir.Node{}, err
		}
		return ir.Node{Kind: ir.KindObject, Children: children}, nil
	case yaml.SequenceNode:
		return parseSequence(valNode)
	case yaml.ScalarNode:
		return parseScalar(valNode)
	default:
		return ir.Node{}, fmt.Errorf("unsupported YAML node kind: %v", valNode.Kind)
	}
}

func parseScalar(valNode *yaml.Node) (ir.Node, error) {
	switch valNode.ShortTag() {
	case yamlTagNull:
		return ir.Node{
			Kind:    ir.KindString,
			Default: "",
		}, nil
	case yamlTagInt:
		// YAML allows forms such as 0x1F and 1_000 that the loader doesn't read
		// from a default tag, so store the plain decimal value.
		var n int64
		if err := valNode.Decode(&n); err != nil {
			return ir.Node{}, fmt.Errorf("integer %s is out of range", valNode.Value)
		}
		return ir.Node{
			Kind:    ir.KindInt,
			Default: strconv.FormatInt(n, 10),
		}, nil
	case yamlTagFloat:
		def := valNode.Value
		if _, err := strconv.ParseFloat(def, 64); err != nil {
			var f float64
			if err := valNode.Decode(&f); err != nil {
				return ir.Node{}, fmt.Errorf("invalid float %s: %w", valNode.Value, err)
			}
			def = strconv.FormatFloat(f, 'g', -1, 64)
		}
		return ir.Node{
			Kind:    ir.KindFloat,
			Default: def,
		}, nil
	case yamlTagBool:
		return ir.Node{
			Kind:    ir.KindBool,
			Default: valNode.Value,
		}, nil
	case yamlTagStr:
		isNotQuoted := valNode.Style != yaml.DoubleQuotedStyle && valNode.Style != yaml.SingleQuotedStyle
		if isNotQuoted && valNode.Value != "" && valNode.Value != zeroLiteral {
			if _, err := time.ParseDuration(valNode.Value); err == nil {
				return ir.Node{
					Kind:    ir.KindDuration,
					Default: valNode.Value,
				}, nil
			}
		}
		return ir.Node{
			Kind:    ir.KindString,
			Default: valNode.Value,
		}, nil
	default:
		return ir.Node{
			Kind:    ir.InferScalarKind(valNode.Value),
			Default: valNode.Value,
		}, nil
	}
}

func parseSequence(seqNode *yaml.Node) (ir.Node, error) {
	if len(seqNode.Content) == 0 {
		return ir.Node{
			Kind: ir.KindSlice,
			Elem: nil,
		}, nil
	}

	var unifiedElem ir.Node
	var scalarDefaults []string
	isAllScalars := true

	for i, itemNode := range seqNode.Content {
		item, err := parseValue(itemNode)
		if err != nil {
			return ir.Node{}, err
		}

		if slices.Contains(nonScalarKinds, item.Kind) {
			isAllScalars = false
		} else {
			scalarDefaults = append(scalarDefaults, item.Default)
		}

		itemSchema := ir.Node{
			Kind:     item.Kind,
			Elem:     item.Elem,
			Children: item.Children,
		}

		if i == 0 {
			unifiedElem = itemSchema
		} else {
			unifiedElem = unifyNodes(unifiedElem, itemSchema)
		}
	}

	defaultVal := ""
	if isAllScalars && unifiedElem.Kind != ir.KindAny {
		defaultVal = encodeListDefault(scalarDefaults)
	}

	return ir.Node{
		Kind:    ir.KindSlice,
		Elem:    &unifiedElem,
		Default: defaultVal,
	}, nil
}
