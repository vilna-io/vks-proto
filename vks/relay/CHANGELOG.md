# Changelog

All notable changes to the relay contract will be documented in this file.

The format follows Keep a Changelog.

## [Unreleased]

The first version of the relay contract, protocol 1. Every message and enum is numbered
from 1 (enums from 0) without gaps. See the [README](README.md) for each frame's sender,
the receiver's duties and the answer table.

### Services

- `SignerRelay.Connect`: one bidirectional stream of `SignerFrame` (node to hub) and
  `HubFrame` (hub to node).
- `SignerEnrollmentService.BeginEnrollment` and `CompleteEnrollment`: unary enrollment on
  the same TLS endpoint.
- `SignerSupportService.GetSupportPolicy`: the hub's signed support policy as opaque
  bytes; it takes no credentials and never gates signing.

### Node-to-hub frames

`SignerFrame`: `signer_hello` (1), `heartbeat` (2), `vault_acceptance` (3), `mpc_relay`
(4), `activation_attestation` (5), `certificate_acceptance` (6), `transaction_approval`
(7), `protocol_error` (8), `transaction_result` (9), `relay_accepted` (10),
`signer_bundle_request` (11), `key_attestation` (12), `vault_conflict_report` (13),
`vault_lineage_request` (14) and `answer` (15).

- `SignerHello` carries the fields of the signed `SignerHelloBody`, the release as
  `MAJOR.MINOR.PATCH` and capabilities (the network families, `family.<family>.v1`; at
  most 64, unique, strictly ascending), plus unsigned metadata: a display name of at
  most 256 bytes and one to eight `SignerBackendDescriptor`s, each a required suite with
  informational backend and version text.
- `KeyAttestation` carries a seat holder's signed statement about the account key it
  holds a share of, with the public part of its share and the signing library's session
  id.
- `ActivationAttestation` carries the self-test result; the result party adds the quorum
  signature, at most 256 bytes.
- `CertificateAcceptance` carries a holder's signed acceptance of a certificate, exactly
  206 canonical bytes.

### Hub-to-node frames

`HubFrame`: `hub_hello` (1), `heartbeat` (2), `vault_invitation` (3), `account_manifest`
(4), `mpc_relay` (5), `activation_request` (6), `account_certificate` (7),
`protocol_error` (8), `relay_stored` (9), `transaction_decision_request` (10),
`signing_attempt_request` (11), `account_closed` (12), `ceremony_abort` (13),
`signer_bundle_result` (14), `update_required` (15), `vault_revision_notice` (16) and
`vault_lineage` (17).

- `HubHello` carries the fields of the signed `HubHelloBody`, the hub's release and a
  `SupportStatus` for the node's release; `UpdateRequired` is the signed refusal of a
  release the hub does not serve.
- `AccountManifest` starts a key generation (key epoch 0) or a change of access (key
  epoch above 0) with the exact canonical core manifest, `base_key_epoch`, at most five
  `spent_epoch_proofs` and, for a change of access, the set T in `quorum_signer_ids`
  (one to five ids, strictly ascending). CEL rules `base_key_epoch_below_key_epoch`,
  `spent_epoch_proofs_only_for_change` and `quorum_signer_ids_only_for_change`.
- `ActivationRequest` and `SigningAttemptRequest` carry a unique, strictly ascending
  quorum of one to five ids.
- `AccountCertificate` carries a draft or a final certificate with up to five
  acceptances. `AccountClosed` ends an account that never became active;
  `CeremonyAbort` ends one session.
- `VaultInvitation`, `VaultRevisionNotice` (outcomes `accepted_by_all`, `rejected`,
  `expired_incomplete`, `client_stopped`, `proposed`) and `VaultLineage` (1 to 64
  versions) carry vault versions and their signed decisions.

### Both directions

- `Heartbeat`, `RelayEnvelope` (routing projections of a signed and encrypted core
  envelope; suite at most 64 bytes), `RelayStored` and `RelayAccepted`.
- `ProtocolError` reports a failure of the stream only: `ProtocolErrorCode`
  `CONTROL_OVERLOAD` (1), `ENVELOPE_REPLAY` (2), `INVALID_ENVELOPE` (3),
  `SESSION_PREEMPTED` (4), `UNSUPPORTED_PROTOCOL` (5), `IDENTITY_MISMATCH` (6) and
  `UNSUPPORTED_MESSAGE` (7), a message of at most 256 bytes, and optional attempt id,
  message id and session generation.

