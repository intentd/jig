# Changelog

Notable changes to jig. It is before 1.0, so a minor version may change fields and defaults. **Changed** lists each one that can break an existing setup.

## Unreleased

## v0.2.4

### Changed

- Cleanup deletes each applied object once, however many manifests applied it.
- A waiting check no longer prints the same failure on every poll when only its long output differs.

### Fixed
- Deleting from a file passes `-n` when a namespace is given.
- A YAML alias works in an apply entry, an import and other entries, when its anchor is elsewhere in the file.

### Added

- `namespace:` on an apply entry, for objects that name none; cleanup deletes them from it.
- A check's `after:` resolves `${NAME}` and `${{ env.NAME }}`, so jigs with different step names can share checks.
- `capture: NAME` on a `kubectl.get` entry, beside `jsonPath`, `jq`, `yq` or `field`, saves the selected value without a `json:` list.
- `capture: NAME` on a `kubectl.port-forward` entry saves the response, such as a sign-in token, for later checks.
- `capture: NAME` on a `kubectl.exec` entry saves the command's output for later checks.
- `stdin: ./file` on a `kubectl.exec` entry sends a file to the command, such as a script to `python -`.
- The Markdown and JSON reports list each imported suite's result and time at the top; in JSON under `suites`.
- `jig run --verbose`. Without it, a long failure, such as one carrying a database dump, is now cut to its start and end in the terminal; the report still has all of it.
- `generated: true` on an apply entry, for a manifest written during the run, such as one an earlier step renders. Checking the jig doesn't require the file, it must exist when it is applied, and cleanup deletes from a copy of what was applied.

## v0.2.3

### Fixed

- On kind, an image with no `build` is no longer loaded when every node already has it: a suite's images are loaded once, and a rerun on the same cluster skips them.
