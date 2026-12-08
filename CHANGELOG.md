# Changelog

All notable changes to this project are documented here. Format:
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions follow
[SemVer](https://semver.org/).

## [Unreleased]

## [0.18.0] - 2026-12-08

### Changed

- On a wide window the node list ends at the window's right edge, like the
  header: the usage bars take all the free width instead of stopping at 60
  cells, also on group headings with bars and on the Clusters screen.
- `OnDemand` in the `CAPACITY` column and the details popup is drawn in sea
  green, so it stands apart from `Spot` (orange).

### Fixed

- A cluster that cannot be reached no longer prints client-go's errors
  (`E… reflector.go:… "Failed to watch" …`) over the screen, and the header
  no longer shows that raw line. The body says `Connecting to <context>…`;
  when the watches keep failing for 3 seconds before the nodes load, the
  context picker opens once, headed by the problem (`Unable to connect to
  <context>`, `No permission to list nodes in <context>`, `Credentials
  rejected by <context>`, `Credential plugin failed for <context>` or `Cannot
  load <context>`) with a short reason such as `no such host`, so another
  context can be picked; the connection keeps retrying and loads if the
  cluster comes back. What credential plugins print goes to the log file
  too, and each log line is written once instead of three times.

## [0.17.0] - 2026-11-18

### Added

- A Clusters screen (`:clusters`, `:cl`): several kubeconfig contexts
  connected at once, one section per cluster with its cost and idle cost per
  month, and a total per cloud; costs of different clouds are never added
  together. `:clusters aws` (or `azure`, `gce`) shows one cloud alone, with
  its total in the header. `c` picks the clusters (a whole cloud at once),
  `space` unfolds one, `enter` opens it in Overview. Each cluster shows its
  requests over allocatable per resource with a bar, as Overview's summary.
  At most four connect at a time, and leaving the screen closes them;
  `clusters.pods: unfolded` in `config.yaml` watches a cluster's pods only
  once its section is unfolded.
- `contexts.allow` and `contexts.deny` in `config.yaml`: patterns with `*`
  over the full context name that decide which contexts the context picker
  and the Clusters picker list. The tool still opens on the context it
  starts on; when the lists hide that one, they are off for the run.

### Fixed

- GKE nodes are no longer priced with AWS prices: GCE has no price source
  yet, so they show no price.

## [0.16.0] - 2026-11-11

### Added

- Recommendations on AKS nodes: idle cost, consolidation, rightsizing, newer
  generations, Arm (`arm` rows) and Spot, per agent pool, from VM sizes read
  live from the Azure Resource SKUs API with the machine's `az login` (it
  needs `Microsoft.Compute/skus/read` on the subscription, e.g. Reader; the
  screen says when there is no sign-in or no permission, and retries each
  minute). Sizes not offered in the node's region or zone are never
  suggested, and generation and Arm targets keep the node's temp disk. Arm
  targets are the v5 families AKS documents; user pools keep AKS's 2 vCPU /
  2 GiB minimum and system pools its limits (no Spot or Arm, at least two
  nodes, 4 vCPU / 4 GiB / 30 pods, no B series); Azure Spot is priced per
  region. AWS and Azure nodes on one screen are each
  advised from their own cloud. Prices for sizes no node runs come from the
  public Retail Prices API in the background, batched like node prices; the
  screen says how many it is waiting for.

### Fixed

- The screen could freeze for good while a Karpenter NodeClaim had no node yet:
  reading the node's name took its lock twice, and an update in between
  deadlocked both. Node methods now take the lock once, and the capacity, label
  and pod readers that took none now do, so listing a node's pods while a pod is
  bound can no longer abort with `concurrent map iteration and map write`; the
  AWS Fargate price reads a node's pods once, so a pod deleted meanwhile can no
  longer panic it with an index out of range.
- A Fargate pod whose `CapacityProvisioned` annotation is not `<cpu>vCPU <memory>GB`
  no longer ends the program with an index out of range: the node shows
  `Fargate` as its instance type and no price, and the annotation is logged.
- Drawing the screen no longer takes each Ready node's write lock, which competed
  with the informers' updates on every render. A node that registered from a Karpenter
  NodeClaim and went Ready now stops showing the NodeClaim's age as soon as the
  update arrives, also when it goes NotReady again before the next render.
