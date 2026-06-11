// Package components defines the Rancher-managed workloads that rancher-patcher
// knows how to inspect and patch, and maps each to its Prime registry repository.
package components

import (
	"fmt"
	"sort"
	"strings"
)

// Component describes a single Rancher-managed image that can be patched with a
// CVE-reduced rebuild from the Prime registry between official Rancher releases.
type Component struct {
	// Name is the canonical CLI name (e.g. "fleet").
	Name string
	// Repository is the Prime registry repository path (e.g. "rancher/fleet").
	// rancher-patcher only ever pulls tags for this repository from the Prime
	// registry (registry.rancher.com); it is never resolved against docker.io.
	Repository string
	// Workload points at the Kubernetes workload that runs this image so the
	// tool can detect the currently running release.
	Workload WorkloadRef
	// Experimental marks components whose in-place image patching carries extra
	// risk (currently only the Rancher server image itself).
	Experimental bool
	// Notes is a short human-readable caveat shown in --config / help output.
	Notes string
}

// WorkloadRef identifies the Kubernetes workload backing a component.
type WorkloadRef struct {
	Kind      string // deployment
	Namespace string
	Name      string
	Container string
}

var registry = map[string]Component{
	"fleet": {
		Repository: "rancher/fleet",
		Workload: WorkloadRef{
			Kind:      "deployment",
			Namespace: "cattle-fleet-system",
			Name:      "fleet-controller",
			Container: "fleet-controller",
		},
	},
	"fleet-agent": {
		Repository: "rancher/fleet-agent",
		Workload: WorkloadRef{
			Kind:      "deployment",
			Namespace: "cattle-fleet-local-system",
			Name:      "fleet-agent",
			Container: "fleet-agent",
		},
	},
	"rancher-turtles": {
		Repository: "rancher/turtles",
		Workload: WorkloadRef{
			Kind:      "deployment",
			Namespace: "rancher-turtles-system",
			Name:      "rancher-turtles-controller-manager",
			Container: "manager",
		},
	},
	"rancher": {
		Repository:   "rancher/rancher",
		Experimental: true,
		Notes:        "experimental: the Rancher server image is tightly coupled to its embedded charts and CRDs; only same-version Prime rebuilds are offered and an extra confirmation is required",
		Workload: WorkloadRef{
			Kind:      "deployment",
			Namespace: "cattle-system",
			Name:      "rancher",
			Container: "rancher",
		},
	},
}

// Resolve returns the Component for the given CLI name.
func Resolve(name string) (Component, error) {
	canonical, found := canonicalName(name)
	component, ok := registry[canonical]
	if !found || !ok {
		return Component{}, fmt.Errorf("unsupported component %q (supported: %s)", name, strings.Join(Supported(), ", "))
	}

	component.Name = canonical
	return component, nil
}

// Supported returns the sorted list of canonical component names.
func Supported() []string {
	items := make([]string, 0, len(registry))
	for name := range registry {
		items = append(items, name)
	}
	sort.Strings(items)
	return items
}

// CLIName normalises a user-provided component name to its canonical form when
// recognised, otherwise returns the trimmed input unchanged.
func CLIName(name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return ""
	}
	if canonical, found := canonicalName(trimmed); found {
		return canonical
	}
	return trimmed
}

// SameComponent reports whether two names refer to the same component.
func SameComponent(a, b string) bool {
	return strings.EqualFold(CLIName(a), CLIName(b))
}

func canonicalName(name string) (string, bool) {
	normalized := strings.ToLower(strings.TrimSpace(name))
	if normalized == "" {
		return "", false
	}
	if _, found := registry[normalized]; found {
		return normalized, true
	}
	return normalized, false
}
