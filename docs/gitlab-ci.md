# GitLab CI

This component adds a job that downloads a diasso-scan release, checks it against its `checksums.txt` and scans your checkout. Reports stay in your pipeline as a job artifact.

It's in the [GitLab CI/CD Catalog](https://gitlab.com/explore/catalog/diasso-dev1/diasso-scan-ci). On GitLab.com, add this to `.gitlab-ci.yml`:

```yaml
include:
  - component: gitlab.com/diasso-dev1/diasso-scan-ci/diasso-scan@0.5.40
    inputs:
      baseline: .gitlab/ai-subprocessors.json   # optional: a committed baseline
      fail-on-added: true                       # optional: fail an MR that adds a vendor
```

Self-managed GitLab can't see that catalog, so use `remote:` there. It pulls the template from GitHub:

```yaml
include:
  - remote: https://raw.githubusercontent.com/diasso-dev/diasso-scan/v0.5.40/templates/diasso-scan.yml
    inputs:
      baseline: .gitlab/ai-subprocessors.json   # optional: a committed baseline
      fail-on-added: true                       # optional: fail an MR that adds a vendor
```

That gives you a `diasso-scan` job in the `test` stage. For the `remote:` form, the URL's tag pins the job, and `version` picks which scanner release runs. If you'd rather not fetch YAML from GitHub on every run, you can just copy [`templates/diasso-scan.yml`](../templates/diasso-scan.yml) into your repo and include it with `local:`. The inputs are the same.

## Merge request pipelines

That works in branch pipelines, which is what GitLab runs by default. The baseline then comes from the branch itself.

If your project uses merge request pipelines, add this too. Without it GitLab leaves the job out of them:

```yaml
diasso-scan:
  rules:
    - if: $CI_PIPELINE_SOURCE == "merge_request_event"
    - if: $CI_COMMIT_BRANCH == $CI_DEFAULT_BRANCH
```

Now the baseline is read from the target branch, so an MR can't change it. If your other jobs only run in branch pipelines, skip this, or each push starts a second pipeline.

## Inputs

| Input | Default | What it does |
|---|---|---|
| `version` | `0.5.40` | diasso-scan release to run. |
| `path` | `.` | Folder to scan, relative to the checkout. |
| `baseline` | none | Repo path of a committed `ai-subprocessors.json`. |
| `fail-on-added` | `false` | With `baseline`: fail the job when a vendor is added. |
| `require-baseline` | `false` | With `baseline`: fail when the baseline file doesn't exist yet. |
| `cyclonedx` | `false` | Also write `ai-bom.cdx.json`, a CycloneDX 1.6 AI-BOM. |
| `image` | `alpine:3` | Job image. If the image has `go`, the job runs `go install github.com/diasso-dev/diasso-scan@vX` and skips the download. |
| `stage` | `test` | Stage the job runs in. Set this if your `stages:` has no `test`. |
| `job-name` | `diasso-scan` | Job name, so you can include the component twice. |

## What it does

First it downloads the scanner for your runner. That's amd64 or arm64. It checks the file against our `checksums.txt`, and if they don't match it just stops. If your image has Go, it runs `go install` and Go does that check.

The reports go to `diasso-scan/` in your project folder. You get them as a job artifact, even when the job fails, and the MR links to them. If that folder is a symlink someone committed, the job stops.

In a merge request pipeline the job reads `baseline` from your target branch. So an MR can't add a vendor and also approve it. This needs git, and on Alpine the job installs it for you. In a branch pipeline it just reads the file from your checkout.

Turn on `fail-on-added` and the job fails when the MR adds a vendor. You'll see it in the log as `added:` and the name. The exit code is 3. The first time there's just a note in the log, because you don't have a baseline to compare with. To make one, run this and commit the file:

```sh
diasso-scan . --out /tmp/diasso-scan
mkdir -p .gitlab && cp /tmp/diasso-scan/ai-subprocessors.json .gitlab/
```

Want to change something else? Add a job with the same name to your `.gitlab-ci.yml`. GitLab merges your keys into ours.

## What the gate can't catch

The limits are the same as for the [GitHub Action](github-action.md#what-the-gate-cant-catch). Anyone who can edit `.gitlab-ci.yml` can also turn the job off. So protect that file and the baseline with protected branches or code owners.
