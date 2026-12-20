# Relay contracts

The Protobuf package is `vks.relay.v1`. The Go module is `github.com/vilna-io/vks-proto/vks/relay`; generated bindings are imported as `github.com/vilna-io/vks-proto/vks/relay/v1` (`relayv1`). Authored schemas live in `proto/vks/relay/v1`; generated Go and gRPC bindings in `v1` change only through the [root generator](../../README.md).

## Compatibility and development

From the repository root:

```sh
mise run generate
mise run check
```

The [root compatibility policy](../../README.md#compatibility) defines baseline selection and explicit commit overrides. Release metadata checks do not replace compatibility checks.

From this module directory, `mise run test` runs the Go suite, `mise run build` compiles bindings, and `mise run check` delegates to the complete root gate. `verify` regenerates in isolation without modifying the checkout. See the [changelog](CHANGELOG.md) for versioned wire changes.

## Service and validation boundaries

`SignerRelay.Connect` is the relay RPC. Key discovery uses authenticated stream traffic: `SignerFrame.signer_bundle_request` (13) carries a nonzero raw 16-byte UUID `request_id` at field 2; `HubFrame.signer_bundle_result` (17) returns that UUID and exactly one response/error outcome. Empty lookup rosters remain representable. Applications reject duplicate identities and require complete, fingerprint-verified bundles.

`SignerSupportService.GetSupportPolicy` is a unary operation on the same TLS endpoint. It takes no credentials and returns the hub's support policy as opaque bytes with a 64-byte `identity_signature`. The bytes are the canonical support policy encoding defined by the `support` package of the [vks-core](https://github.com/vilna-io/vks-core) library. The signer verifies the signature with the hub identity key it enrolled with before it reads the policy. On `UNIMPLEMENTED` or any other error from this operation, the signer treats the policy as unavailable, keeps working and retries later. The operation never gates signing.

`SignerEnrollmentService.BeginEnrollment` and `CompleteEnrollment` use the same TLS endpoint and operation-owned request/response messages. Applications implement token parsing, credential checks, challenge reconstruction, replay handling, and gRPC error classification. Operator registration identifiers do not enter this protocol.

The schemas preserve reserved field numbers, canonical bytes, and Unix millisecond timestamps. The schema does not pin `protocol_version`: it must be greater than 0, and each receiver decides which versions it supports. Structural Protovalidate rules reject missing required identities/artifacts and malformed fixed-size bytes. They do not require a frame payload case or a defined enum value: see [Reading rules](#reading-rules). Zero epochs/counters, absent or explicitly empty error correlations, and best-effort display/backend metadata remain representable. Generated gRPC bindings do not install validation: adapters must run it before application dispatch. Structural validity alone does not authenticate a signed artifact.

## Handshake and replay resistance

The signer speaks first. Before sending `SignerHello`, it increments and durably persists `session_generation`. The hello carries `signer_id`, `hub_id`, that generation, `protocol_version`, `sent_at_unix_ms`, an `identity_signature` over canonical `SignerHelloBody`, and a fresh 32-byte challenge in `hub_nonce`. It also announces `release_version` (`MAJOR.MINOR.PATCH`, no `v` prefix or suffix) and `capabilities`, the optional behaviours its build implements.

The Hub validates the signer against its catalogue, its own Hub identity, the protocol version, signature, timestamp skew window, and generation. It durably records the accepted generation before answering. An equal or lower generation produces `SESSION_PREEMPTED` without changing state; a strictly newer generation preempts the older stream.

The hub answers with one of two frames. `HubHello` carries `hub_release_version` and `support`, a `SupportStatus` for the signer's release:

- `state` is `SUPPORTED` or `UPDATE_AVAILABLE`. `SUPPORT_STATE_UNSPECIFIED` is never sent.
- `latest_release` is the newest release the hub's policy knows, or the signer's own release when that is newer. It is never older than the release the signer announced. A release on a line newer than every line the policy lists is accepted as supported, and `latest_release` is then the signer's own release.
- `supported_until_unix_ms` is the end of support for the signer's release. 0 means no deadline.
- `update_required` is set when the hub asks the signer to update.
- `reason` is machine-readable. It is empty unless `update_required` is set, and then it is `patch_required`: a mandatory patch is announced and not yet enforced. `supported_until_unix_ms` is the moment it becomes enforced, or the line's end of support if that comes first. A release whose line only has an end-of-support date carries the date and `detail`, and no reason. The hub may send other values later. A signer displays any non-empty reason it receives without depending on `update_required`.
- `detail` is a human-readable explanation for operators.

`HubHello` binds the intended `signer_id`, `hub_id`, protocol version, timestamp, and `nonce` equal byte-for-byte to the signer's challenge, signed over canonical `HubHelloBody`. The signer rejects a different nonce, identities inconsistent with its pinned pairing, or a timestamp outside the skew window. The signer reads `support` as information for its operator. Replay resistance depends on the durable increasing generation, single-use signer-issued challenge, and signed timestamps checked against the fixed window.

The hub may instead send a signed `UpdateRequired` when it does not serve the signer's release. `UpdateRequired` replaces `HubHello` and the hub then closes the stream. It carries the nonce of the refused hello, `minimum_release`, a reason and detail. `minimum_release` is the minimum release this signer has to run to be served. It is always on the signer's own minor line or a newer one, and it is never `0.0.0`. `reason` is one of:

- `line_expired`: the signer's minor line is past its end of support.
- `line_unknown`: the hub's policy does not list the signer's minor line, and the line is older than the newest listed line.
- `patch_required`: the line is supported, but the signer's patch is below a mandatory patch whose enforcement time has passed.

The set may grow.

Before it acts on a refusal, the signer verifies its identity signature with the hub identity key it enrolled with. It checks that `hello_nonce` equals the nonce it sent, and that `signer_id` and `hub_id` are its own pairing. An unverified refusal is not evidence that the hub refuses the signer. The signer shows a verified refusal to its operator as "update required" and does not treat it as an unavailable hub.

The `reason` values of `SupportStatus` and `UpdateRequired` may grow. A reader displays a value it does not know as is.

A hello with a protocol version the hub does not speak is not answered with `UpdateRequired`. The hub sends `ProtocolError` with `PROTOCOL_ERROR_CODE_UNSUPPORTED_PROTOCOL`.

Until the hello exchange completes, the only frames accepted are `SignerHello` from the signer and `HubHello`, `UpdateRequired` or `ProtocolError` from the hub. Any other frame, including one with no recognised payload, ends the attempt. The `UNSUPPORTED_MESSAGE` answer applies only after the handshake. `UpdateRequired` is valid only as the answer to a hello. It stays the permanent form of a release refusal, because an older signer cannot decode a successor.

## Version, capabilities and support data

Release version, capabilities and support status describe a build for compatibility decisions. They are not an authorization. A receiver must not grant access, skip a signature check or relax a validation rule because a peer announced a release or a capability. A signer is admitted by its catalogue entry and signed identity, as before.

A reader keeps well-formed capability names and release strings it has never seen; only malformed strings fail validation. A signer release newer than the hub's policy knows is not an error: the signer may update before the hub does.

## Reading rules

The schema only grows. Fields, frame cases, enum values and operations are added; existing numbers are not reused or repurposed. A reader therefore keeps what it does not know:

- After the handshake, a frame whose payload case the receiver does not recognise decodes with an empty payload and passes validation. The receiver answers `PROTOCOL_ERROR_CODE_UNSUPPORTED_MESSAGE` and keeps the session. It does not close the stream or treat the frame as a protocol violation.
- A receiver never answers a `ProtocolError` with a `ProtocolError`. After the handshake, it logs a `ProtocolError` code it does not know and keeps the session. A `ProtocolError` received before the hello exchange completes ends the attempt, whatever its code.
- An enum value the receiver does not recognise is read as unknown. This covers `SupportState`, `SignerNameStatus`, `ProtocolErrorCode` and `SignerBundleError`. Where a value decides whether to sign, unknown means refusing that operation only. The session continues.
- Unknown fields are preserved by the Protobuf runtime.
- `ProtocolError.code` and `SignerBundleResult.error` still reject 0 (unspecified).
- `SignerBundleResult.outcome` may be empty. An empty outcome means the lookup failed in a way this reader does not know. The signer treats the request as failed and may request again.
- A field may be added additively only outside a signed body. A new signed field changes the body layout, which an older peer cannot verify, so it needs a new `protocol_version`.

## Signed identities and unsigned metadata

The canonical encodings of the signed bodies are defined by the [vks-core](https://github.com/vilna-io/vks-core) library. Besides the identity and session fields described above, the bodies sign these fields:

- `SignerHelloBody` signs `SignerHello.release_version` and `capabilities`. Capabilities are signed in the order sent, and that order must be strictly ascending by byte order. The schema only checks that they are unique. The receiver refuses a hello whose list is not ascending.
- `HubHelloBody` signs `HubHello.hub_release_version` and all six `SupportStatus` fields: `state`, `latest_release`, `supported_until_unix_ms`, `update_required`, `reason` and `detail`.
- `UpdateRequired` is a signed body of its own. It signs `hub_id`, `signer_id`, `hello_nonce`, `minimum_release`, `reason`, `detail` and `sent_at_unix_ms`.

`SignerHello.backend_descriptors` (field 12) reports all supported MPC backends through `suite`, `curve`, `backend`, and `version`. This diagnostic array is unsigned and outside `SignerHelloBody`. Each hello replaces the previous array rather than merging or accumulating entries. Participants must announce a backend supporting the account's address format before a DKG attempt is created. `HubHello` does not acknowledge these descriptors. The signed DKG attestation checked against the manifest remains the binding cryptographic check; metadata cannot substitute for it. The former singular descriptor field 10 is reserved, not reused.

`SignerHello.name` (field 11) is unsigned display metadata outside `SignerHelloBody`. The authenticated session identifies its sender, but the name carries no authentication authority. `HubHello.signer_name` (field 8) returns the catalogue name, or empty if none is held; `signer_name_status` (field 9) reports unspecified, accepted, or conflict; a receiver reads other values as unknown. A case-insensitive conflict with another enrolled signer's name leaves the existing catalogue entry unchanged. Enrollment, DKG, and signing decisions must not depend on display names.

## Acknowledgements and lifecycle controls

`RelayStored` and `RelayAccepted` carry `message_id` and `attempt_id` at fields 1 and 2. Their frame cases remain `HubFrame.relay_stored = 12` and `SignerFrame.relay_accepted = 12`. Storage and admission acknowledgements have distinct meanings; a generic acknowledgement must not replace them.

`AccountClosed` announces that a non-active account is failed, expired, or aborted. It carries `account_id`, `account_manifest_hash` (ASCII `sha256:<lowercase hex>`), and `reason`, without a close timestamp. Repeated announcements for an already terminal account are idempotent and answered with silence. Closing an active account, or control that would advance a terminal account, produces `PROTOCOL_ERROR_CODE_ACCOUNT_STATE_INVALID`.

`CeremonyAbort` announces that one DKG, activation, or signing attempt has ended. It carries only `attempt_id`, `account_id`, and `account_manifest_hash`; the signer records its own terminal reason. The announcement is idempotent, derived from committed state, and repeated only until that attempt's deadline. `ActivationRequest.attempt_deadline_unix_ms` is the activation attempt's own deadline, not the parent account-manifest window.

`PROTOCOL_ERROR_CODE_INTENT_INVALID` is a terminal refusal of an announced intent invalid for the account's chain family. Redelivery must not trigger further signing work.

Upgrade receivers before sending newly introduced frame cases such as `account_closed`, `ceremony_abort` or `update_required`: FILE compatibility alone does not guarantee that an older application can map and process an unknown oneof payload. A receiver built to the reading rules above answers an unknown case with `PROTOCOL_ERROR_CODE_UNSUPPORTED_MESSAGE`; an older one may still fail on it.
