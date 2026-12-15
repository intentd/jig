package runner

import (
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/intentd/tools/resolver"
	"github.com/intentd/tools/resolver/env"
	"github.com/intentd/tools/structured"
)

// valuesResolver is the resolver a helm install's values are evaluated
// with: the one checks use, with vars as env.
func (r *runner) valuesResolver(vars env.Resolver) *resolver.Resolver {
	res := resolver.NewWithFunctions(r.o.Functions, r.spec.Functions.Functions()...)
	for _, k := range slices.Sorted(maps.Keys(r.templateData)) {
		res = res.With(k, r.templateData[k])
	}
	return res.WithEnv(vars.Map())
}

// resolveValues returns values with each string that is a template or a
// CEL expression evaluated by res: a template gives its text, CEL its
// typed value. Other values are kept as written. An error names the value's
// path.
func resolveValues(res *resolver.Resolver, values map[string]any) (map[string]any, error) {
	if len(values) == 0 {
		return values, nil
	}
	out, err := resolveValue(res, "", values)
	if err != nil {
		return nil, err
	}
	return out.(map[string]any), nil
}

func resolveValue(res *resolver.Resolver, path string, v any) (any, error) {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for _, k := range slices.Sorted(maps.Keys(t)) {
			p := k
			if path != "" {
				p = path + "." + k
			}
			r, err := resolveValue(res, p, t[k])
			if err != nil {
				return nil, err
			}
			out[k] = r
		}
		return out, nil
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			r, err := resolveValue(res, path+"["+strconv.Itoa(i)+"]", e)
			if err != nil {
				return nil, err
			}
			out[i] = r
		}
		return out, nil
	case string:
		if !structured.IsExpression(t) {
			return t, nil
		}
		r, err := res.Value(t)
		if err != nil {
			return nil, fmt.Errorf("values.%s: %w", path, err)
		}
		return r, nil
	}
	return v, nil
}
