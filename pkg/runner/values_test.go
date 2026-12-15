package runner

import (
	"testing"

	"github.com/intentd/tools/resolver"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveValues(t *testing.T) {
	res := resolver.NewWithFunctions(nil).WithEnv(map[string]string{"IMAGE": "ghcr.io/acme/web:1.2"})
	got, err := resolveValues(res, map[string]any{
		"image": map[string]any{
			"repository": `{{ imageRegistry .env.IMAGE }}/{{ imageRepository .env.IMAGE }}`,
			"tag":        `${ imageTag(env.IMAGE) }`,
		},
		"replicas": `${ 1 + 1 }`,
		"args":     []any{"--port", `{{ "8080" }}`},
		"plain":    "as written",
		"count":    3,
	})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{
		"image":    map[string]any{"repository": "ghcr.io/acme/web", "tag": "1.2"},
		"replicas": int64(2),
		"args":     []any{"--port", "8080"},
		"plain":    "as written",
		"count":    3,
	}, got)
}

func TestResolveValues_ErrorNamesThePath(t *testing.T) {
	_, err := resolveValues(resolver.NewWithFunctions(nil), map[string]any{
		"gateway": map[string]any{"args": []any{"ok", "{{ nope }}"}},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "values.gateway.args[1]")
}