- AKS clusters with 18 or more VM sizes in one region showed no price for any
  node of that region: the Azure Retail Prices API refuses a request for that
  many sizes, and the refused request was sent again every minute. Sizes are
  now asked for 17 at a time; a request the API refuses as too large is not
  sent again (its sizes show no price and the region is logged once), any
  other `400` waits 10 minutes, and the API's error message ends the log line.

### Changed

- The headers and the export file name shorten two more gcloud context forms to
  the cluster name: `gke_<kind>_<project>_<location>_<cluster>` (multi-cloud and
  attached clusters) and `connectgateway_<project>_<location>_<membership>`,
  with or without `_ns-<namespace>`. The full panel's `Cluster:` row hides the
  project of a Connect gateway or multi-cloud API URL; the JSON export keeps the
  full context and URL.
- A Google Distributed Cloud context (`edgecontainer_<project>_<location>_<cluster>`,
  and its offline-credential form ending in `_<user id>_offline`) shows as its
  cluster name in the headers and the export file name; the contexts popup and
  the JSON export keep the full name.
- Node details show a GCE provider ID without the project and an Azure one
  without the subscription and resource group. A node with no name yet is listed
  by that same short form on those clouds. Node labels are still shown whole.

### Security

- Built with Go 1.26.11, which fixes GO-2026-6859 in `net/http`.

## [0.15.0] - 2026-11-09

### Changed

- A GKE context (`gke_<project>_<location>_<cluster>`, the default of
  `gcloud container clusters get-credentials`) shows as its cluster name in
  the three headers, as an EKS ARN context does. Export file names use the
  same short name for both clouds
  (`kube-node-viewer-<cluster>-<YYYYMMDD-HHMMSS>`), so the file name and the
  footer notice after `e` hold no account or project id; the JSON's `context`
  keeps the full name. Scripts matching the old long file names need updating.
- The compact header (`ctrl+e`, or a window 14 to 27 rows high) no longer
  shows the API server URL: its first line is the context, the region and
  the counts with the cost. The full panel keeps the `Cluster:` row.
- An EKS context named by its ARN
  (`arn:aws:eks:<region>:<account>:cluster/<name>`, the default of
  `aws eks update-kubeconfig`) shows as its cluster name in the full panel,
  the compact box and the one-line header, so a screenshot of the main
  screen no longer shows the account id in the header. The contexts popup, the JSON export's `context`, `--context` and the saved
  view per cluster keep the full name.

### Fixed

- Azure prices after a failed request: a 429 or 503 answer's retry header
  is honoured (at least 1 minute, at most 10), only the failed region
  waits, and the header's red error clears once that region's prices
  arrive. The header also drops the date and time the standard logger
  adds to a line.
- A `config.yaml` filter on `capacity` or `status` with a value no node can
  have is an error that names the value to write: `spot` → `Spot`,
  `on-demand` → `OnDemand`, `ready` → `Ready`, `Ready/Cordoned` → one value
  per item, `Spot/Auto` → `Spot` and the Auto Mode label; any other value
  lists the accepted ones. Such a filter used to load and keep no node, or
  exclude none; a file with one now stops at start with the message.

## [0.14.0] - 2026-11-05

### Added

- Every release archive and SBOM has a SLSA build provenance attestation
  from the release workflow, checked with `gh attestation verify` (README
  "Verifying a release"); `scripts/release-check.sh --strict` requires it
  from 0.14.0. Signing runs in its own job, away from the dependency
  checks and the key that pushes the release tag, which no longer run
  together either. Pull requests that change the release configuration
  build a snapshot of the release first.
- `enter` on a group heading shows only that group's nodes, listed even when
  the list or the group is folded; `Focus: <field>=<value>` in the header,
  whose counts and the cluster summary cover them. `enter` on a sub-group
  narrows further and `esc` goes back one step, the cursor on the group it
  left. The focus is not saved; `e` exports the focused nodes and writes the
  focus in the JSON (`"focus"`).
- The `/` search negates with a leading `!` (`!system` keeps the nodes
  where nothing contains `system`), and text with `=` also matches labels
  as `key=value`: `workload=batch` for a label pair, `karpenter.sh/nodepool=`
  for the nodes that have that key, `!karpenter.sh/nodepool=` for those
  that do not. Searches without `!` or `=` keep the same nodes as before.

