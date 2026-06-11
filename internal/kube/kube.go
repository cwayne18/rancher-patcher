// Package kube provides the minimal cluster interactions rancher-patcher needs.
//
// For this proof of concept it shells out to kubectl rather than embedding
// client-go (which the production rke2-patcher uses). This keeps the PoC small
// and dependency-light while still demonstrating the end-to-end flow. All
// functions degrade gracefully when kubectl or a cluster are unavailable so the
// registry-only commands (image-list against the Prime registry) still work.
package kube

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// ErrUnavailable is returned when kubectl or cluster access is not available.
var ErrUnavailable = errors.New("kubectl/cluster access is unavailable")

// Available reports whether a kubectl binary is on PATH.
func Available() bool {
	_, err := exec.LookPath("kubectl")
	return err == nil
}

func run(args ...string) (string, error) {
	if !Available() {
		return "", ErrUnavailable
	}
	cmd := exec.Command("kubectl", args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("kubectl %s: %s", strings.Join(args, " "), msg)
	}
	return stdout.String(), nil
}

// ServerVersion returns the cluster's gitVersion, or an error if unavailable.
func ServerVersion() (string, error) {
	out, err := run("version", "-o", "json")
	if err != nil {
		return "", err
	}
	var payload struct {
		ServerVersion struct {
			GitVersion string `json:"gitVersion"`
		} `json:"serverVersion"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		return "", err
	}
	v := strings.TrimSpace(payload.ServerVersion.GitVersion)
	if v == "" {
		return "", fmt.Errorf("cluster did not report a server version")
	}
	return v, nil
}

// Container is a workload container's name and image.
type Container struct {
	Name  string
	Image string
}

// DeploymentContainers returns the containers (and init containers) of a
// deployment's pod template.
func DeploymentContainers(namespace, deployment string) ([]Container, error) {
	out, err := run("get", "deployment", deployment, "-n", namespace, "-o", "json")
	if err != nil {
		return nil, err
	}
	var payload struct {
		Spec struct {
			Template struct {
				Spec struct {
					Containers     []Container `json:"containers"`
					InitContainers []Container `json:"initContainers"`
				} `json:"spec"`
			} `json:"template"`
		} `json:"spec"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		return nil, err
	}
	all := append([]Container{}, payload.Spec.Template.Spec.Containers...)
	all = append(all, payload.Spec.Template.Spec.InitContainers...)
	if len(all) == 0 {
		return nil, fmt.Errorf("deployment %s/%s has no containers", namespace, deployment)
	}
	return all, nil
}

// FindContainerByRepo returns the container whose image repository path matches
// repoPath (e.g. "rancher/fleet"), ignoring registry host and tag. This keeps
// the tool robust to container-name differences across Rancher versions.
func FindContainerByRepo(namespace, deployment, repoPath string) (Container, error) {
	containers, err := DeploymentContainers(namespace, deployment)
	if err != nil {
		return Container{}, err
	}
	for _, c := range containers {
		repo, _ := SplitImage(c.Image)
		if RepositoryPath(repo) == repoPath {
			return c, nil
		}
	}
	names := make([]string, 0, len(containers))
	for _, c := range containers {
		names = append(names, fmt.Sprintf("%s=%s", c.Name, c.Image))
	}
	return Container{}, fmt.Errorf("no container in %s/%s uses repository %q (found: %s)",
		namespace, deployment, repoPath, strings.Join(names, ", "))
}

// SetImage updates the workload container image in place.
func SetImage(namespace, deployment, container, image string) error {
	_, err := run("set", "image",
		fmt.Sprintf("deployment/%s", deployment),
		fmt.Sprintf("%s=%s", container, image),
		"-n", namespace,
	)
	return err
}

// SplitImage splits a reference like "registry.rancher.com/rancher/fleet:v0.13.4"
// into ("registry.rancher.com/rancher/fleet", "v0.13.4"). A missing tag yields
// an empty tag string.
func SplitImage(image string) (repo string, tag string) {
	ref := strings.TrimSpace(image)
	if ref == "" {
		return "", ""
	}
	// Ignore digests for tag purposes.
	if at := strings.Index(ref, "@"); at >= 0 {
		ref = ref[:at]
	}
	slash := strings.LastIndex(ref, "/")
	colon := strings.LastIndex(ref, ":")
	if colon > slash {
		return ref[:colon], ref[colon+1:]
	}
	return ref, ""
}

// RepositoryPath strips the registry host from an image repo, returning the
// "<namespace>/<repo>" path, e.g.
// "registry.rancher.com/rancher/fleet" -> "rancher/fleet".
func RepositoryPath(repo string) string {
	trimmed := strings.Trim(strings.TrimSpace(repo), "/")
	parts := strings.Split(trimmed, "/")
	if len(parts) <= 2 {
		return trimmed
	}
	// If the first segment looks like a host (contains a dot or port), drop it.
	if strings.ContainsAny(parts[0], ".:") {
		return strings.Join(parts[1:], "/")
	}
	return trimmed
}
