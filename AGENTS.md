# Setup and checks

- Setup, once per clone or worktree: `make setup`. Orca runs it for new worktrees through `orca.yaml`
- Before finishing, always: `make test`. It regenerates code, formats, lints and tests, so it rewrites files
- `make test` can block at golangci-lint while another worktree or repository on the machine is linting. The wait is expected, not a hang, so let it finish
- Changed `api/`, kubebuilder markers or `pkg/proto/agentrpc.proto`: `make manifests generate apidoc proto helm-chart`, and include the updated files in your change. `make check-generate` is for CI; it fails whenever there are uncommitted changes, so run it locally only after committing
- Changed `docs/product/`, `docs/book.toml` or `docs/theme/`: `make book`

# Docs

- For a change that spans several files, read the pages you need from [docs/ai/README.md](docs/ai/README.md). For a change in one file, read the code
- Before changing the design, read the related decisions in [docs/adr/](docs/adr/)
- Update `docs/ai/` and `docs/product/` in the same change by following [Updating](docs/ai/README.md#updating)
- `docs/human/` is for people and may be outdated. Update it only when asked, by following [docs/human/README.md](docs/human/README.md)

# Rules

- Write docs, code comments, commits and PRs in English
- Do not edit generated files by hand or read them in full. See the list in [Generated files](docs/ai/codegen.md)
- If a Git hook fails, fix the cause (for example `PATH`). Do not skip it with `--no-verify`
- Install tools with aqua (`aqua.yaml`)
