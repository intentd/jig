# Changelog

Notable changes to jig. It is before 1.0, so a minor version may change fields and defaults. **Changed** lists each one that can break an existing setup.

## Unreleased

## v0.2.4

### Fixed

- Deleting from a file passes `-n` when a namespace is given.
- A YAML alias works in an apply entry, an import and other entries, when its anchor is elsewhere in the file.

### Added

- `namespace:` on an apply entry, for objects that name none; cleanup deletes them from it.
- A check's `after:` resolves `${NAME}` and `${{ env.NAME }}`, so jigs with different step names can share checks.
- `capture: NAME` on a `kubectl.exec` entry saves the command's output for later checks.
- `stdin: ./file` on a `kubectl.exec` entry sends a file to the command, such as a script to `python -`.
- `capture: NAME` on a `kubectl.port-forward` entry saves the response, such as a sign-in token, for later checks.
- The Markdown and JSON reports list each imported suite's result and time at the top; in JSON under `suites`.
- `generated: true` on an apply entry, for a manifest written during the run, such as one an earlier step renders. Checking the jig doesn't require the file, it must exist when it is applied, and cleanup deletes from a copy of what was applied.

## v0.2.3

### Fixed

- On kind, an image with no `build` is no longer loaded when every node already has it: a suite's images are loaded once, and a rerun on the same cluster skips them.