### Fixed

- AKS: a Linux node of a series that the Retail Prices API also lists as
  Cloud Services (Easv5, Eadsv5, Dasv5, Dadsv5, Bsv2, Bpsv2, Basv2) showed
  the Windows rate, e.g. `Standard_D2as_v5` in eastus2 at $0.178/h instead
  of $0.086/h. NCCadsv5 Linux and Spot nodes showed Windows prices, and
  its Windows nodes none. Cloud Services items are ignored, `Srs Win`
  products count as Windows, and on equal dates the lower price wins.
- The JSON export writes the search as `view.search`, exactly as typed
  (`!` included); it was dropped. The state file still never saves it.
- A `config.yaml` error from the YAML parser, such as a key written twice,
  is one line with its line number, without the library's prefix.
- `config.yaml` views no longer load names that can never match: a label
  key or resource name with leading or trailing whitespace or a comma
  (`"zone "`, `zone,region`), a resource written `usage:cpu`, and padded filter values or `labels.allow`/`deny`
  patterns are errors with their place in the file. `- label: zone` (a
  space after the colon) says to write `label:zone`; `sort: price/m` says
  `sort: price`, `sort: age` says `sort: creation`. Values in errors read
  as written (`{label: zone}`, `[a, b]`, `1000000`), and "quote it" is only
  suggested for a value YAML read as a number, boolean or null.
- Clusters reached through an API server URL that names no EKS region (a
  private endpoint behind your own DNS name, `kubectl proxy`, a
  self-managed cluster) price each AWS node in its own region, from its
  region label or zone, instead of the AWS SDK's region, which could be a
  different one than the header showed. Spot nodes no longer lose their
  price when the SDK has no region configured.

### Changed

- `config.yaml` views refuse a built-in name or column title in another
  case instead of reading it as a node label: `columns: [INSTANCE]`,
  `[instance]` or `group-by: [Zone]` showed an empty column or group that
  looked like the real one, and now say to write `instance-type` or
  `zone`; `columns: [PRICE/M]` says to write `price/m`. The same goes for
  a computed label without its prefix or in another case (`node-age`:
  write `kube-node-viewer/node-age`) and for `Label:zone`. A config that
  names a real node label such as `Zone` or `Status` bare must now write
  `label:Zone`.
- Folding one group on its own moved from `enter` to `space` (`space`
  already folded it); `enter` on a group heading now focuses it.
- The `/` search takes a regular expression: `search|batch` keeps the nodes
  matching either word, `^node-1$` only that name. Text without regex
  characters (`.` alone does not count, so IPs and instance types stay as
  they were) matches as before. A pattern that does not compile yet is
  matched as plain text, marked `invalid regex: as text` in the footer and
  `(as text)` in the header.

### Security

- The release workflow starts only for pushed `v*` tags, the ones the tag
  ruleset protects; pushing another tag (`1.2.3`) no longer starts a
  release.

## [0.13.1] - 2026-11-04

### Security

- Releases are signed: the checksum file has a keyless Sigstore signature
  (`kube-node-viewer_X.Y.Z_sha256_checksums.txt.sigstore.json`) issued to
  the release workflow, and each archive has an SPDX SBOM listed in it.
  README "Verifying a release" shows how to check them.

## [0.13.0] - 2026-11-03

### Added

- Pods tab in the node details popup (`tab` inside it): every pod the node's
  totals count, with its CPU and memory requests, their percent of
  allocatable, its share of the node (the larger of the two percents) and
  what that share costs. DaemonSet pods are listed with the others, marked
  `ds`. `d` switches to a DaemonSets view: a fixed `Total (<n> pods, <m>
  sets)` line from the summed requests, then one row per DaemonSet. `s`
  sorts by cost, CPU, memory or name and `S` flips the direction; pods with
  no CPU or memory request sort last.
- On the node list, with the cursor on a node, a line above the keys shows
  what its DaemonSets request, absolute and as a share of the node, with no
  cost: `ip-10-0-1-23 · DaemonSets: 8% of the node (cpu 620m 8% · mem 1.1Gi
  4%)`. The list is one line shorter for it; a window too short to keep
  three list lines besides it leaves the line out.
