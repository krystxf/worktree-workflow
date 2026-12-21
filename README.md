# wtw — Go CLI

## Install

### Homebrew

```bash
brew install krystxf/tap/wtw
```

If you installed wtw from the old `krystxf/wtw` tap, `brew update` moves it to `krystxf/tap`.

## Configuration

### Global config

Create `~/.config/worktree-workflow/config.json`:

```json
{
  "editor": "cursor",
  "auto_open_editor": true,
  "naming": {
    "worktree_dir_suffix": "--worktrees",
    "branch_separator": "--"
  }
}
```

| Field                        | Default         | Description                                               |
| ---------------------------- | --------------- | --------------------------------------------------------- |
| `editor`                     | `"cursor"`      | Command to open the worktree (e.g. `code`, `nvim`, `zed`) |
| `auto_open_editor`           | `true`          | Open editor automatically after creating a worktree       |
| `naming.worktree_dir_suffix` | `"--worktrees"` | Suffix for the parent worktree directory                  |
| `naming.branch_separator`    | `"--"`          | Separator between repo name and branch name               |

All fields are optional — missing values use the defaults above.

### Per-project config

Create `.worktree-workflow.json` in your project root:

```json
{
  "sync_ignored": true,
  "sync_excludes": ["node_modules"],
  "post_copy_hooks": ["npm install"]
}
```

| Field             | Default | Description                                              |
| ----------------- | ------- | -------------------------------------------------------- |
| `sync_ignored`    | `true`  | Sync gitignored files (`.env`, etc.) via hard links      |
| `sync_excludes`   | `[]`    | Patterns to exclude from sync                            |
| `post_copy_hooks` | `[]`    | Shell commands to run in the new worktree after creation |

## Removing worktrees

`wtw rm <branch>` removes one worktree directly.

`wtw rm` without a branch opens a picker:

| Key     | Action                                                                     |
| ------- | -------------------------------------------------------------------------- |
| `space` | Mark or unmark a worktree                                                  |
| `enter` | Remove the marked worktrees, or the highlighted worktree if none is marked |
| `/`     | Filter worktrees                                                           |
| `q`     | Quit                                                                       |

If a worktree has modified or untracked files, wtw asks before it force removes it.
When you remove several worktrees, `n` skips that worktree and `esc` stops and skips the rest.

Marks stay when you filter. If the filter hides a marked worktree, `enter` lists all marked worktrees and asks before it removes them.

## Examples

See the [`examples/`](examples/) directory:

- [`cursor-npm`](examples/cursor-npm/) — Cursor editor + `npm install`
- [`tmux`](examples/tmux/) — tmux window per worktree

### Clean synced worktrees

Run `wtw --clean` (or `wtw rm --clean`) to remove all eligible linked worktrees.
A worktree is eligible only when its HEAD exactly matches its configured remote
upstream and it has no modified, staged, untracked, or ignored files. The remote
is queried directly, so stale local tracking refs cannot authorize deletion.
This command never pushes, and local branches are retained.

The main and current worktrees, locked worktrees, detached checkouts, and branches
without a remote upstream are skipped. Ahead, behind, diverged, and remotely
deleted branches are also skipped. Prunable entries for deleted directories are skipped. Remote lookups have a
30-second deadline and disable Git terminal prompts; default SSH uses batch mode
while custom SSH transports are preserved. Remote lookup failures preserve the affected
worktree and cause a nonzero exit status; other worktrees are still checked.
`--force` does not bypass these checks. `wtw rm --clean` cannot take a branch.


## Development

### Prerequisites

- [Go](https://go.dev/dl/) 1.26+
- git
- rsync (pre-installed on macOS/Linux)

### devenv (optional)

[devenv](https://devenv.sh) provides all tools at pinned versions: Go, golangci-lint,
gofumpt, make, rsync, and goreleaser.

```bash
devenv shell   # enter the dev shell
devenv test    # run the CI checks: format, vet, lint, unit tests, e2e tests
```

With [direnv](https://direnv.net), run `direnv allow` once to load the shell on `cd`.

### Build

```bash
git clone https://github.com/krystof/worktree-workflow.git
cd worktree-workflow
go build -o wtw .
```

This produces a `wtw` binary in the current directory.

### Run locally

```bash
# Create a worktree
./wtw create feature-branch

# List worktrees (interactive picker)
./wtw ls

# Remove a worktree
./wtw rm feature-branch

# Remove worktrees interactively (space to mark several)
./wtw rm
```

### Make targets

```bash
# Build
make build

# Format code
make fmt

# Lint (requires golangci-lint)
make lint

# Clean binary
make clean
```

### E2E tests

Tests run inside a Docker container to ensure a consistent, isolated environment.

**Prerequisites:** [Docker](https://docs.docker.com/get-docker/)

```bash
make e2e-docker
```

This builds the binary inside the container, runs all tests, and prints a colored summary at the end.

### Install golangci-lint

```bash
brew install golangci-lint
```

Or see [golangci-lint.run](https://golangci-lint.run/welcome/install/) for other methods.
