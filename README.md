# rancher-patcher (proof of concept)

`rancher-patcher` is a small CLI that pulls **CVE-reduced rebuilds** of
Rancher-managed component images **in between official Rancher releases**, using
only the **Rancher Prime registry** (`registry.rancher.com`).

It is a proof of concept modeled on [`rancher/rke2-patcher`][rke2-patcher], which
does the same thing for RKE2 component images. Where `rke2-patcher` patches RKE2
`HelmChartConfig` objects, `rancher-patcher` targets the Deployments that Rancher
manages (Fleet, Fleet agent, Rancher Turtles, and — experimentally — the Rancher
server itself).

> **Status:** proof of concept. It demonstrates the discovery + 45-day-window +
> Prime-registry-only model. The cluster interaction shells out to `kubectl`
> rather than embedding `client-go`; a production version would mirror
> `rke2-patcher` and use the Kubernetes API directly.

## Why Prime only

The between-release CVE rebuilds are published **only** to the Prime registry
(`registry.rancher.com`) as `…-hotfix-*` and `…-security*` tags. The public
Docker Hub mirrors (`docker.io`) only carry the full GA releases. Because of
this, `rancher-patcher` **refuses to operate against Docker Hub** and defaults to
the Prime registry. The tool authenticates by following whatever Bearer token
realm the Prime registry advertises in its `WWW-Authenticate` header (the same
challenge flow `rke2-patcher` uses); nothing about the auth server is hardcoded.

## The 45-day patch window

Just like `rke2-patcher`, `rancher-patcher` enforces a **45-day window** so that
users still consume full releases when they are available:

- The window's **zero-day** is the **build date of the GA release you are
  running** (resolved from the image's config `created` timestamp on the Prime
  registry — the analogue of RKE2's build-date-in-tag).
- A between-release rebuild (`hotfix`/`security`) is **eligible** only if it was
  built **within 45 days** of that zero-day.
- After 45 days, patching is **refused** and you are told to upgrade Rancher to
  the next release.
- `rancher-patcher` never crosses a GA version (e.g. `v0.13.4` → `v0.13.6`); that
  is a full Rancher upgrade, not a patch.

## Build

```bash
CGO_ENABLED=0 go build -o rancher-patcher .
# or
make build
```

## Commands

```bash
rancher-patcher --version
rancher-patcher --config
rancher-patcher image-list <component>
rancher-patcher image-cve <component>
rancher-patcher image-patch <component> [--dry-run] [--yes|-y]
rancher-patcher image-reconcile <component> [--dry-run] [--yes|-y]
```

- `--version` prints the CLI version and, if `kubectl` and a cluster are
  reachable, the cluster `gitVersion`. It still succeeds when no cluster is
  available.
- `--config` prints effective configuration (registry, patch window, supported
  components, etc.).

Flags may appear before or after the component (e.g. both
`image-patch --dry-run fleet` and `image-patch fleet --dry-run` work).

### `image-list`

Lists Prime registry tags for the component, grouped by GA release (newest
first), and — for the running release (or the newest release when no cluster is
reachable) — shows each patch rebuild with its build date and patch-window
status.

```bash
rancher-patcher image-list fleet
```

### `image-cve`

Detects the running image in-cluster and scans it with a local `trivy` binary
(PoC local mode). Requires cluster access and `trivy` on `PATH`.

```bash
rancher-patcher image-cve fleet
```

### `image-patch`

Detects the running image, then patches the component Deployment to the **newest
eligible** Prime rebuild of the **same GA release**, within the 45-day window.

```bash
rancher-patcher image-patch fleet --dry-run   # preview the change
rancher-patcher image-patch fleet             # apply (prompts for confirmation)
rancher-patcher image-patch fleet --yes       # apply non-interactively (CI)
```

It refuses to patch when:

- the running image is already the newest eligible rebuild,
- the only newer rebuilds are outside the 45-day window (you are told to upgrade
  Rancher), or
- the target would cross to a newer GA version.

### `image-reconcile`

Reverts a component back to its GA release image (undoing a previous patch).

```bash
rancher-patcher image-reconcile fleet --dry-run
rancher-patcher image-reconcile fleet
```

## Supported components

| Component         | Prime repository        | Workload (namespace / deployment)                          |
|-------------------|-------------------------|------------------------------------------------------------|
| `fleet`           | `rancher/fleet`         | `cattle-fleet-system` / `fleet-controller`                 |
| `fleet-agent`     | `rancher/fleet-agent`   | `cattle-fleet-local-system` / `fleet-agent`                |
| `rancher-turtles` | `rancher/turtles`       | `rancher-turtles-system` / `rancher-turtles-controller-manager` |
| `rancher`         | `rancher/rancher`       | `cattle-system` / `rancher` — **experimental**             |

### A note on `rancher/rancher` ("if possible")

Patching the **Rancher server image itself** is supported but marked
**experimental**. The Rancher server image is tightly coupled to its embedded
Helm charts and CRDs, so swapping it in place is riskier than patching a leaf
component like Fleet. `rancher-patcher` therefore:

- only offers **same-GA-version** Prime rebuilds for `rancher`, and
- requires an extra explicit confirmation before applying.

For production use, Rancher server patches should still go through Rancher's
normal upgrade tooling; this PoC demonstrates the mechanism, not a supported
upgrade path.

## Configuration

| Environment variable        | Default                | Description                                                        |
|-----------------------------|------------------------|--------------------------------------------------------------------|
| `RANCHER_PATCHER_REGISTRY`  | `registry.rancher.com` | Prime registry host. Docker Hub hosts are rejected.                |

The 45-day patch window is built in, matching `rke2-patcher` conventions.

## Requirements

- For `image-list`: network access to the Prime registry. No cluster required
  (it will report the running release as unknown).
- For `image-cve`, `image-patch`, `image-reconcile`: `kubectl` configured against
  the target cluster.
- For `image-cve`: a local `trivy` binary (PoC local scan mode).

## Layout

```
internal/
  cmd/         CLI wiring, 45-day window, command orchestration
  components/  supported component → Prime repository + workload mapping
  registry/    Prime registry client (Bearer challenge, tag listing, build-date resolution, semver parsing)
  kube/        minimal kubectl shell-out wrapper
```

[rke2-patcher]: https://github.com/rancher/rke2-patcher
