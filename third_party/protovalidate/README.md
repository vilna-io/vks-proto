# Pinned validation annotations

Source: https://github.com/bufbuild/protovalidate/tree/v1.2.2/proto/protovalidate

Version: `v1.2.2`. License: Apache-2.0, retained in LICENSE.

`buf/validate/validate.proto` SHA-256:
`a1dc1163ebac930b3b070655b91f2bc78df8b4aea940021661fe5ec7904a7b88`.

This is the unmodified upstream annotation schema. It retains its upstream syntax and
Go import identity; Vilna's Edition 2024/style rules apply only to first-party schemas.
The root Buf workspace resolves this local module without BSR or remote generators.
Do not format or hand-edit the vendored source; replace it together with provenance and
license when upgrading. Review new rule definitions against the pinned Go validator.

Runtime annotation bindings and the test validator are pinned by vks/relay/go.mod and vks/relay/go.sum.
The test corpus in vks/relay/v1 validates the compiled generated descriptors. Go modules use the configured Go proxy/cache; no Buf
Schema Registry or remote code generator is needed to build the schema workspace.
