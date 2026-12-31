package runner

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/intentd/tools/cluster"
)

// pending are the services still to load into a kind cluster: all but those
// loaded as they are that every node already holds, so a run on a cluster
// that has them, or a suite's next import, doesn't load them again. The
// cluster is asked each time. An image with a build is always built and
// loaded, and so is one that can't be compared.
func pending(ctx context.Context, clusterName string, services cluster.Services) (load cluster.Services, skipped []string) {
	var nodes []string
	for _, svc := range services {
		if svc.Build != nil {
			load = append(load, svc)
			continue
		}
		if nodes == nil {
			nodes = kindNodes(ctx, clusterName)
		}
		if !onNodes(ctx, nodes, svc.Image) {
			load = append(load, svc)
		} else if !slices.Contains(skipped, svc.Image) {
			skipped = append(skipped, svc.Image)
		}
	}
	return load, skipped
}

// onNodes reports whether every node has the local image under ref.
func onNodes(ctx context.Context, nodes []string, ref string) bool {
	if len(nodes) == 0 {
		return false
	}
	local, err := localImage(ctx, ref)
	if err != nil {
		return false
	}
	for _, node := range nodes {
		there, err := nodeImage(ctx, node, ref)
		if err != nil || !local.same(there) {
			return false
		}
	}
	return true
}

// image is what tells two copies of an image apart. Their IDs can't: with
// Docker's containerd image store the local ID is a manifest's digest, and a
// node's is the config's. So the layers and the config are compared.
type image struct {
	created time.Time
	layers  []string
	config  imageConfig
}

// imageConfig is the part of an image's config a container starts from, as
// both Docker and a node write it.
type imageConfig struct {
	User         string
	Env          []string
	Entrypoint   []string
	Cmd          []string
	WorkingDir   string
	Labels       map[string]string
	ExposedPorts map[string]struct{}
	Volumes      map[string]struct{}
	StopSignal   string
}

// same reports whether i and o are one image. An image without layers is
// never the same: there is too little to tell by.
func (i image) same(o image) bool {
	a, b := i.config, o.config
	return len(i.layers) > 0 && slices.Equal(i.layers, o.layers) && i.created.Equal(o.created) &&
		a.User == b.User && a.WorkingDir == b.WorkingDir && a.StopSignal == b.StopSignal &&
		slices.Equal(a.Env, b.Env) && slices.Equal(a.Entrypoint, b.Entrypoint) && slices.Equal(a.Cmd, b.Cmd) &&
		maps.Equal(a.Labels, b.Labels) && maps.Equal(a.ExposedPorts, b.ExposedPorts) && maps.Equal(a.Volumes, b.Volumes)
}

// runtimeName is the local container runtime, Docker before Podman as
// loading picks them.
func runtimeName() (string, error) {
	for _, name := range []string{"docker", "podman"} {
		if _, err := exec.LookPath(name); err == nil {
			return name, nil
		}
	}
	return "", errors.New("neither docker nor podman is in PATH")
}

// output runs a command and returns what it printed. A variable for tests.
var output = func(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).Output()
}

// kindNodes are the cluster's nodes that hold images, or none when they
// can't be listed.
func kindNodes(ctx context.Context, clusterName string) []string {
	out, err := output(ctx, "kind", "get", "nodes", "--name", clusterName)
	if err != nil {
		return nil
	}
	return slices.DeleteFunc(strings.Fields(string(out)), func(node string) bool {
		// The load balancer of several control planes runs no pods.
		return strings.HasSuffix(node, "-external-load-balancer")
	})
}

// localImage reads ref from the local runtime.
func localImage(ctx context.Context, ref string) (image, error) {
	runtime, err := runtimeName()
	if err != nil {
		return image{}, err
	}
	out, err := output(ctx, runtime, "image", "inspect", ref)
	if err != nil {
		return image{}, err
	}
	var found []struct {
		Created time.Time
		Config  imageConfig
		RootFS  struct{ Layers []string }
	}
	if err := json.Unmarshal(out, &found); err != nil || len(found) != 1 {
		return image{}, errors.New("unexpected output from image inspect")
	}
	return image{created: found[0].Created, layers: found[0].RootFS.Layers, config: found[0].Config}, nil
}

// nodeImage reads ref from a node's containerd.
func nodeImage(ctx context.Context, node, ref string) (image, error) {
	runtime, err := runtimeName()
	if err != nil {
		return image{}, err
	}
	out, err := output(ctx, runtime, "exec", node, "crictl", "inspecti", "-o", "json", ref)
	if err != nil {
		return image{}, err
	}
	var found struct {
		Info struct {
			ImageSpec struct {
				Created time.Time   `json:"created"`
				Config  imageConfig `json:"config"`
				RootFS  struct {
					DiffIDs []string `json:"diff_ids"`
				} `json:"rootfs"`
			} `json:"imageSpec"`
		} `json:"info"`
	}
	if err := json.Unmarshal(out, &found); err != nil {
		return image{}, err
	}
	spec := found.Info.ImageSpec
	return image{created: spec.Created, layers: spec.RootFS.DiffIDs, config: spec.Config}, nil
}
