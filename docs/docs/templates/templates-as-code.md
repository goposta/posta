---
sidebar_position: 10
title: Templates as Code
description: Keep templates in a folder and in git, and sync them with posta-tpl
---

# Templates as Code

[posta-tpl](https://github.com/goposta/posta-tpl) keeps your email templates in a folder, next to
your code and in git. It compares that folder with a workspace and pushes the difference, so
templates are reviewed in pull requests and deployed like any other change.

It is a command-line tool, a Docker image and a Go package.

## Install

Download the archive for your platform from the
[releases page](https://github.com/goposta/posta-tpl/releases) and put `posta-tpl` on your
`PATH`. Builds exist for Linux, macOS and Windows, on amd64 and arm64.

With Go:

```shell
go install github.com/goposta/posta-tpl/cmd/posta-tpl@latest
```

With Docker, mounting the template folder at `/templates`:

```shell
docker run --rm -v "$PWD/templates:/templates" \
  -e POSTA_URL=https://posta.example.com -e POSTA_API_KEY \
  goposta/posta-tpl push
```

Without a command the image runs `plan`. It runs as a non-root user, so add
`--user "$(id -u):$(id -g)"` to `pull` and `init`, which write into the folder.

## Quick start

You need a workspace [API key](/docs/security/api-keys): `read` is enough for `plan` and `pull`,
`push` also needs `write`.

```shell
posta-tpl init --url https://posta.example.com   # writes posta.yaml
export POSTA_API_KEY=...
posta-tpl pull                                    # the workspace's templates, as files
# edit the files, then:
posta-tpl plan                                    # what would change
posta-tpl push                                    # apply it
```

The repository's [examples](https://github.com/goposta/posta-tpl/tree/main/examples) folder holds
three templates and a shared stylesheet you can push to try it out.

## Folder layout

```
templates/
  posta.yaml
  stylesheets/
    brand.css               # stylesheet "brand"
  welcome-email/            # template "welcome-email": the folder name is the template name
    template.yaml           # optional metadata
    sample.json             # optional sample data for previews
    en.html                 # one file pair per language
    en.txt
    fr.html
    pt-BR.html
```

Each language has an `.html` file, a `.txt` file or both, named after its
[language code](/docs/templates/languages). The subject goes in front matter at the top of the
`.html` file, or of the `.txt` file when there is no HTML:

```html
---
subject: Welcome, {{name}}
---
<p>Hello {{name}}</p>
```

Quote the subject when it starts with `{{`: `subject: "{{name}}, welcome"`.

`template.yaml` is optional, and so is each of its fields:

```yaml
display_name: Welcome email
description: Sent after sign-up
default_language: en
stylesheet: brand
```

Template and [stylesheet](/docs/templates/stylesheets) names use lowercase letters, digits and
hyphens, like the `name` of a template in Posta.

## How push works

- Templates and stylesheets are matched by name. A template that is only in the folder is created,
  with all its languages, in one request.
- When a template's content differs from its [active version](/docs/templates/versioning), push
  creates a new version with every language and activates it. Versions are never edited in place,
  so the previous one stays available for rollback in the dashboard.
- `push --draft` creates the version without activating it. A later `push` activates that draft if
  it still matches the folder, instead of creating another version.
- Display name, description, default language and sample data are updated in place and don't
  create a version.
- A language missing from the folder is missing from the new version.
- Changing a stylesheet changes every template version that uses it.
- Templates that exist only in the workspace are listed and left alone.
- Templates last edited with the dashboard's visual builder are blocked, because pushing HTML
  would detach them from the builder. `--force` pushes them anyway.

When nothing changed, push changes nothing. It compares each template's
[content hash](/docs/templates/content-hash) with the folder, so a plan of unchanged templates
costs two requests however many templates there are.

## Commands

| Command | |
|---|---|
| `init [--url URL] [--workspace ID]` | Write `posta.yaml` |
| `validate` | Check the folder without contacting the server |
| `plan [name...] [--exit-code]` | Show what push would change; `--exit-code` exits with 2 when something would |
| `push [name...] [--draft] [--force]` | Apply the changes |
| `pull [name...] [--force]` | Write workspace templates into the folder; folders with local changes are skipped unless `--force` |
| `version` | Print the version |

Every command takes `-C DIR` for the template folder (default: the current directory) and
`-p NAME` for a profile from `posta.yaml`.

## Configuration

`posta.yaml` holds one profile per environment. API keys stay out of the file: each profile names
the environment variable that holds its key.

```yaml
default_profile: staging
profiles:
  staging:
    url: https://posta.staging.example.com
    api_key_env: POSTA_STAGING_KEY
  prod:
    url: https://posta.example.com
    workspace: "3"            # only for an account-wide key
    api_key_env: POSTA_PROD_KEY
```

Environment variables override the file: `POSTA_PROFILE`, `POSTA_URL`, `POSTA_WORKSPACE_ID`, and
`POSTA_API_KEY` (or the variable the profile names). With `POSTA_URL` and `POSTA_API_KEY` set,
no `posta.yaml` is needed.

## In CI

Check on pull requests that the folder and the workspace agree, and push from the main branch.
With GitHub Actions:

```yaml
name: Templates
on:
  pull_request:
    paths: ['templates/**']
  push:
    branches: [main]
    paths: ['templates/**']

jobs:
  templates:
    runs-on: ubuntu-latest
    env:
      POSTA_URL: https://posta.example.com
      POSTA_API_KEY: ${{ secrets.POSTA_API_KEY }}
    steps:
      - uses: actions/checkout@v7
      - name: Plan
        if: github.event_name == 'pull_request'
        run: docker run --rm -v "$PWD/templates:/templates" -e POSTA_URL -e POSTA_API_KEY goposta/posta-tpl:latest plan --exit-code
      - name: Push
        if: github.event_name == 'push'
        run: docker run --rm -v "$PWD/templates:/templates" -e POSTA_URL -e POSTA_API_KEY goposta/posta-tpl:latest push
```

On a pull request, `plan --exit-code` fails the check when the workspace differs from the folder,
and its output lists the differences.

## From a Go application

The `postatpl` package does what the command does, so a Go service can ship its templates inside
its binary and sync them when it starts:

```shell
go get github.com/goposta/posta-tpl
```

```go
import (
	"context"
	"embed"
	"io/fs"
	"os"

	postatpl "github.com/goposta/posta-tpl"
)

//go:embed templates
var templatesFS embed.FS

func syncTemplates(ctx context.Context) error {
	sub, err := fs.Sub(templatesFS, "templates")
	if err != nil {
		return err
	}
	proj, err := postatpl.LoadProjectFS(sub)
	if err != nil {
		return err
	}
	client := postatpl.NewClient(postatpl.Profile{
		URL:    "https://posta.example.com",
		APIKey: os.Getenv("POSTA_API_KEY"),
	})
	_, err = client.Sync(ctx, proj, postatpl.SyncOptions{Output: os.Stderr})
	return err
}
```

`Sync` plans and pushes in one call, and pushes nothing when nothing changed. Several replicas can
run it at the same time: Posta [refuses to activate](/docs/templates/content-hash#concurrent-deploys)
a version over one another replica just activated, and `Sync` plans again, so each change creates
one version, not one per replica. When a template is blocked because it was edited with the visual
builder, `Sync` still pushes the rest and returns an error that matches `postatpl.ErrBlocked`.

`Plan`, `Push` and `Pull` are available separately, with the same options as the commands. See
the [package documentation](https://pkg.go.dev/github.com/goposta/posta-tpl).
