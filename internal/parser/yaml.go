package parser

import (
	"fmt"
	"slices"
	"strings"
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

	errYAMLUnmarshal      = "yaml unmarshal: %w"
	errExpectedMapping    = "expected mapping node, got %v"
	errYAMLKeyContext     = "key %q: %w"
	errUnsupportedYAMLNod = "unsupported YAML node kind: %v"
)

type YAMLParser struct{}

func NewYAMLParser() *YAMLParser {
	return &YAMLParser{}
}

func (p *YAMLParser) Parse(raw []byte) (*ir.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf(errYAMLUnmarshal, err)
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
		return nil, fmt.Errorf(errExpectedMapping, top.Kind)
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

	for i := 0; i+1 < len(mapNode.Content); i += 2 {
		keyNode, valNode := mapNode.Content[i], mapNode.Content[i+1]

		val, err := parseValue(valNode)
		if err != nil {
			return nil, fmt.Errorf(errYAMLKeyContext, keyNode.Value, err)
		}

		doc, req, sec := extractComment(keyNode.HeadComment, keyNode.LineComment, valNode.LineComment)

		children = append(children, &ir.Node{
			Key:      keyNode.Value,
			GoName:   ir.ToPascalCase(keyNode.Value),
			Kind:     val.Kind,
			Elem:     val.Elem,
			Default:  val.Default,
			Children: val.Children,
			Comment:  doc,
			Required: req,
			Secret:   sec,
		})
	}

	return children, nil
}

func parseValue(valNode *yaml.Node) (ir.Node, error) {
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
		return parseScalar(valNode), nil
	default:
		return ir.Node{}, fmt.Errorf(errUnsupportedYAMLNod, valNode.Kind)
	}
}

func parseScalar(valNode *yaml.Node) ir.Node {
	switch valNode.ShortTag() {
	case yamlTagNull:
		return ir.Node{
			Kind:    ir.KindString,
			Default: "",
		}
	case yamlTagInt:
		return ir.Node{
			Kind:    ir.KindInt,
			Default: valNode.Value,
		}
	case yamlTagFloat:
		return ir.Node{
			Kind:    ir.KindFloat,
			Default: valNode.Value,
		}
	case yamlTagBool:
		return ir.Node{
			Kind:    ir.KindBool,
			Default: valNode.Value,
		}
	case yamlTagStr:
		isNotQuoted := valNode.Style != yaml.DoubleQuotedStyle && valNode.Style != yaml.SingleQuotedStyle
		if isNotQuoted && valNode.Value != "" && valNode.Value != zeroLiteral {
			if _, err := time.ParseDuration(valNode.Value); err == nil {
				return ir.Node{
					Kind:    ir.KindDuration,
					Default: valNode.Value,
				}
			}
		}
		return ir.Node{
			Kind:    ir.KindString,
			Default: valNode.Value,
		}
	default:
		return ir.Node{
			Kind:    ir.InferScalarKind(valNode.Value),
			Default: valNode.Value,
		}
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
		defaultVal = strings.Join(scalarDefaults, sliceDefaultSep)
	}

	return ir.Node{
		Kind:    ir.KindSlice,
		Elem:    &unifiedElem,
		Default: defaultVal,
	}, nil
}
