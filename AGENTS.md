Read [docs/README.md](docs/README.md) first, then only the pages you need.

# Before finishing

- Always: `make test`. It regenerates code, formats, lints and tests, so it may rewrite files
- Changed `api/`, kubebuilder markers or `pkg/proto/agentrpc.proto`: `make manifests generate apidoc proto`, and include the updated files in your change. `make check-generate` is for CI; it fails whenever there are uncommitted changes, so run it locally only after committing
- Changed `docs/product/`, `docs/book.toml` or `docs/theme/`: `make book`
- Update outdated docs by following [Updating the docs](docs/README.md#updating-the-docs)

# Rules

- Write docs, code comments, commits and PRs in English
- Do not edit generated files by hand or read them in full. See the list in [Generated files](docs/dev/codegen.md)
- Keep hand-written Go files to about 300 lines. Split larger ones by resource or feature within the same package
- Install tools with aqua (`aqua.yaml`)
