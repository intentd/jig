# Changelog

Notable changes to jig. It is before 1.0, so a minor version may change fields and defaults. **Changed** lists each one that can break an existing setup.

## Unreleased

## v0.2.3

### Fixed

- On kind, an image with no `build` is no longer loaded when every node already has it: a suite's images are loaded once, and a rerun on the same cluster skips them.
