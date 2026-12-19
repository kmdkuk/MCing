"""PreToolUse hook: stop edits of generated files.

Exit code 2 blocks the tool call and shows stderr to Claude. Keep the list in
line with the table in docs/ai/codegen.md.
"""

import json
import os
import re
import subprocess
import sys

API = "api/v1alpha1/minecraft_types.go"
PROTO = "pkg/proto/agentrpc.proto"

# (path pattern, source, make target)
GENERATED = [
    (r"config/crd/bases/[^/]+\.yaml", API, "manifests"),
    (r"config/rbac/role\.yaml", "the +kubebuilder:rbac markers in internal/controller/", "manifests"),
    (r"config/webhook/manifests\.yaml", "the +kubebuilder:webhook markers in api/v1alpha1/", "manifests"),
    (r"api/v1alpha1/zz_generated\.deepcopy\.go", "the types in api/v1alpha1/", "generate"),
    (r"docs/product/crd_minecraft\.md", API, "apidoc"),
    (r"pkg/proto/[^/]+\.pb\.go", PROTO, "proto"),
    (r"docs/product/agentrpc\.md", PROTO, "proto"),
    (r"charts/mcing/files/generated/[^/]+\.yaml", "the manifests in config/", "helm-chart"),
]


def rev_parse(directory, option):
    """Return the output of git rev-parse, or None outside a repository."""
    result = subprocess.run(
        ["git", "-C", directory, "rev-parse", "--path-format=absolute", option],
        capture_output=True,
        text=True,
        check=False,
    )
    return os.path.realpath(result.stdout.strip()) if result.returncode == 0 else None


def main():
    file_path = json.load(sys.stdin).get("tool_input", {}).get("file_path")
    if not file_path:
        return 0
    file_path = os.path.realpath(file_path)

    # The file, and its directory, may not exist yet.
    directory = os.path.dirname(file_path)
    while not os.path.isdir(directory):
        parent = os.path.dirname(directory)
        if parent == directory:
            return 0
        directory = parent

    # Only this repository, including its other worktrees.
    common = rev_parse(directory, "--git-common-dir")
    if common is None or common != rev_parse(os.path.dirname(__file__), "--git-common-dir"):
        return 0
    root = rev_parse(directory, "--show-toplevel")
    if root is None:
        return 0

    relative = os.path.relpath(file_path, root).replace(os.sep, "/")
    for pattern, source, target in GENERATED:
        if re.fullmatch(pattern, relative):
            print(
                f"{relative} is generated. Do not edit it by hand. "
                f"Change {source} and run `make {target}`. See docs/ai/codegen.md.",
                file=sys.stderr,
            )
            return 2
    return 0


if __name__ == "__main__":
    sys.exit(main())
