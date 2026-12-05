# Mutation testing

Pull requests run a changed-code mutation gate. Pull requests that change files under
`verity_abilities/wait/**` also run the complete wait-package baseline. The separate
mutation job uses Go 1.26.10; this does not change the library's Go 1.23.4/1.24.x
compatibility matrices.

## Local reproduction

Use Go 1.26.10 or newer for gomutants v0.7.4. Install the reviewed source commit,
not a mutable tag and not a dependency in this repository's `go.mod`:

```bash
go install github.com/gomutants/gomutants@1f168cd748ccd813f1b5c6a508f54c5a8724cdbe
```

Fetch the pull request base branch and set `GITHUB_BASE_REF` to its branch name. For
example, for a pull request targeting `main`:

```bash
git fetch origin +refs/heads/main:refs/remotes/origin/main
export GITHUB_BASE_REF=main
mkdir -p mutation-reports
gomutants --changed-since "origin/${GITHUB_BASE_REF}" --workers 4 --timeout-min 4s --threshold-efficacy 100 --output mutation-reports/changed-code.json ./...
```

If the pull request changes `verity_abilities/wait/**`, also run the full package
gate:

```bash
gomutants --workers 4 --timeout-min 4s --threshold-efficacy 100 --output mutation-reports/wait-package.json ./verity_abilities/wait
```

Both commands require 100% efficacy, where efficacy is
`KILLED / (KILLED + LIVED)`. The JSON reports keep `TIMED OUT`, `NOT COVERED`, and
infrastructure failures separate; they are not silently reclassified as killed
mutants. CI uploads every report that gomutants actually produces. A missing expected
report is emitted as a workflow warning rather than replaced with invented data.

## Wait-package baseline

PR [#68](https://github.com/Verity-BDD/verity-bdd/pull/68) merged into `main`
with public regression coverage for wait forwarding. On that base, the full
`verity_abilities/wait` mutation run reaches the required 100% efficacy: no covered,
viable mutant remains LIVED. The JSON report can still list TIMED OUT or NOT COVERED
mutants separately because they are not part of the efficacy denominator.

The full wait-package gate runs only when a pull request changes
`verity_abilities/wait/**`; unrelated pull requests run only the changed-code gate.