- The Details tab of the node details popup has a DaemonSets section: the
  DaemonSet pods and sets on the node and their CPU and memory requests,
  absolute and in percent of allocatable.

### Changed

- The Instance line of the Details tab shows the monthly price after the
  hourly one (`$0.1287/h · $93.95/mo`), from the `PRICE/M` cell.
- The Details tab shows CPU in millicores: `7516m (95%) / 7910m / 8000m`,
  not `/ 8`, and a resource whose allocatable equals its capacity shows
  requested / allocatable only. Pods moved out of Resources into their own
  section: `Pods  on the node / max`, `23 (40%) / 58`.
- The informer keeps the name of a pod's controller, not only its kind
  (about +2.6 MiB of heap at 150,000 pods).

## [0.12.0] - 2026-11-03

### Added

- Config views: `views` in `config.yaml` defines views by hand (columns,
  group-by, sort and order, resources, filters, groups-only), listed first
  in the Views panel (`v`) and marked `(config)`; `d` and saving under their
  name are refused. `default-view` opens each cluster with one of them the
  first time the run connects to it; `start-with: last-view` keeps each
  cluster's saved view and uses the default view only for a cluster with
  none.
  How to write them: [docs/views.md](docs/views.md).

### Changed

- `config.yaml` is read strictly: errors name the place of the problem
  (`views[1].filters[0]`), keys compare exactly (`Labels:` or `Allow:`,
  accepted before, now stop the start), and `yes`, `123` or `~` where a
  string is expected are errors.

### Fixed

- The Columns panel offers the `IP` column, as the README said.

## [0.11.0] - 2026-11-03

### Added

- `PRICE/M` and `IDLE/M` columns: each node's price and idle cost per month
  (× 730 h), shown by default next to `PRICE/H`. Clusters with saved
  columns keep theirs; add the new ones with `o`.

### Changed

- With `--disable-pricing`, `IDLE/H` is left out like `PRICE/H`; it used to
  show idle costs from the static price table.
- Narrow windows drop columns in a new order, kept first: `STATUS`,
  `PRICE/M`, `CAPACITY`, `PRICE/H`, `IDLE/M`, `INSTANCE`, `IDLE/H`,
  `NODEGROUP`, `ZONE`. The default columns need about 172 columns of
  terminal width to all show.
- The footer says "1 column hidden", not "1 columns hidden".

## [0.10.0] - 2026-11-03

### Added

- Label visibility: `labels.allow` and `labels.deny` in
  `~/.config/kube-node-viewer/config.yaml` (or under an absolute
  `$XDG_CONFIG_HOME`) pick the node labels the Filters, Group by, Sort and
  Columns panels offer. Patterns match the whole key, `*` matches anything,
  deny wins. Labels the view uses stay listed; details, search and export
  are unchanged. A status line counts the hidden labels and `a` shows them
  until the panel closes. `--labels-allow` and `--labels-deny` replace a
  list for one run. An invalid file stops the start with the file and the
  reason.

## [0.9.1] - 2026-11-03

### Added

- `I` (shift+i) on the main screen flips the sort between ascending and
  descending without opening the Sort panel.

## [0.9.0] - 2026-11-02

### Added

- Filters can exclude their values: `x` in the Filters panel switches a
  filter between keeping and excluding (`capacity≠Spot`).
- Named views (`v`): save the current view under a name, apply or delete it;
  shared by every cluster, kept in the state file.
- Export (`e`): the nodes on screen to CSV and JSON in the current directory
  (or next to the state file), with groups, prices and price kinds.
- Recommendations screen (`tab`, `:rec`): idle cost, consolidation of
  managed node groups, rightsizing, newer generation / Nitro, Graviton, old
  nodes and, always last, Spot, with the math of each row and a total that
  counts each node once. Fixed rules, no AI, no new AWS permission.
- A `:` command line (`overview`, `recommendations`).
- `IDLE/H` column, sort by idle cost and idle cost in group headings.
- An instance catalog generated from the AWS Price List (`hack/catalog`).
- Config keys `recommend-headroom` and `recommend-node-age`.
- Node details (`enter` on a node): instance, price, system, resources as
  requested / allocatable / capacity, conditions, taints and labels, live.
- AKS node prices from the public Azure Retail Prices API (pay-as-you-go,
  Spot and Windows meters), no Azure login needed.

