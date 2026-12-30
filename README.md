# Panda CLI

[![Go CI](https://github.com/jmespinosa-slingr/panda-cli/actions/workflows/ci.yml/badge.svg)](https://github.com/jmespinosa-slingr/panda-cli/actions/workflows/ci.yml)

A local-first command-line client for syncing Solutions tasks into files you can
edit with your preferred tools.

## Features

- Sync tasks, labels, packages, and team members with a local workspace.
- Edit task metadata, descriptions, notes, and customer/internal release notes as files.
- Keep task file references locally, stage uploads for `push`, and download file content only on demand.
- Review changes and conflicts before pushing updates to Solutions.
- Emit structured JSON for task lists, pending diffs, and push results.
- Diagnose local configuration and workspace state with `panda doctor`.
- Browse and inspect local tasks interactively with `panda browse`.
- Track time against projects, tasks, and support tickets; summarize missing hours with configurable defaults, leave, and holidays.
- Use interactive selectors, scriptable options, and shell completions.

## Requirements

- Go 1.26.11 or newer.
- A Solutions account and access to a project.

## Installation

Install the latest tagged release with Go:

```sh
go install github.com/jmespinosa-slingr/panda-cli/cmd/panda@latest
```

This requires a release tag made after the repository's Go module path was
updated to `github.com/jmespinosa-slingr/panda-cli`.

Ensure Go's install directory is on your `PATH`: `GOBIN` when set, or usually
`$(go env GOPATH)/bin` otherwise. Verify the installation with:

```sh
command -v panda
panda --help
```

To pin a specific release, replace `@latest` with a version such as `@v1.1.0`.

## Quick start

```sh
panda login
panda config set project "Project Name"
panda pull
panda list
```

Edit the local task files, review pending changes with `panda diff`, and publish
them with `panda push`.

## Commands

| Command | Description |
| --- | --- |
| `panda pull` / `panda push` | Synchronize local changes with Solutions; `push --json` reports outcomes |
| `panda login` / `panda logout` | Manage the saved Solutions session |
| `panda config` / `panda path` | Select project, configure API URL, and inspect workspace |
| `panda doctor` | Diagnose local configuration and workspace health |
| `panda list` | Filter tasks, adapt the table to terminal width, and summarize effort by assignee; use `--wide` for all columns or `--json` for structured output |
| `panda time` | Track time entries live: add, edit, remove, list, summarize missing hours, and manage defaults, leave, and holidays |
| `panda browse` | Interactively browse and inspect local tasks |
| `panda estimate` | Quickly assign complexity to selected task statuses and types |
| `panda create` / `panda edit` | Create or edit tasks locally and change status; edit customer/internal release notes |
| `panda diff` | Review pending changes and conflicts; `diff --json` emits structured changes |
| `panda view <task>` | Display task metadata, description, release notes, files, and notes |
| `panda files <task>` | List task file references, stage uploads, and download files on demand |
| `panda labels` / `panda packages` | Manage project catalogs locally |
| `panda link <task>` | Print a verified Markdown link to a synced task |
| `panda assign` / `panda add-note` / `panda discard` | Assign people by name or interactively plan filtered tasks; stage task actions |
| `panda edit-note` / `panda clean` | Edit synced notes or restore the saved baseline |
| `panda completion <shell>` | Generate Bash, Zsh, or Fish completions |

Run `panda help <command>` for command-specific help. See the full
[command reference](docs/commands.md) for flags, examples, and interactive
behavior.

## Configuration and workspace

Configuration and task files live under the OS user configuration directory in
`panda-dashboard/`. Run `panda path` to print the active workspace path. See
[workspace documentation](docs/workspace.md) for the file layout, task data, and
sync behavior. Configure the API with `panda config set api-url <url>` or the
`PANDA_API_URL` environment variable; the environment variable takes precedence.

## Development

```sh
make check
go test -race ./...
```

See [development and release instructions](docs/development.md) and the
[architecture guide](docs/architecture.md). The Solutions API schema is
available in [`assets/solutions-openapi.json`](assets/solutions-openapi.json).

## License

MIT; see [`LICENSE`](LICENSE).
