package runner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/intentd/tools/cluster"
	"github.com/stretchr/testify/assert"
)

// What docker and crictl print for one image: their IDs differ, what is in
// them doesn't.
const (
	dockerInspect = `[{"Id":"sha256:a07a","Created":"2026-12-31T12:49:41.470750809Z",
	"Config":{"Env":["A=1"],"Entrypoint":["/f"],"WorkingDir":"/"},
	"RootFS":{"Type":"layers","Layers":["sha256:38ac"]}}]`
	crictlInspect = `{"info":{"chainID":"sha256:38ac","imageSpec":{"created":"2026-12-31T12:49:41.470750809Z",
	"config":{"Entrypoint":["/f"],"Env":["A=1"],"WorkingDir":"/"},
	"rootfs":{"type":"layers","diff_ids":["sha256:38ac"]}}},"status":{"id":"sha256:ce4c"}}`
)

// fakeRuntime is a PATH with a docker on it, never run.
func fakeRuntime(t *testing.T) string {
	dir := t.TempDir()
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "docker"), []byte("#!/bin/sh\n"), 0o755))
	return dir
}

func TestPending(t *testing.T) {
	// onNode is what crictl answers on each node; a node missing from it
	// doesn't have the image.
	var onNode map[string]string
	real := output
	output = func(_ context.Context, name string, args ...string) ([]byte, error) {
		switch {
		case name == "kind":
			return []byte("jig-control-plane\njig-worker\njig-external-load-balancer\n"), nil
		case args[0] == "exec":
			if out, ok := onNode[args[1]]; ok {
				return []byte(out), nil
			}
			return nil, errors.New("no such image")
		}
		return []byte(dockerInspect), nil
	}
	t.Cleanup(func() { output = real })
	t.Setenv("PATH", fakeRuntime(t))

	api := cluster.Services{{Image: "api:ci"}}
	both := func(out string) map[string]string {
		return map[string]string{"jig-control-plane": crictlInspect, "jig-worker": out}
	}
	for name, tc := range map[string]struct {
		nodes   map[string]string
		skipped bool
	}{
		"every node has it":     {both(crictlInspect), true},
		"no node has it":        {nil, false},
		"one node lacks it":     {map[string]string{"jig-control-plane": crictlInspect}, false},
		"other layers":          {both(strings.ReplaceAll(crictlInspect, "38ac", "beef")), false},
		"only the env differs":  {both(strings.Replace(crictlInspect, "A=1", "A=2", 1)), false},
		"built at another time": {both(strings.Replace(crictlInspect, "12:49", "12:50", 1)), false},
		"unreadable":            {both("not json"), false},
	} {
		onNode = tc.nodes
		load, skipped := pending(context.Background(), "jig", api)
		if tc.skipped {
			assert.Empty(t, load, name)
			assert.Equal(t, []string{"api:ci"}, skipped, name)
		} else {
			assert.Equal(t, api, load, name)
		}
	}

	onNode = both(crictlInspect)
	built := cluster.Services{{Image: "api:ci", Build: &cluster.Build{Context: "."}}}
	load, _ := pending(context.Background(), "jig", built)
	assert.Equal(t, built, load, "a build always runs")
}
