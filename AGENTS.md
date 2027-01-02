# Setup and checks

- Setup, once per clone or worktree: `make setup`. Orca runs it for new worktrees through `orca.yaml`
- Before finishing, always: `make test`. It regenerates code, formats, lints and tests, so it rewrites files
- Changed `api/`, kubebuilder markers or `pkg/proto/agentrpc.proto`: `make manifests generate apidoc proto helm-chart`, and include the updated files in your change. `make check-generate` is for CI; it fails whenever there are uncommitted changes, so run it locally only after committing
- Changed `docs/product/`, `docs/book.toml` or `docs/theme/`: `make book`

# Docs

- For a change that spans several files, read the pages you need from [docs/ai/README.md](docs/ai/README.md). For a change in one file, read the code
- Before changing the design, read the related decisions in [docs/adr/](docs/adr/)
- Update `docs/ai/` and `docs/product/` in the same change by following [Updating](docs/ai/README.md#updating)
- `docs/human/` is for people and may be outdated. Update it only when asked, by following [docs/human/README.md](docs/human/README.md)

# Pull requests

- Label a pull request `breaking-change` when users have to act on it, for example when it removes or renames a field of the `Minecraft` CRD or a flag of `kubectl mcing`, changes a default so that an existing resource behaves differently, or makes an upgrade need a manual step. The label makes the next release a minor one and puts the pull request under `Breaking Changes` in the release notes
- `enhancement` does not raise the version: a new feature that keeps compatibility is released as a patch. See [Choosing the version](docs/human/release.md#choosing-the-version)

# Rules

- Write docs, code comments, commits and PRs in English
- When writing Go, even in one file, follow [Go style](docs/ai/go-style.md)
- Do not edit generated files by hand or read them in full. See the list in [Generated files](docs/ai/codegen.md)
- If a Git hook fails, fix the cause (for example `PATH`). Do not skip it with `--no-verify`
- Install tools with aqua (`aqua.yaml`)