### Node answers

- `SignerAnswer` names a subject (`vault_version`, `attempt`, `certificate`, `intent`,
  `account`) and one outcome: `not_yet` with a `NotYetReason` (`VAULT_VERSION_BEHIND`,
  `ACCOUNT_STATE_BEHIND`, `WINDOW_LIMIT`, `VERSION_UNDECIDED`), `refused` with a
  `RefusalReason` (`NOT_PARTICIPANT`, `NO_SHARE`, `ACCOUNT_LIMIT`, `CHECK_FAILED`,
  `VERSION_LEFT`, `ATTEMPT_FAILED`), or `stored` with a signed `CertificateStored` of
  exactly 134 canonical bytes, allowed only for a certificate subject
  (`answer.stored_names_certificate`). Both reason sets are closed.
- An answer changes only the pace at which the hub delivers that subject to the node and
  what the hub shows its operator; it never closes an account, spends another node's
  tries or changes the state of a vault version. Answers count against the session's
  control-frame budget.

### Rules

- Receivers validate every frame before dispatch and refuse frames that fail validation.
- After the hello exchange, an unknown frame case is answered with
  `PROTOCOL_ERROR_CODE_UNSUPPORTED_MESSAGE`; a `ProtocolError` is never answered with a
  `ProtocolError`.
- Every signer list the hub sends is unique and strictly ascending by byte order, and a
  node refuses any other list.
- An envelope of an attempt the node has not admitted is dropped with silence; a node
  refuses an attempt id it already holds a run of, ended or not.
- The library inputs of a change of access come from the node's own verified records,
  never from the frame. Nothing the hub sends ends the node process.

## [0.7.0] - 2026-10-11

### Changed

- Clean installation: remove unary ResolveSigners and move SignerRelay.Connect to
  signer_relay_service.proto. Lookup now uses correlated authenticated stream
  operations, SignerFrame13 and HubFrame17, with raw UUID request IDs.
- Add operation-owned BeginEnrollment/CompleteEnrollment unary contracts on
  SignerEnrollmentService; retain the existing endpoint and cryptographic v1.
- Add structural Protovalidate rules and reviewed corpus for all signer-facing
  schemas. Preserve best-effort metadata, zero epochs/counters and unknown optional
  error correlations. Canonical artifact bytes and reserved tags are unchanged.
- Record the two intentional FILE breaking findings against the exact v0.6 baseline;
  unrelated compatibility changes still fail the mandatory gate.

## [0.6.0] - 2026-09-17

Deployment ordering: signers must be upgraded before the hub begins sending
`ceremony_abort`. A signer built against an earlier tag reads the unrecognized
`HubFrame.payload` case as unmappable, and an unmappable frame is a terminal read failure
for the signer process, so sending it to a not-yet-upgraded signer restarts that signer
instead of informing it. The same ordering was already required for `account_closed` at
`[0.4.0]` below; it was not written down there.

### Added

- `CeremonyAbort` control message (`control.proto`): the hub's own statement that one
  ceremony attempt is over -- expired, replaced by a re-mint, or closed by a reported
  failure. Carries `attempt_id`, `account_id`, and `account_manifest_hash`, and no reason:
  the hub states the fact, and the signer records its own terminal reason for the run it
  stops. Idempotent, derived from committed state, re-announced while the closed attempt's
  own deadline has not passed and silent afterwards. FILE-compatible addition.
- `HubFrame.payload` case `ceremony_abort` (field 16), carrying `CeremonyAbort`.
  FILE-compatible addition.
- `ActivationRequest.attempt_deadline_unix_ms` (`control.proto`, field 4): the activation
  attempt's own deadline. Its siblings, `AccountManifest` and `SigningAttemptRequest`,
  already carried one; this field did not, so the signer's deadline fallback read the
  parent account-manifest window (hours) instead of the hub's two-minute activation
  attempt TTL. FILE-compatible addition.

## [0.5.0] - 2026-09-09

### Added

- `ProtocolErrorCode.PROTOCOL_ERROR_CODE_INTENT_INVALID` (12): the signer's typed terminal
  refusal of an announced intent whose payload the account's chain family rejects as invalid.
  The refusal closes the attempt for that intent — its redelivery produces no further signing
  work. FILE-compatible addition.

