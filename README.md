# rancher-patcher (proof of concept)

`rancher-patcher` is a small CLI that pulls **CVE-reduced rebuilds** of
Rancher-managed component images **in between official Rancher releases**, using
only the **Rancher Prime registry** (`registry.rancher.com`).

It is a proof of concept modeled on [`rancher/rke2-patcher`][rke2-patcher], which
does the same thing for RKE2 component images. Where `rke2-patcher` patches RKE2
`HelmChartConfig` objects, `rancher-patcher` targets the Deployments that Rancher
manages (Fleet, the Rancher operators, Rancher Turtles, and — experimentally —
the Rancher server and cluster agent).

> **Status:** proof of concept. It demonstrates the discovery + 45-day-window +
> Prime-registry-only model. The cluster interaction shells out to `kubectl`
> rather than embedding `client-go`; a production version would mirror
> `rke2-patcher` and use the Kubernetes API directly.

## Two kinds of between-release update

Rancher publishes two flavours of CVE-reduced image to the Prime registry that
this tool can move you onto **without** doing a full Rancher upgrade:

1. **In-place rebuilds** — `…-hotfix-*` / `…-security*` tags that rebuild the
   *same* GA version with patched base layers. Today only `rancher`,
   `rancher-agent`, `fleet`, and `fleet-agent` ship these.
2. **Patch-level version bumps** — a newer `vX.Y.Z` on the **same `X.Y` line**
   (e.g. `v10.0.2` → `v10.0.4`). This is what makes the operators (which only
   ship plain semver) useful: a patch release usually carries CVE fixes with no
   breaking API change.

`rancher-patcher` will move you to the newest eligible image on your **current
`major.minor` line** — whether that is a rebuild or a higher patch — but it will
**never** cross to a different **minor or major** version. Crossing a minor/major
is a full Rancher release upgrade and is left to Rancher's normal tooling.

## Why Prime only

The between-release CVE rebuilds (`…-hotfix-*` / `…-security*`) are published
**only** to the Prime registry (`registry.rancher.com`). The public Docker Hub
mirrors (`docker.io`) only carry the full GA releases on their original build
dates. Because of this, `rancher-patcher` **refuses to operate against Docker
Hub** and defaults to the Prime registry. The tool authenticates by following
whatever Bearer token realm the Prime registry advertises in its
`WWW-Authenticate` header (the same challenge flow `rke2-patcher` uses); nothing
about the auth server is hardcoded.

## The 45-day patch window

Just like `rke2-patcher`, `rancher-patcher` enforces a **45-day window** so that
users still consume full releases when they are available:

- The window's **zero-day** is the **build date of the GA release you are
  running** (resolved from the image's config `created` timestamp on the Prime
  registry — the analogue of RKE2's build-date-in-tag).
- A newer image on the same `major.minor` line (rebuild **or** patch bump) is
  **eligible** only if it was built **within 45 days** of that zero-day.
- After 45 days, patching is **refused** and you are told to upgrade Rancher to
  the next release.
- `rancher-patcher` will bump the **patch** level within a minor line
  (e.g. `v0.13.4` → `v0.13.6`) but **never** crosses a **minor or major**
  version (e.g. `v0.13.x` → `v0.14.0`); that is a full Rancher upgrade, not a
  patch.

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
first), and — for the running `major.minor` line (or the newest line when no
cluster is reachable) — shows each patch candidate (higher patch releases plus
`hotfix`/`security` rebuilds) with its build date and patch-window status.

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
eligible** Prime image on the **same `major.minor` line** — a higher patch
release or a `hotfix`/`security` rebuild — within the 45-day window. The target
container is matched by **image repository** (not container name), so it works
across Rancher versions even when container names differ.

```bash
rancher-patcher image-patch fleet --dry-run   # preview the change
rancher-patcher image-patch fleet             # apply (prompts for confirmation)
rancher-patcher image-patch fleet --yes       # apply non-interactively (CI)
```

It refuses to patch when:

