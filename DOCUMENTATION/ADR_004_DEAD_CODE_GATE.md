# ADR 004: the dead-code gate must be per method, not per type

Status: accepted. The gate is fixed; the backlog it revealed is being cleared.

## Context

`apps/api/cmd/verify` runs a "no new dead code" gate. It loads the internal
packages and command binaries with full type information, collects every
package-level declaration and every method of an internal type, and fails when a
declaration is never referenced. Known offenders are frozen in
`apps/api/config/deadcode-baseline.json` (`make deadcode-baseline`), so the gate
is a ratchet rather than a one-off cleanup.

The privacy phase 2 review found sixteen uncalled methods on
`*device.Service` and one unrouted handler (`ListHandler.CountByOrganization`).
The gate reported none of them.

## Root cause 1: the interface exemption was keyed by type

The gate exempted a method when its receiver type satisfied an interface the
program mentions:

```go
ifaceImpl: ifaceImpl[namedKey(named)]        // type key
...
if used[id] || allowed[id] || d.ifaceImpl { continue }
```

`*device.Service` has `GetDevice(ctx, id) (*device.Device, error)`, which
satisfies the updates package's one-method device lookup. That single match
marked the **whole type** as dynamically dispatched, so every method on it —
`CountByOrganization`, `GetDeviceDetail`, `DeregisterDevice`, `ListByUser` and
the rest — was exempt. A type with one interface method silently shields every
other method it has.

## Root cause 2: the baseline froze the one that was reported

`ListHandler.CountByOrganization` was caught once and then written into
`config/deadcode-baseline.json`. After that the gate was green by construction.
Freezing is the intended mechanism for known debt, but it means a frozen
declaration is never revisited unless someone removes the entry.

## Root cause 3: liveness is "referenced anywhere", not reachability

`collectUses` records every identifier and selector reference in the loaded
packages. A dead function called only by another dead function therefore counts
as used, so a dead cluster keeps itself alive. This is weaker than a call graph
from `main`, but it is cheap and was good enough before the type-level exemption
hid the clusters.

## The fix

The exemption is now per method: for each referenced interface an internal type
implements, only the methods that interface actually declares are marked live,
resolved with `types.LookupFieldOrMethod` so promoted methods are handled:

```go
for i := 0; i < iface.NumMethods(); i++ {
        method := iface.Method(i)
        impl, index, _ := types.LookupFieldOrMethod(named, true, method.Pkg(), method.Name())
        if index != nil {
                out[methodKey(fn.Pkg().Path(), fn)] = true
        }
}
```

The `deadDecl.ifaceImpl` field and the type-keyed map are gone.

## What the fixed gate reports

133 unreferenced declarations: 68 in `internal/domain`, 35 in
`internal/application`, 16 in `internal/infrastructure`, 7 in `internal/audit`,
6 in `internal/ws`, 1 in `internal/deploy`. They are real: the compiler and the
test suite are the safety net when they are deleted.

They are now frozen in `apps/api/config/deadcode-baseline.json` (354 entries,
including older debt) so the gate stays a ratchet while the backlog is cleared.
The privacy phase 2 review already deleted its own share: sixteen uncalled
`device.Service` methods, their two helpers, and the unrouted
`ListHandler.CountByOrganization`.

## Two gates, because they see different things

The repo gate is cheap, type-aware and good at method liveness, but it is
reference-based and cannot see stdlib dynamic dispatch. `deadcode` computes
reachability from the command's entry points (plus tests with `-test`) and is
sound for `errors.Is`, `driver.Valuer`, `fmt.Stringer` and friends, but it is a
whole-program analysis and cannot run on a per-package basis.

Both now run in CI (`structural-verify` in `.github/workflows/ci.yml`):

- `go run ./cmd/verify` runs the repo gate against
  `apps/api/config/deadcode-baseline.json`.
- `make deadcode-native` (and the CI step "Native dead code (x/tools)") runs
  `deadcode` pinned at `v0.54.0` against
  `apps/api/config/native-deadcode-baseline.txt` through
  `tooling/check_native_deadcode.py`. Only **new** unreachable functions fail the
  build; stale baseline entries are reported so they get removed.

The native baseline currently holds 432 entries. It is keyed by
`"<file>: <symbol>"`, so moving code does not churn it. Regenerate it with
`make deadcode-native-baseline` only when a new finding has been triaged as
debt.

## Known false-positive class before the backlog can be enforced

Methods that exist only for stdlib dynamic dispatch are not visible as interface
implementations, because the interface is an anonymous literal inside a
dependency: `errors.Is` (`Is(error) bool`), `errors.Unwrap`, `driver.Valuer` and
`sql.Scanner`, `fmt.Stringer`, the JSON/Text/Binary marshallers. The fixed gate
currently reports at least one of these (`DeviceOwnedError.Is`). An allowlist
keyed by method name and signature is required before the gate can be a hard
failure.

## Plan

1. Add the stdlib hook allowlist (name + signature) to the repo gate, or drop its
   interface exemption in favour of the native gate for that class.
2. Triage the backlog in package-sized batches, starting with the repo gate's 133:
   delete what is dead, justify what is kept by adding a real call site.
3. Remove each baseline entry as its batch lands; run
   `make deadcode-native-baseline` so stale native entries disappear too.
4. When both baselines are empty, delete them and make both gates hard failures
   with no escape hatch.
