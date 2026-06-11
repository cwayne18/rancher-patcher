package cmd

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/cwayne18/rancher-patcher/internal/components"
	"github.com/cwayne18/rancher-patcher/internal/kube"
	"github.com/cwayne18/rancher-patcher/internal/registry"
	cli "github.com/urfave/cli/v2"
)

type patchOptions struct {
	DryRun      bool
	AutoApprove bool
}

// maxTagsFetch bounds how many tags we pull from the registry. Repositories
// have well under this many tags; fetching them all (rather than truncating)
// ensures the newest releases are never hidden behind lexically-earlier
// signature/arch tags.
const maxTagsFetch = 6000

// runningRelease describes the component image currently deployed in-cluster.
type runningRelease struct {
	Image string // full reference
	Tag   string // e.g. v0.13.4-hotfix-05d1.7
	Base  string // e.g. v0.13.4
}

// resolveRunning detects the running image for a component via kubectl.
func resolveRunning(c components.Component) (runningRelease, error) {
	if !kube.Available() {
		return runningRelease{}, kube.ErrUnavailable
	}
	image, err := kube.RunningImage(c.Workload.Namespace, c.Workload.Name, c.Workload.Container)
	if err != nil {
		return runningRelease{}, err
	}
	_, tag := kube.SplitImage(image)
	base, ok := registry.NormalizeBaseTag(tag)
	if !ok {
		return runningRelease{}, fmt.Errorf("running image tag %q is not a recognised Rancher version", tag)
	}
	return runningRelease{Image: image, Tag: tag, Base: base}, nil
}

// pullReference builds a Prime registry pull reference for a repo+tag.
func pullReference(client *registry.Client, repo, tag string) string {
	host := strings.TrimPrefix(strings.TrimPrefix(client.BaseURL(), "https://"), "http://")
	return fmt.Sprintf("%s/%s:%s", host, repo, tag)
}

// -------------------- image-list --------------------

func runImageList(c components.Component) error {
	client, err := registry.NewClient()
	if err != nil {
		return cli.Exit(err.Error(), 1)
	}

	parsed, err := client.ListParsedTags(c.Repository, maxTagsFetch)
	if err != nil {
		return cli.Exit(fmt.Sprintf("failed to list tags for %s: %v", c.Repository, err), 1)
	}

	fmt.Printf("Component:  %s\n", c.Name)
	fmt.Printf("Repository: %s/%s (Prime registry)\n", strings.TrimPrefix(strings.TrimPrefix(client.BaseURL(), "https://"), "http://"), c.Repository)
	if c.Experimental {
		fmt.Printf("Note:       %s\n", c.Notes)
	}
	fmt.Println()

	releases := filterReleases(parsed)
	sortReleasesDesc(releases)

	running, runErr := resolveRunning(c)
	clusterKnown := runErr == nil
	if !clusterKnown {
		fmt.Printf("Running release: unknown (%v)\n\n", runErr)
	} else {
		fmt.Printf("Running release: %s (base %s)\n\n", running.Tag, running.Base)
	}

	fmt.Println("Latest GA releases (newest first):")
	for i, r := range releases {
		if i >= 10 {
			fmt.Printf("  ... and %d older releases\n", len(releases)-10)
			break
		}
		marker := ""
		if clusterKnown && r.Base == running.Base {
			marker = "  <-- running release"
		}
		fmt.Printf("  %s%s\n", r.Base, marker)
	}
	fmt.Println()

	// Determine which base we expand patch rebuilds for.
	expandBase := ""
	if clusterKnown {
		expandBase = running.Base
	} else if len(releases) > 0 {
		expandBase = releases[0].Base
	}
	if expandBase == "" {
		return nil
	}

	family := familyFor(parsed, expandBase)
	if len(family) == 0 {
		fmt.Printf("No patch rebuilds published for %s yet.\n", expandBase)
		return nil
	}

	var window *patchWindow
	if clusterKnown {
		zeroDay, err := client.ResolveCreated(c.Repository, expandBase)
		if err == nil {
			w := newPatchWindow(zeroDay)
			window = &w
		} else {
			fmt.Printf("(could not resolve build date of %s to evaluate the patch window: %v)\n", expandBase, err)
		}
	}

	fmt.Printf("Patch rebuilds for %s (from the Prime registry):\n", expandBase)
	fmt.Printf("  %-34s %-9s %-12s %s\n", "TAG", "KIND", "BUILT", "STATUS")
	for _, p := range family {
		built := ""
		status := "available"
		created, err := client.ResolveCreated(c.Repository, p.Raw)
		if err == nil {
			built = created.Format("2006-01-02")
			if window != nil {
				if window.includes(created) {
					status = "eligible (within 45d window)"
				} else {
					status = "blocked (outside 45d window; upgrade Rancher)"
				}
			} else {
				status = "window needs cluster access"
			}
		} else {
			built = "?"
		}
		inUse := ""
		if clusterKnown && p.Raw == running.Tag {
			inUse = "  <-- in use"
		}
		fmt.Printf("  %-34s %-9s %-12s %s%s\n", p.Raw, kindLabel(p.Kind), built, status, inUse)
	}
	return nil
}