### Changed

- The cluster summary follows the filters and search: usage and cost are
  those of the nodes on screen, marked `(filtered: N of M nodes)`.
- The header keeps the whole cluster's monthly cost after the node and pod
  counts, marked `(global cluster)`, whatever the filters.
- AKS clusters read right: capacity (`OnDemand`, or `Spot` from the scale set
  priority), the agent pool as node group, the region from the nodes, and no
  zone for VMs outside availability zones. No AWS price lookups are made.
- Prices nobody knows read `prices unknown` instead of `$0.000`, and totals
  with some unknown prices are marked `>=`; exported totals leave the price
  out and count the unpriced nodes.
- Recommendations on clusters without EKS nodes say they cover EKS only.
- A node without the zone label takes the zone its EC2 provider ID names.

- The static on-demand price tables, used until the first live lookup and
  when AWS can't be reached, are refreshed (from April 2025 to October 2026).
- golangci-lint v2 runs in CI (`make lint` locally); a monthly workflow
  refreshes the price tables and, with an AWS role configured, the instance
  catalog, and opens a PR.

### Fixed

- The pending pod count, and the recommendations it holds back, counted pods
  already on a node (pulling an image, waiting on a secret); only pods waiting
  for a node count now.

## [0.8.2] - 2026-11-02

### Added

- A row cursor (`↑`/`↓`, `k`/`j`) over group headings and nodes, marked in the
  left margin; `enter` folds or unfolds the selected group on its own, saved
  with the view.

### Fixed

- Errors from the Kubernetes client or pricing no longer print over the TUI:
  while it runs they go to `kube-node-viewer.log` next to the state file, and
  the header shows the latest for two minutes.

## [0.8.1] - 2026-11-02

### Fixed

- Releases publish the Homebrew cask to `StaffOps/homebrew-tap`: the tap
  token is passed as `{{ .Env.HOMEBREW_TAP_GITHUB_TOKEN }}`. In 0.8.0 the
  cask step failed and only the release archives were published.

## [0.8.0] - 2026-11-02

### Added

- Interactive TUI: start with no flags and change the view from inside.
  - Filters panel (`f`): every field (capacity type, node group, zone,
    region, instance type, status) and every node label listed up front; open
    a field to tick its values, shown with node counts; each tick filters at
    once; turn a filter off and on or clear it.
  - Group by panel (`g`): tick up to three fields as nested levels, reorder
    them with `K`/`J`; every level has node, pod, usage and cost subtotals.
  - Sort panel (`s`) on creation, name, IP, price, pods, usage per resource or
    any label; Columns panel (`o`) to show, hide and reorder columns.
  - Live search (`/`), resource cycle (`r`), context switch without
    restarting (`c`), help with keys and colours (`?`).
  - `n` folds the grouped list one level per press (nodes, then each
    sub-group level) and unfolds on the next; folded, the deepest level shown
    carries usage bars and `d` lists the level below as one-line rows.
- Panels open as popups over the node list, with their keys on their last
  line.
- Header box with context, API server, pricing region, nodes shown of total,
  pod count (and pending pods), the active view and the main keys; `ctrl+e`
  compacts it to two lines.
- Columns for capacity type (with `/Auto` for EKS Auto Mode), node group,
  zone, region, internal IP, age, status and price; default columns are
  instance, price, capacity, node group, zone and status.
- View state saved per cluster (context plus API server URL) in
  `$XDG_STATE_HOME/kube-node-viewer/state.json`.
- Reserved nodes (Karpenter reserved capacity, EKS capacity blocks) show the
  on-demand price as an equivalent (`~$`), left out of cluster and group
  totals, which say how many reserved nodes were not priced.
- Colours by meaning: usage green above 80%, yellow from 60% to 80%, red
  below; node status, capacity type and EKS managed node groups each have a
  colour; group headings form a tree.
- `--group-by` and `--groups-only` (summary of usage and cost per node label),
  by João Pedro Alcantara.
- `kube-node-viewer/` label prefix for the price override label and computed
  label names.
- Spec-driven development setup: `AGENTS.md` (canonical agent guide),
  `specs/` with format rules, templates, ADR-001 and the `rebrand` and
  `interactive-tui` specs, shared skills for Claude Code and Kiro
  (`spec-new`, `change-loop`, `upstream-sync`), `spec-refuter` review agent,
  agent hooks, `scripts/verify.sh` and `scripts/spec-lint.sh`.
