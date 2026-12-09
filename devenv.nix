{ pkgs, ... }:

let
  # Keep this in sync with the `go` directive in go.mod (CI reads it from there).
  go = pkgs.go_1_26;
in
{
  # https://devenv.sh/packages/
  # Go is added as a plain package instead of `languages.go`, which puts GOPATH
  # inside .devenv/ in the repo; `gofumpt -l .` would then scan the module cache.
  packages = [
    go
    pkgs.git
    pkgs.rsync # wtw syncs gitignored files into new worktrees with rsync
    pkgs.gnumake
    pkgs.golangci-lint
    pkgs.gofumpt
    pkgs.goreleaser
  ];

  # Use the Go from this shell; never download a different toolchain.
  env.GOTOOLCHAIN = "local";

  # https://devenv.sh/basics/
  enterShell = ''
    echo "wtw dev shell: $(go version)"
    echo "Run 'make build', 'make lint', 'make fmt', or 'devenv test'."
  '';

  # https://devenv.sh/tests/
  # `devenv test` mirrors the CI checks: format, vet, lint, unit tests, and e2e tests.
  enterTest = ''
    set -euo pipefail
    unformatted="$(gofumpt -l .)"
    if [ -n "$unformatted" ]; then
      echo "$unformatted"
      echo "Files not formatted. Run 'make fmt'"
      exit 1
    fi
    go vet ./...
    golangci-lint run ./...
    go test ./internal/...
    make e2e
  '';
}
