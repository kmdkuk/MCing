---
related:
  - api/
  - cmd/
  - internal/
  - pkg/
update_when: a repo-wide Go convention changes
---

# Go style

Conventions for all hand-written Go code. golangci-lint enforces only part of them, so apply the rest when writing and reviewing.

## Return early and keep nesting shallow

Handle the case that ends the function first and return. Invert the condition instead of putting an `if` inside an `if`, so that the main path stays at the left.

`reconcileSuspendedCondition` in `internal/controller/minecraft_suspend.go` once ended like this:

```go
if meta.SetStatusCondition(&mc.Status.Conditions, cond) {
	if err := r.Status().Patch(ctx, mc, patch); err != nil {
		return err
	}
}
return nil
```

Inverting the condition removes the nesting:

```go
if !meta.SetStatusCondition(&mc.Status.Conditions, cond) {
	return nil
}
return r.Status().Patch(ctx, mc, patch)
```

When work is still left after the nested block, an early return would skip it. Extract the block into a function that can return early, as `suspendedPodExists` does in the same file.

Do not restructure idiomatic guards, such as an `apierrors.IsNotFound(err)` check inside `if err != nil`.

## Use one result variable at the end of `Reconcile`

When the last steps of `Reconcile` only decide which `ctrl.Result` to return, set one variable and return once. Several successful returns are easy to get out of step when a step is added before only one of them.

```go
result := ctrl.Result{}
if waiting {
	result.RequeueAfter = interval
}
log.Info("finish reconciliation")
return result, nil
```

Returning early on an error, or when the remaining steps must not run, is still right.

## What lint checks

The settings are in `.golangci.yml`.

| Linter | Reports |
| ------ | ------- |
| `revive` `early-return` | `if c { ... } else { ...; return }`, where the condition can be inverted |
| `nestif` with `min-complexity: 4` | Blocks with much nesting |

Neither reports the `reconcileSuspendedCondition` example. Only `nestif` with `min-complexity: 1` does, and it was rejected because most of its reports were idiomatic code.

## When to use `//nolint:nestif`

Try an early return or a function first. Suppress the report when the nested block is one cohesive step and splitting it would only move the nesting or pass many values around. Always give the reason, which `nolintlint` requires.

The example is `internal/controller/minecraft_configmap.go:120`, where the block that generates `lazymc.toml` reads optional server properties with a default for each. Its complexity is 7, so the directive is needed.