### Changed

- Clarified after the `v0.4.0` tag (2026-09-08) that `AccountClosed.account_manifest_hash`
  carries the manifest hash in the artifacts' own spelling — the ASCII of
  `sha256:<lowercase hex>`, not the raw digest — which is RelayEnvelope's own convention for
  the field of this name. Comment and README wording only; no wire change.
- Pinned the `AccountClosed` message shape (field numbers, names, kinds) in `contract_test.go`
  alongside the existing `account_closed` oneof-case pin (2026-09-08). Test-only.

### Fixed

- Corrected after the `v0.4.0` tag (2026-09-08): a repeated `AccountClosed` for an already
  terminal account is idempotent and answered with silence, never with
  `PROTOCOL_ERROR_CODE_ACCOUNT_STATE_INVALID` — the code fires only for control that would
  advance a terminal account. The `[0.4.0]` section below keeps the wording as tagged; README
  and the `session.proto` comment carry the carve-out.

## [0.4.0] - 2026-09-08

### Added

- `AccountClosed` control message (`control.proto`): the hub's own statement that a non-active
  account is over — failed, expired, or aborted. Carries `account_id`, `account_manifest_hash`,
  and `reason` (the hub's `failure_code`, or `expired`/`aborted` for the state-named causes);
  idempotent, derived from committed state, re-announced on connect and on every reconciliation
  tick; deliberately no `closed_at` field. FILE-compatible addition.
- `HubFrame.payload` case `account_closed` (field 15), carrying `AccountClosed`.
  FILE-compatible addition.
- `ProtocolErrorCode.PROTOCOL_ERROR_CODE_ACCOUNT_STATE_INVALID` (11): the signer's typed
  refusal when the hub's account-state control contradicts the signer's own state — an
  `AccountClosed` for an `active` account, or any control frame for an already terminal one.
  FILE-compatible addition.

## [0.3.0] - 2026-09-06

The Vault/Account model replaces `group`-named identifiers, messages, and fields.
This release intentionally breaks FILE compatibility with `vks/relay/v0.2.0`;
the historical diagnostic list is below.

### Breaking

- Renamed control messages: `GroupInvitation` → `VaultInvitation`, `ManifestAcceptance` →
  `VaultAcceptance` (field `canonical` → `acceptance_canonical`), `GroupCertificate` →
  `AccountCertificate` (field `canonical` → `certificate_canonical`).
- `CeremonyStart` is replaced by `AccountManifest`: instead of a `configuration_hash` reference,
  the Hub now sends the exact canonical `AccountManifest` core artifact bytes
  (`manifest_canonical`), and the signer checks `vault_hash` inside it itself. `account_id`
  replaces `group_id`; field numbers are renumbered from 1 as a new message.
- `account_id` replaces `group_id`, and `account_manifest_hash` replaces `configuration_hash`,
  in `RelayEnvelope` (`mpc_relay.proto`) and `ProtocolError` (`session.proto`), same field
  numbers.
- `stream.proto`'s two `payload` oneofs are renamed to disambiguate direction:
  - `SignerFrame.payload`: `hello` → `signer_hello`, `manifest_acceptance` → `vault_acceptance`,
    `envelope` → `mpc_relay`, `error` → `protocol_error` (all same numbers). `relay_accepted`
    (12, `RelayAccepted`) is **unchanged**.
  - `HubFrame.payload`: `hello` → `hub_hello`, `invitation` → `vault_invitation`,
    `ceremony_start` → `account_manifest`, `envelope` → `mpc_relay`, `certificate` →
    `account_certificate`, `error` → `protocol_error`, `transaction_decision` →
    `transaction_decision_request`, `signing_attempt` → `signing_attempt_request` (all same
    numbers). `relay_stored` (12, `RelayStored`) is **unchanged**.
- `SignerHello.backend_descriptor` (field 10, singular) is retired and reserved, replaced by
  `repeated SignerBackendDescriptor backend_descriptors = 12` — the Hub now records every
  backend a signer reports, not just the most recent one, so it can check the whole vault
  roster against an account's address format. `HubHello` is unchanged.
- Remove the frozen legacy descriptor and its comparison test: the clean break
  invalidates comparison against the pre-`v0.1.0` descriptor.

### `mise run breaking` output (against `vks/relay/v0.2.0`), verbatim

The diagnostic list includes the renamed and replaced fields; `relay_accepted`
and `relay_stored` and their messages remain unchanged.

```
vks/relay/proto/vks/relay/v1/control.proto:1:1:Previously present message "CeremonyStart" was deleted from file.
vks/relay/proto/vks/relay/v1/control.proto:1:1:Previously present message "GroupCertificate" was deleted from file.
vks/relay/proto/vks/relay/v1/control.proto:1:1:Previously present message "GroupInvitation" was deleted from file.
vks/relay/proto/vks/relay/v1/control.proto:1:1:Previously present message "ManifestAcceptance" was deleted from file.
vks/relay/proto/vks/relay/v1/mpc_relay.proto:17:3:Field "7" with name "account_id" on message "RelayEnvelope" changed option "json_name" from "groupId" to "accountId".
vks/relay/proto/vks/relay/v1/mpc_relay.proto:17:9:Field "7" on message "RelayEnvelope" changed name from "group_id" to "account_id".
vks/relay/proto/vks/relay/v1/mpc_relay.proto:18:3:Field "8" with name "account_manifest_hash" on message "RelayEnvelope" changed option "json_name" from "configurationHash" to "accountManifestHash".
vks/relay/proto/vks/relay/v1/mpc_relay.proto:18:9:Field "8" on message "RelayEnvelope" changed name from "configuration_hash" to "account_manifest_hash".
vks/relay/proto/vks/relay/v1/session.proto:21:1:Previously present field "10" with name "backend_descriptor" on message "SignerHello" was deleted.
vks/relay/proto/vks/relay/v1/session.proto:99:3:Field "5" with name "account_id" on message "ProtocolError" changed option "json_name" from "groupId" to "accountId".
vks/relay/proto/vks/relay/v1/session.proto:99:9:Field "5" on message "ProtocolError" changed name from "group_id" to "account_id".
vks/relay/proto/vks/relay/v1/session.proto:100:3:Field "6" with name "account_manifest_hash" on message "ProtocolError" changed option "json_name" from "configurationHash" to "accountManifestHash".
vks/relay/proto/vks/relay/v1/session.proto:100:9:Field "6" on message "ProtocolError" changed name from "configuration_hash" to "account_manifest_hash".
vks/relay/proto/vks/relay/v1/stream.proto:16:5:Field "1" with name "signer_hello" on message "SignerFrame" changed option "json_name" from "hello" to "signerHello".
vks/relay/proto/vks/relay/v1/stream.proto:16:17:Field "1" on message "SignerFrame" changed name from "hello" to "signer_hello".
vks/relay/proto/vks/relay/v1/stream.proto:18:5:Field "3" with name "vault_acceptance" on message "SignerFrame" changed option "json_name" from "manifestAcceptance" to "vaultAcceptance".
vks/relay/proto/vks/relay/v1/stream.proto:18:5:Field "3" with name "vault_acceptance" on message "SignerFrame" changed type from "vks.relay.v1.ManifestAcceptance" to "vks.relay.v1.VaultAcceptance".
vks/relay/proto/vks/relay/v1/stream.proto:18:21:Field "3" on message "SignerFrame" changed name from "manifest_acceptance" to "vault_acceptance".
vks/relay/proto/vks/relay/v1/stream.proto:19:5:Field "4" with name "mpc_relay" on message "SignerFrame" changed option "json_name" from "envelope" to "mpcRelay".
vks/relay/proto/vks/relay/v1/stream.proto:19:19:Field "4" on message "SignerFrame" changed name from "envelope" to "mpc_relay".
vks/relay/proto/vks/relay/v1/stream.proto:24:5:Field "10" with name "protocol_error" on message "SignerFrame" changed option "json_name" from "error" to "protocolError".
vks/relay/proto/vks/relay/v1/stream.proto:24:19:Field "10" on message "SignerFrame" changed name from "error" to "protocol_error".
vks/relay/proto/vks/relay/v1/stream.proto:35:5:Field "1" with name "hub_hello" on message "HubFrame" changed option "json_name" from "hello" to "hubHello".
vks/relay/proto/vks/relay/v1/stream.proto:35:14:Field "1" on message "HubFrame" changed name from "hello" to "hub_hello".
vks/relay/proto/vks/relay/v1/stream.proto:37:5:Field "3" with name "vault_invitation" on message "HubFrame" changed option "json_name" from "invitation" to "vaultInvitation".
vks/relay/proto/vks/relay/v1/stream.proto:37:5:Field "3" with name "vault_invitation" on message "HubFrame" changed type from "vks.relay.v1.GroupInvitation" to "vks.relay.v1.VaultInvitation".
vks/relay/proto/vks/relay/v1/stream.proto:37:21:Field "3" on message "HubFrame" changed name from "invitation" to "vault_invitation".
vks/relay/proto/vks/relay/v1/stream.proto:38:5:Field "4" with name "account_manifest" on message "HubFrame" changed option "json_name" from "ceremonyStart" to "accountManifest".
vks/relay/proto/vks/relay/v1/stream.proto:38:5:Field "4" with name "account_manifest" on message "HubFrame" changed type from "vks.relay.v1.CeremonyStart" to "vks.relay.v1.AccountManifest".
vks/relay/proto/vks/relay/v1/stream.proto:38:21:Field "4" on message "HubFrame" changed name from "ceremony_start" to "account_manifest".
vks/relay/proto/vks/relay/v1/stream.proto:39:5:Field "5" with name "mpc_relay" on message "HubFrame" changed option "json_name" from "envelope" to "mpcRelay".
vks/relay/proto/vks/relay/v1/stream.proto:39:19:Field "5" on message "HubFrame" changed name from "envelope" to "mpc_relay".
vks/relay/proto/vks/relay/v1/stream.proto:41:5:Field "9" with name "account_certificate" on message "HubFrame" changed option "json_name" from "certificate" to "accountCertificate".
vks/relay/proto/vks/relay/v1/stream.proto:41:5:Field "9" with name "account_certificate" on message "HubFrame" changed type from "vks.relay.v1.GroupCertificate" to "vks.relay.v1.AccountCertificate".
vks/relay/proto/vks/relay/v1/stream.proto:41:24:Field "9" on message "HubFrame" changed name from "certificate" to "account_certificate".
vks/relay/proto/vks/relay/v1/stream.proto:42:5:Field "11" with name "protocol_error" on message "HubFrame" changed option "json_name" from "error" to "protocolError".
vks/relay/proto/vks/relay/v1/stream.proto:42:19:Field "11" on message "HubFrame" changed name from "error" to "protocol_error".
vks/relay/proto/vks/relay/v1/stream.proto:44:5:Field "13" with name "transaction_decision_request" on message "HubFrame" changed option "json_name" from "transactionDecision" to "transactionDecisionRequest".
vks/relay/proto/vks/relay/v1/stream.proto:44:32:Field "13" on message "HubFrame" changed name from "transaction_decision" to "transaction_decision_request".
vks/relay/proto/vks/relay/v1/stream.proto:45:5:Field "14" with name "signing_attempt_request" on message "HubFrame" changed option "json_name" from "signingAttempt" to "signingAttemptRequest".
vks/relay/proto/vks/relay/v1/stream.proto:45:27:Field "14" on message "HubFrame" changed name from "signing_attempt" to "signing_attempt_request".
```

## [0.2.0] - 2026-09-05

### Added

- `SignerHello.name`, the signer's self-declared display name; unsigned and outside
  `SignerHelloBody`, exactly like `backend_descriptor`. FILE-compatible addition.
- `HubHello.signer_name` and `HubHello.signer_name_status` (`SignerNameStatus`), the Hub's
  answer to the announced name: the catalogue value it actually holds and whether it was
  accepted or conflicted with an existing signer's name. FILE-compatible addition.

## [0.1.1] - 2026-09-02

### Added

- `SignerHello.backend_descriptor` (`SignerBackendDescriptor`), the signer's self-reported MPC
  backend descriptor; FILE-compatible addition.

### Changed

- Documented the V1 handshake semantics: the signer speaks first, `SignerHello.hub_nonce` is the
  signer's fresh challenge, `HubHello.nonce` echoes it under the Hub's signature, and both hellos
  carry a timestamp checked against a fixed skew window. No wire change.

## [0.1.0] - 2026-09-02

### Added

- Standalone relay contract workspace and independent Go release unit.
- Complete pre-baseline V1 candidate with signed session fencing, operation-specific controls,
  exact canonical artifact carriers, bounded MPC relay acknowledgements, and signer catalogue
  resolution.
- Frozen legacy descriptor and machine-readable removal inventory for the coordinated extraction
  from `vks-core`.