// -------------------- image-patch --------------------

func runImagePatch(c components.Component, opts patchOptions) error {
	client, err := registry.NewClient()
	if err != nil {
		return cli.Exit(err.Error(), 1)
	}

	running, err := resolveRunning(c)
	if err != nil {
		return cli.Exit(fmt.Sprintf("image-patch requires cluster access: %v", err), 1)
	}

	parsed, err := client.ListParsedTags(c.Repository, maxTagsFetch)
	if err != nil {
		return cli.Exit(fmt.Sprintf("failed to list tags for %s: %v", c.Repository, err), 1)
	}

	// Anchor the window on the GA release build date.
	zeroDay, err := client.ResolveCreated(c.Repository, running.Base)
	if err != nil {
		return cli.Exit(fmt.Sprintf("failed to resolve build date of running release %s: %v", running.Base, err), 1)
	}
	window := newPatchWindow(zeroDay)

	runningCreated, err := client.ResolveCreated(c.Repository, running.Tag)
	if err != nil {
		return cli.Exit(fmt.Sprintf("failed to resolve build date of running image %s: %v", running.Tag, err), 1)
	}

	// Candidate rebuilds: same GA base, newer than the running image.
	family := familyFor(parsed, running.Base)
	type candidate struct {
		tag     registry.ParsedTag
		created time.Time
	}
	var eligible []candidate
	var blockedOutsideWindow []string
	for _, p := range family {
		if p.Raw == running.Tag {
			continue
		}
		created, err := client.ResolveCreated(c.Repository, p.Raw)
		if err != nil {
			continue
		}
		if !created.After(runningCreated) {
			continue // not newer than what is running
		}
		if !window.includes(created) {
			blockedOutsideWindow = append(blockedOutsideWindow, p.Raw)
			continue
		}
		eligible = append(eligible, candidate{tag: p, created: created})
	}

	// Inform about newer GA releases that require a full Rancher upgrade.
	if newer := newerReleaseThan(parsed, running.Base); newer != "" {
		fmt.Printf("Note: a newer Rancher release (%s) is available; moving to it is a full upgrade, not a patch.\n\n", newer)
	}

	if len(eligible) == 0 {
		if len(blockedOutsideWindow) > 0 {
			return cli.Exit(fmt.Sprintf(
				"no eligible patch: %d newer rebuild(s) exist for %s but are outside the %d-day window (%s). Upgrade Rancher to the next release.",
				len(blockedOutsideWindow), running.Base, patchWindowDays, strings.Join(blockedOutsideWindow, ", ")), 1)
		}
		fmt.Printf("%s is already running the newest eligible image for release %s. Nothing to patch.\n", c.Name, running.Base)
		return nil
	}

	// Newest eligible rebuild wins.
	sort.Slice(eligible, func(i, j int) bool { return eligible[i].created.After(eligible[j].created) })
	target := eligible[0]
	targetRef := pullReference(client, c.Repository, target.tag.Raw)

	fmt.Printf("Component:        %s\n", c.Name)
	fmt.Printf("Running image:    %s\n", running.Image)
	fmt.Printf("Target image:     %s\n", targetRef)
	fmt.Printf("Target built:     %s\n", target.created.Format("2006-01-02"))
	fmt.Printf("Window deadline:  %s (zero-day %s + %dd)\n", window.Deadline.Format("2006-01-02"), window.ZeroDay.Format("2006-01-02"), patchWindowDays)
	fmt.Println()

	if c.Experimental {
		fmt.Printf("WARNING: %q is experimental. %s\n", c.Name, c.Notes)
		if !confirm("Proceed with patching the Rancher server image?", opts.AutoApprove) {
			return cli.Exit("aborted", 1)
		}
	}

	patchCmd := fmt.Sprintf("kubectl set image deployment/%s %s=%s -n %s",
		c.Workload.Name, c.Workload.Container, targetRef, c.Workload.Namespace)

	if opts.DryRun {
		fmt.Println("--dry-run: would apply the following change:")
		fmt.Printf("  %s\n", patchCmd)
		return nil
	}

	if !confirm(fmt.Sprintf("Apply patch to %s/%s?", c.Workload.Namespace, c.Workload.Name), opts.AutoApprove) {
		return cli.Exit("aborted", 1)
	}

	if err := kube.SetImage(c.Workload.Namespace, c.Workload.Name, c.Workload.Container, targetRef); err != nil {
		return cli.Exit(fmt.Sprintf("failed to apply patch: %v", err), 1)
	}
	fmt.Printf("Patched %s to %s\n", c.Name, targetRef)
	return nil
}

