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
	// tool can detect the currently running release. The container is matched by
	// image repository rather than by name, so workload mappings stay robust
	// across Rancher versions.
	Workload WorkloadRef
	// Experimental marks components whose in-place image patching carries extra
	// risk (the Rancher server image and the cluster agent that tracks it).
	Experimental bool
	// Notes is a short human-readable caveat shown in --config / help output.
	Notes string
}

// WorkloadRef identifies the Kubernetes workload backing a component.
//
// Workload coordinates are best-effort for this proof of concept and reflect
// default Rancher install conventions; confirm them against your environment.
type WorkloadRef struct {
	Kind      string // deployment
	Namespace string
	Name      string
}

var registry = map[string]Component{
	// --- Components that publish between-release rebuild tags today ---
	"fleet": {
		Repository: "rancher/fleet",
		Workload: WorkloadRef{
			Kind:      "deployment",
			Namespace: "cattle-fleet-system",
			Name:      "fleet-controller",
		},
	},
	"fleet-agent": {
		Repository: "rancher/fleet-agent",
		Workload: WorkloadRef{
			Kind:      "deployment",
			Namespace: "cattle-fleet-local-system",
			Name:      "fleet-agent",
		},
	},
	"rancher": {
		Repository:   "rancher/rancher",
		Experimental: true,
		Notes:        "experimental: the Rancher server image is tightly coupled to its embedded charts and CRDs; only same major.minor patch images are offered and an extra confirmation is required",
		Workload: WorkloadRef{
			Kind:      "deployment",
			Namespace: "cattle-system",
			Name:      "rancher",
		},
	},
	"rancher-agent": {
		Repository:   "rancher/rancher-agent",
		Experimental: true,
		Notes:        "experimental: the cluster agent is version-locked to the Rancher server; patch only in lockstep with the rancher component",
		Workload: WorkloadRef{
			Kind:      "deployment",
			Namespace: "cattle-system",
			Name:      "cattle-cluster-agent",
		},
	},

	// --- Rancher-managed operators (plain semver releases today) ---
	// These are pre-wired so patch-level bumps work the moment a newer patch
	// release (or a future Prime hotfix rebuild) is published. See README.
	"rancher-webhook": {
		Repository: "rancher/rancher-webhook",
		Workload: WorkloadRef{
			Kind:      "deployment",
			Namespace: "cattle-system",
			Name:      "rancher-webhook",
		},
	},
	"rancher-turtles": {
		Repository: "rancher/turtles",
		Workload: WorkloadRef{
			Kind:      "deployment",
			Namespace: "rancher-turtles-system",
			Name:      "rancher-turtles-controller-manager",
		},
	},
	"backup-restore-operator": {
		Repository: "rancher/backup-restore-operator",
		Workload: WorkloadRef{
			Kind:      "deployment",
			Namespace: "cattle-resources-system",
			Name:      "rancher-backup",
		},
	},
	"cis-operator": {
		Repository: "rancher/cis-operator",
		Workload: WorkloadRef{
			Kind:      "deployment",
			Namespace: "cis-operator-system",
			Name:      "cis-operator",
		},
	},
	"aks-operator": {
		Repository: "rancher/aks-operator",
		Workload: WorkloadRef{
			Kind:      "deployment",
			Namespace: "cattle-system",
			Name:      "aks-config-operator",
		},
	},
	"eks-operator": {
		Repository: "rancher/eks-operator",
		Workload: WorkloadRef{
			Kind:      "deployment",
			Namespace: "cattle-system",
			Name:      "eks-config-operator",
		},
	},
	"gke-operator": {
		Repository: "rancher/gke-operator",
		Workload: WorkloadRef{
			Kind:      "deployment",
			Namespace: "cattle-system",
			Name:      "gke-config-operator",
		},
	},
	"rancher-csp-adapter": {
		Repository: "rancher/rancher-csp-adapter",
		Workload: WorkloadRef{
			Kind:      "deployment",
			Namespace: "cattle-csp-adapter-system",
			Name:      "rancher-csp-adapter",
		},
	},
	"prometheus-federator": {
		Repository: "rancher/prometheus-federator",
		Workload: WorkloadRef{
			Kind:      "deployment",
			Namespace: "cattle-monitoring-system",
			Name:      "prometheus-federator",
		},
	},
	"system-upgrade-controller": {
		Repository: "rancher/system-upgrade-controller",
		Workload: WorkloadRef{
			Kind:      "deployment",
			Namespace: "cattle-system",
			Name:      "system-upgrade-controller",
		},
	},
	"neuvector-controller": {
		Repository: "rancher/neuvector-controller",
		Workload: WorkloadRef{
			Kind:      "deployment",
			Namespace: "cattle-neuvector-system",
			Name:      "neuvector-controller-pod",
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
