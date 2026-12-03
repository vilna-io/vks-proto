# vks-proto

[Apache-2.0 license](LICENSE) · [Security reporting](SECURITY.md)

Protobuf contracts and generated Go bindings for the VKS signer relay and enrollment services. The Go module is `github.com/vilna-io/vks-proto/vks/relay`; schemas are in `vks/relay/proto`.

## Development

Install [mise](https://mise.jdx.dev/), then run from this directory:

```sh
mise install
mise run generate
mise run check
```

`generate` owns all generated Go files. `verify` regenerates in an isolated temporary workspace and detects drift without modifying the checkout. `lint` checks schema formatting and Buf rules; `test` runs the Go contract and compatibility probes. The leaf directory also supports `mise run test`, `mise run build`, and `mise run check`.

## Compatibility

The relay module retains Go 1.27.2 as its consumer minimum; owner checks use
the pinned Go 1.27.4 toolchain. Keep the protobuf and gRPC generator pins aligned
with the generated bindings' runtime requirements. After dependency changes,
run root `mise run generate`, then `mise run check`; qualify the published
dependency graph with `GOWORK=off`.

`breaking` compares against the latest `vks/relay/v*` release tag, or the initial commit before the first release. Both paths run the same compatibility check. Fetch the full history and tags when using a shallow clone.

Set `BASELINE_REF` to a full, lowercase commit SHA to compare against another locally available commit. A missing requested commit is an error. `release:check` validates release metadata separately; it does not replace the breaking-change check. No local task publishes or creates tags.

Preserve field numbers, reserved fields, validation constraints, authentication requirements, and canonical byte representations. Change authored schemas and regenerate rather than editing bindings. Contract tests include validation boundary fixtures and structural/authentication constraints. See [cryptographic requirements](docs/reference/cryptographic-requirements.md).

## Release qualification

Qualification requires a clean checkout, including untracked files, and rejects
source changes during checks. It reports the commit captured before checks.

The release unit is `vks/relay`, not the generated `vks/relay/v1` package.
With the pinned tools installed and the baseline commit available locally, run:

```sh
VERSION=v0.1.0 mise run release:qualify
```

This runs the existing generation, test, lint, breaking-change and release-metadata
gates without creating a tag. It rejects an existing candidate tag. Set
`BASELINE_REF` to override the default baseline; fetch that full commit SHA first.
A missing requested baseline remains fatal.

The manual **Release** workflow qualifies the dispatch commit (`github.sha`).
Publication defaults to false. Only a successful qualification on the default
branch can enable its separate write-permission job, which creates
`vks/relay/<version>` at that same commit. Existing tags are never overwritten;
no source is regenerated or committed during publication. Module source is the
release artifact, so publication does not rebuild it. Contract versions are
independent of the candidate Go module version. The manual **Check** workflow
also accepts an optional baseline SHA; pull-request path selection is unchanged.


## Contributions

Open an issue to discuss contract changes, then submit a pull request with behavioral regression coverage and the checks above. Do not include credentials, enrollment tokens, key material, or sensitive payloads in issues, logs, or test artifacts. Report suspected vulnerabilities confidentially as described in [SECURITY.md](SECURITY.md), not in public issues. Vendored dependencies retain their own notices under `third_party/`.
