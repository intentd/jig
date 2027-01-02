package spec

import (
	"errors"

	"gopkg.in/yaml.v3"
)

// maxNodes bounds a node once its aliases are written out, so a few nested
// aliases can't grow without end.
const maxNodes = 100_000

// marshalNode encodes n to be decoded again on its own. Its aliases are
// written out first: an anchor they name may be elsewhere in the file.
func marshalNode(n *yaml.Node) ([]byte, error) {
	budget := maxNodes
	var expand func(n *yaml.Node) (*yaml.Node, error)
	expand = func(n *yaml.Node) (*yaml.Node, error) {
		if budget--; budget < 0 {
			return nil, errors.New("yaml: aliases expand to too much")
		}
		if n.Kind == yaml.AliasNode {
			return expand(n.Alias)
		}
		out := *n
		out.Anchor = ""
		out.Content = make([]*yaml.Node, len(n.Content))
		for i, child := range n.Content {
			c, err := expand(child)
			if err != nil {
				return nil, err
			}
			out.Content[i] = c
		}
		return &out, nil
	}
	expanded, err := expand(n)
	if err != nil {
		return nil, err
	}
	return yaml.Marshal(expanded)
}
