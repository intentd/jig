# Contributing

jig is small on purpose: Compose's simplicity, on the Kubernetes your app runs on. A change fits when it keeps a jig file short and easy to read, and uses what Kubernetes and its tools already do.

- **Start with an issue** for a new field, command or flag, so we can agree it belongs.
- **A fix comes with a test** that shows the case. `make test` and `make vet` must pass; `make examples` when what a run does changes.
- **Docs move with behavior:** update the page under `docs/`, and add a line to `CHANGELOG.md` under *Unreleased*, marking a breaking change.

Report vulnerabilities privately: see [SECURITY.md](SECURITY.md).
