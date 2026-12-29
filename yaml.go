package propgen

import (
	"gopkg.in/yaml.v3"
)

const (
	yamlTagTimestamp = "!!timestamp"
	yamlTagStr       = "!!str"
)

// yamlParser is a koanf parser that keeps timestamps as the text written in
// the file. Decoding them to time.Time would lose the original format, and
// no generated field type can hold a time.Time.
type yamlParser struct{}

func (yamlParser) Unmarshal(raw []byte) (map[string]any, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	timestampsToStrings(&doc)

	var out map[string]any
	if err := doc.Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

func (yamlParser) Marshal(m map[string]any) ([]byte, error) {
	return yaml.Marshal(m)
}

func timestampsToStrings(n *yaml.Node) {
	if n.Kind == yaml.ScalarNode && n.ShortTag() == yamlTagTimestamp {
		n.Tag = yamlTagStr
	}
	for _, child := range n.Content {
		timestampsToStrings(child)
	}
}
