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
  tries or changes the state of a vault version. An answer about a vault version holds
  nothing. Answers count, like every frame but a heartbeat, against the hub's frame rate
  for the node; a stream over it ends with the gRPC status `RESOURCE_EXHAUSTED`.

### Rules

- Receivers validate every frame before dispatch and refuse frames that fail validation.
- A signer sends one hello per stream; a second one ends the session with
  `PROTOCOL_ERROR_CODE_IDENTITY_MISMATCH`.
- After the hello exchange, an unknown frame case is answered with
  `PROTOCOL_ERROR_CODE_UNSUPPORTED_MESSAGE`; a `ProtocolError` is never answered with a
  `ProtocolError`.
- Every signer list the hub sends is unique and strictly ascending by byte order, and a
  node refuses any other list.
- An envelope of an attempt the node has not admitted is dropped with silence; a node
  answers a repeat of a request it holds a run of from that run, and refuses another
  request under an attempt id it holds a run of.
- The library inputs of a change of access come from the node's own verified records,
  never from the frame. Nothing the hub sends ends the node process.
