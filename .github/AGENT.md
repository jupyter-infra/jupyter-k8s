# .github — CI Workflows

## Workflows

| Workflow | Trigger | Purpose |
|----------|---------|---------|
| `lint.yml` | push/PR | golangci-lint + helm lint |
| `test.yml` | push/PR | Unit tests + coverage (read-only): job summary, coverage artifact, `make cover-check` gate at `COVERAGE_THRESHOLD` (80%) |
| `coverage.yml` | `workflow_run` (after Tests) | Posts sticky coverage comment on the PR; runs in trusted base context with `pull-requests: write`, so it works for fork PRs without granting write to the job that runs PR code |
| `verify-generated.yml` | push/PR | Regenerate manifests, chart, install.yaml, reference docs; fail on drift (`make verify-generated`) |
| `test-chart.yml` | push/PR | Helm install on Kind (operator-only chart) |
| `test-e2e.yml` | push/PR/dispatch | Full E2E on Kind, sharded (see below); dispatch takes an optional `focus` (Ginkgo regex, runs one job) and `ref` (the code to test, e.g. a fork PR), e.g. `gh workflow run test-e2e.yml --ref main -f ref=refs/pull/<n>/merge -f focus="Authmiddleware TLS"` |
| `e2e-shards.yml` | `workflow_call` | Runs the E2E shards in parallel, from source images (`test-e2e.yml`) or staged release artifacts (`release-e2e.yml`) |
| `release.yml` | `workflow_dispatch` | Orchestrator: stage → e2e → promote → release |
| `release-stage-images.yml` | `workflow_call` / `workflow_dispatch` | Build multi-arch images, push to staging GHCR |
| `release-stage-chart.yml` | `workflow_call` / `workflow_dispatch` | Generate, package, push chart to staging GHCR |
| `release-e2e.yml` | `workflow_call` / `workflow_dispatch` | E2E suite against staging artifacts, sharded |
| `release-promote-images.yml` | `workflow_call` / `workflow_dispatch` | Promote images: crane copy staging → production |
| `release-promote-chart.yml` | `workflow_call` / `workflow_dispatch` | Promote chart: helm pull staging, push production |

## E2E Shards

`e2e-shards.yml` splits the E2E suite into the shards of `test/e2e/shards.json` and runs each on its own
Kind cluster, in parallel. We aim to keep the total run time to ~20 min.

- **Every spec runs exactly once.** A shard runs the files it lists; the `catchAll` shard skips every
  file the other shards list, so it also runs unlisted files. The `Check shard coverage` job runs
  `make check-e2e-shards` beside the shards, a Ginkgo dry run that fails if a spec would run in no
  shard or in two; `E2E (Kind)` fails with it.
- **Required check.** The `E2E (Kind)` job in `test-e2e.yml` passes only when every shard passed.
  It lives in the caller because jobs inside a reusable workflow get a prefixed check name.
- **Flakes.** Shards don't cancel each other (`fail-fast: false`); use "Re-run failed jobs" to re-run
  only the failed shards, which re-runs `E2E (Kind)` too. A failed shard uploads its Kind logs as an artifact.
- **Setup.** Each shard creates its cluster while it builds (or, for releases, pulls) the images.
  PR shards deploy the committed `dist/chart`, which `verify-generated.yml` keeps in sync with the
  sources; release shards deploy the staged chart.
- **One commit.** The `Plan shards` job resolves the commit to test, and every shard checks out that
  commit, so a ref that moves mid-run cannot change the shards.
- **Balance.** When a shard gets much slower than the others, move files between shards or add one;
  the matrix follows `shards.json`.

## Testing Workflow Changes

To iterate on workflow changes from a feature branch, create a temporary push-triggered
workflow that calls the reusable sub-workflows:

```yaml
# .github/workflows/test-<name>.yml  — DO NOT merge to main
name: Test workflow (temporary)
on:
  push:
    branches: [your-branch]
permissions:
  contents: read
  packages: write
jobs:
  test:
    uses: ./.github/workflows/release-stage-images.yml
    with:
      version: v0.1.0-rc.1
      short_sha: ""
    permissions:
      contents: read
      packages: write
```

- `workflow_dispatch` only lists workflows that exist on the default branch, and runs the workflow file from the dispatched ref — use push triggers to iterate on a new workflow from a feature branch.
- Each release sub-workflow supports both `workflow_call` and `workflow_dispatch`, so after
  merging you can trigger each step individually from the Actions UI.
- Use pre-release versions (e.g. `v0.1.0-rc.1`) to avoid colliding with real releases.
- Remove test workflows before merging to main.

## Release Flow

```
workflow_dispatch (version + dry_run)
  → validate (semver, tag uniqueness, branch check)
  → stage-images (multi-arch build → staging GHCR)
  → stage-chart (helm-generate → package → staging GHCR)
  → e2e (full test suite against staging, sharded)
  → promote-images (crane copy → production GHCR)     [skipped if dry_run]
  → promote-chart (helm pull/push → production GHCR)  [skipped if dry_run]
  → release (git tag + GitHub Release)                 [skipped if dry_run]
```

## Registries

| Namespace | Visibility | Purpose |
|-----------|-----------|---------|
| `ghcr.io/jupyter-infra/staging/` | Private | Pre-release validation |
| `ghcr.io/jupyter-infra/` | Public | Production artifacts |
| `ghcr.io/jupyter-infra/staging/charts/` | Private | Chart staging |
| `ghcr.io/jupyter-infra/charts/` | Public | Chart production |
