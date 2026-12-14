# Guides for developers

Procedures for people working on MCing. For the user documentation, see <https://kmdk.uk/MCing>.

1. [Development environment](setup.md): set up a clone and run MCing locally with Tilt
2. [Release procedure](release.md): versioning and release PRs

## Updating

Do this when asked and before a release.

1. `git fetch`
2. For each page, run `git log <synced>..origin/main -- <related>`, and check only the pages with changes against the code. If the `synced` commit is not found, check the whole page
3. Fix what is outdated, and set `synced` of each checked page to the result of `git merge-base origin/main HEAD`