- the running image is already the newest eligible image on its line,
- the only newer images are outside the 45-day window (you are told to upgrade
  Rancher), or
- the target would cross to a newer **minor or major** version (it instead tells
  you a full upgrade is available).

### `image-reconcile`

Reverts a component back to its GA release image (undoing a previous patch).

```bash
rancher-patcher image-reconcile fleet --dry-run
rancher-patcher image-reconcile fleet
```

## Supported components

The container to patch is matched by **Prime image repository**, so the
namespace/deployment coordinates below are the default Rancher install
conventions — confirm them against your environment.

### Ship in-place rebuilds today (`hotfix`/`security`)

| Component       | Prime repository       | Workload (namespace / deployment)             |
|-----------------|------------------------|-----------------------------------------------|
| `fleet`         | `rancher/fleet`        | `cattle-fleet-system` / `fleet-controller`    |
| `fleet-agent`   | `rancher/fleet-agent`  | `cattle-fleet-local-system` / `fleet-agent`   |
| `rancher`       | `rancher/rancher`      | `cattle-system` / `rancher` — **experimental**|
| `rancher-agent` | `rancher/rancher-agent`| `cattle-system` / `cattle-cluster-agent` — **experimental** |

> In Rancher 2.11+, `gitjob` is folded into the `fleet` image, so patching
> `fleet` covers it.

### Patch-bump candidates (plain semver releases, pre-wired)

These only ship full GA semver today, so `rancher-patcher` helps by moving them
to a higher **patch** on the same minor line (within the window). They are
already wired up so they also benefit the moment Rancher starts publishing Prime
rebuilds for them.

| Component                   | Prime repository                   | Workload (namespace / deployment)                          |
|-----------------------------|------------------------------------|------------------------------------------------------------|
| `rancher-turtles`           | `rancher/turtles`                  | `rancher-turtles-system` / `rancher-turtles-controller-manager` |
| `rancher-webhook`           | `rancher/rancher-webhook`          | `cattle-system` / `rancher-webhook`                        |
| `backup-restore-operator`   | `rancher/backup-restore-operator`  | `cattle-resources-system` / `rancher-backup`               |
| `cis-operator`              | `rancher/cis-operator`             | `cis-operator-system` / `cis-operator`                     |
| `aks-operator`              | `rancher/aks-operator`             | `cattle-system` / `aks-config-operator`                    |
| `eks-operator`              | `rancher/eks-operator`             | `cattle-system` / `eks-config-operator`                    |
| `gke-operator`              | `rancher/gke-operator`             | `cattle-system` / `gke-config-operator`                    |
| `rancher-csp-adapter`       | `rancher/rancher-csp-adapter`      | `cattle-csp-adapter-system` / `rancher-csp-adapter`        |
| `prometheus-federator`      | `rancher/prometheus-federator`     | `cattle-monitoring-system` / `prometheus-federator`        |
| `system-upgrade-controller` | `rancher/system-upgrade-controller`| `cattle-system` / `system-upgrade-controller`              |
| `neuvector-controller`      | `rancher/neuvector-controller`     | `cattle-neuvector-system` / `neuvector-controller-pod`     |

### What is intentionally out of scope

Node-level images (RKE2/k3s, `hardened-*`, CNI, etc.) belong to `rke2-patcher`.
`mirrored-*` images are upstream third-party images Rancher only re-hosts, so
they have no Rancher patch line. Both are excluded.

### A note on `rancher`/`rancher-agent` ("if possible")

Patching the **Rancher server image** and the **cluster agent** that tracks it is
supported but marked **experimental**:

- The server image is tightly coupled to its embedded Helm charts and CRDs, so
  swapping it in place is riskier than patching a leaf component like Fleet.
- The cluster agent is version-locked to the server and should only be moved in
  lockstep with it.

For both, `rancher-patcher` requires an extra explicit confirmation. For
production use, Rancher server patches should still go through Rancher's normal
upgrade tooling; this PoC demonstrates the mechanism, not a supported upgrade
path.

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