// -------------------- image-reconcile --------------------

func runReconcile(c components.Component, opts patchOptions) error {
	client, err := registry.NewClient()
	if err != nil {
		return cli.Exit(err.Error(), 1)
	}

	running, err := resolveRunning(c)
	if err != nil {
		return cli.Exit(fmt.Sprintf("image-reconcile requires cluster access: %v", err), 1)
	}

	if running.Tag == running.Base {
		fmt.Printf("%s is already on the GA release image %s. Nothing to reconcile.\n", c.Name, running.Base)
		return nil
	}

	targetRef := pullReference(client, c.Repository, running.Base)
	patchCmd := fmt.Sprintf("kubectl set image deployment/%s %s=%s -n %s",
		c.Workload.Name, c.Workload.Container, targetRef, c.Workload.Namespace)

	fmt.Printf("Reverting %s from %s back to GA release %s\n", c.Name, running.Tag, running.Base)
	if opts.DryRun {
		fmt.Println("--dry-run: would apply the following change:")
		fmt.Printf("  %s\n", patchCmd)
		return nil
	}
	if !confirm(fmt.Sprintf("Revert %s/%s to %s?", c.Workload.Namespace, c.Workload.Name, running.Base), opts.AutoApprove) {
		return cli.Exit("aborted", 1)
	}
	if err := kube.SetImage(c.Workload.Namespace, c.Workload.Name, c.Workload.Container, targetRef); err != nil {
		return cli.Exit(fmt.Sprintf("failed to reconcile: %v", err), 1)
	}
	fmt.Printf("Reconciled %s to %s\n", c.Name, targetRef)
	return nil
}

// -------------------- image-cve --------------------

func runImageCVE(c components.Component) error {
	if !kube.Available() {
		return cli.Exit("image-cve requires cluster access to detect the running image", 1)
	}
	running, err := resolveRunning(c)
	if err != nil {
		return cli.Exit(err.Error(), 1)
	}
	if !trivyAvailable() {
		return cli.Exit("image-cve (PoC) requires a local 'trivy' binary on PATH; install trivy or scan "+running.Image+" manually", 1)
	}
	fmt.Printf("Scanning %s for CVEs with local trivy...\n\n", running.Image)
	return runTrivy(running.Image)
}

// -------------------- helpers --------------------

func filterReleases(parsed []registry.ParsedTag) []registry.ParsedTag {
	out := make([]registry.ParsedTag, 0)
	seen := map[string]struct{}{}
	for _, p := range parsed {
		if p.Kind != registry.KindRelease {
			continue
		}
		if _, dup := seen[p.Base]; dup {
			continue
		}
		seen[p.Base] = struct{}{}
		out = append(out, p)
	}
	return out
}

func familyFor(parsed []registry.ParsedTag, base string) []registry.ParsedTag {
	out := make([]registry.ParsedTag, 0)
	for _, p := range parsed {
		if p.Base != base {
			continue
		}
		if !p.IsPatchCandidate() {
			continue
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Raw < out[j].Raw })
	return out
}

func sortReleasesDesc(releases []registry.ParsedTag) {
	sort.Slice(releases, func(i, j int) bool {
		return compareSemver(releases[i], releases[j]) > 0
	})
}

func compareSemver(a, b registry.ParsedTag) int {
	switch {
	case a.Major != b.Major:
		return a.Major - b.Major
	case a.Minor != b.Minor:
		return a.Minor - b.Minor
	default:
		return a.Patch - b.Patch
	}
}

// newerReleaseThan returns the highest GA release strictly newer than base, or "".
func newerReleaseThan(parsed []registry.ParsedTag, base string) string {
	current, ok := registry.ParseTag(base)
	if !ok {
		return ""
	}
	best := ""
	var bestParsed registry.ParsedTag
	for _, p := range parsed {
		if p.Kind != registry.KindRelease {
			continue
		}
		if compareSemver(p, current) <= 0 {
			continue
		}
		if best == "" || compareSemver(p, bestParsed) > 0 {
			best = p.Base
			bestParsed = p
		}
	}
	return best
}

func kindLabel(k registry.TagKind) string {
	switch k {
	case registry.KindRelease:
		return "release"
	case registry.KindHotfix:
		return "hotfix"
	case registry.KindSecurity:
		return "security"
	case registry.KindPreRelease:
		return "prerelease"
	case registry.KindArchVariant:
		return "arch"
	default:
		return "unknown"
	}
}