- Homebrew install: releases publish a cask to `StaffOps/homebrew-tap`
  (`brew install staffops/tap/kube-node-viewer`); release archives are
  `tar.gz`, `zip` on Windows.
- `scripts/build.sh` for local and cross-platform builds without
  `make generate`.
- Initial import of `awslabs/eks-node-viewer` at `fe35ed41e18b`
  (Apache 2.0), see `specs/decisions/ADR-001-import-as-new-repo.md`.

### Changed

- `g` opens the Group by panel instead of toggling the summary; `esc` closes
  panels and clears the search instead of quitting.
- `--group-by key=a,b` values filter in memory instead of narrowing the
  server-side selector; `--node-selector` is the only server-side scope.
- Command-line view flags apply to the run they are given on and to the
  cluster it starts on; the last view chosen in the TUI is restored per
  cluster.
- The screen redraws when the cluster changes instead of every 100 ms. Render
  time no longer depends on the number of pods (1.7 ms for 500 nodes at both
  15,000 and 150,000 pods, from 2.5 ms and 29.9 ms), and the model holds pods
  in a compact form (149 MiB at 150,000 pods, from 924 MiB).
- The pricing region comes from the EKS API server URL when there is one.
- Pages are cut by lines; a page that continues a group repeats its path; the
  lowest-priority columns are dropped first on narrow windows, and no line
  runs past the window edge. Resizing the window redraws from a clean screen.
- Node usage bars are wider (36 to 60 cells). A node's bars stay joined and
  nodes are set apart by a thin gap above their first bar; each cluster
  summary bar keeps its own gap.
- Node and pod counts are shown once, in the header.
- Renamed to `kube-node-viewer`: module `github.com/staffops/kube-node-viewer`,
  binary and `cmd/kube-node-viewer`, config file `~/.kube-node-viewer`,
  README, `CONTRIBUTING.md` and `CODEOWNERS`.
- `-version` reports the module version and commit from Go build info when the
  binary is built without ldflags (`go install`).
- CI runs `scripts/verify.sh` and `scripts/build.sh`; releases build from the
  committed tree without refreshing pricing or attribution.

### Removed

- The previous Homebrew tap tooling (`hack/homebrew.go`) and the inherited code
  of conduct.

### Fixed

- A node's price is read and written under its lock; a pod seen before its
  node is counted once the node appears.

[Unreleased]: https://github.com/StaffOps/kube-node-viewer/compare/v0.18.0...HEAD
[0.18.0]: https://github.com/StaffOps/kube-node-viewer/compare/v0.17.0...v0.18.0
[0.17.0]: https://github.com/StaffOps/kube-node-viewer/compare/v0.16.0...v0.17.0
[0.16.0]: https://github.com/StaffOps/kube-node-viewer/compare/v0.15.0...v0.16.0
[0.15.0]: https://github.com/StaffOps/kube-node-viewer/compare/v0.14.0...v0.15.0
[0.14.0]: https://github.com/StaffOps/kube-node-viewer/compare/v0.13.1...v0.14.0
[0.13.1]: https://github.com/StaffOps/kube-node-viewer/compare/v0.13.0...v0.13.1
[0.13.0]: https://github.com/StaffOps/kube-node-viewer/compare/v0.12.0...v0.13.0
[0.12.0]: https://github.com/StaffOps/kube-node-viewer/compare/v0.11.0...v0.12.0
[0.11.0]: https://github.com/StaffOps/kube-node-viewer/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/StaffOps/kube-node-viewer/compare/v0.9.1...v0.10.0
[0.9.1]: https://github.com/StaffOps/kube-node-viewer/compare/v0.9.0...v0.9.1
[0.9.0]: https://github.com/StaffOps/kube-node-viewer/compare/v0.8.2...v0.9.0
[0.8.2]: https://github.com/StaffOps/kube-node-viewer/compare/v0.8.1...v0.8.2
[0.8.1]: https://github.com/StaffOps/kube-node-viewer/compare/v0.8.0...v0.8.1
[0.8.0]: https://github.com/StaffOps/kube-node-viewer/releases/tag/v0.8.0
