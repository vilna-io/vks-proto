# Changelog

All notable changes to the relay contract will be documented in this file.

The format follows Keep a Changelog.

## [Unreleased]

### Breaking

Deployment ordering: the hub and signers upgrade together. A peer built from the
previous contract cannot complete a handshake with a peer built from this one.

- The relay protocol moves to version 2.
- New required hello fields: `SignerHello.release_version`, `HubHello.hub_release_version`
  and `HubHello.support`. The signed hello bodies include them.
- `RelayEnvelope.protocol_version` accepts any value greater than 0 instead of only 1.

### Added

- `SignerHello.release_version` (13) and `SignerHello.capabilities` (14): the signer
  announces its release as `MAJOR.MINOR.PATCH` and the optional behaviours its build
  implements. A capability is a lowercase dotted name ending in `.vN`, at most 64 bytes;
  at most 64 are allowed and they must be unique. The list is signed in the order sent,
  which must be strictly ascending by byte order; the receiver refuses a list that is
  not. A reader keeps well-formed names it does not know.
- `HubHello.hub_release_version` (10) and `HubHello.support` (11): the hub announces its
  release and a `SupportStatus` for the signer's release, with `SupportState`
  (`SUPPORTED`, `UPDATE_AVAILABLE`; unspecified is never sent), the latest known
  release (never older than the signer's), the end of support (0 means no deadline), an
  update-required flag, and a machine-readable reason and detail. The reason is empty
  unless an update is required, and then it is `patch_required`: a mandatory patch is
  announced and not yet enforced, and the end of support is the moment it becomes
  enforced (or the line's end of support if that comes first). The hub may send other
  values later. A release on a line newer than every line in the hub's policy is
  accepted as supported, and the latest release is then the signer's own.
- `UpdateRequired` and `HubFrame.update_required` (18): a signed refusal the hub sends
  instead of `HubHello` when it does not serve the signer's release. It
  carries the hello nonce, the minimum release this signer has to run to be served, a
  reason and an identity signature. The reason is `line_expired` (the minor line is past
  its end of support), `line_unknown` (the policy does not list the minor line and it is
  older than the newest listed line) or `patch_required` (the line is supported, but the
  patch is below a mandatory patch whose enforcement time has passed). The minimum
  release is always on the signer's own minor line or a newer one, and is never
  `0.0.0`. Reason values may grow.
- `PROTOCOL_ERROR_CODE_UNSUPPORTED_MESSAGE` (13): the answer, after the hello exchange
  completes, to a frame the receiver does not recognise. Before that, such a frame ends
  the attempt.
- `SignerSupportService.GetSupportPolicy` (`signer_support_service.proto`): a unary
  operation on the same TLS endpoint as `Connect` that returns the hub's support policy
  as opaque bytes with an identity signature. It takes no credentials.
- `signer_replacement.proto`, the ninth schema file, with the frames for vault revision,
  share backups and share restore. A signer announces the capabilities
  `vault.revise.v1`, `account.backup.v1` and `account.restore.v1` when its build handles
  them; the hub sends each capability's frames only to a signer that announced it. A
  capability is an advertisement, never an authorization. `key_attestation`, layout-2 first
  vault versions and layout-2 certificates are not gated by a capability; an invitation to
  a later vault version belongs to `vault.revise.v1`, and a transfer `AccountManifest` to
  `account.restore.v1`. See "Signer replacement" in the README for each frame's sender
  and the receiver's duties.
  - Vault revision: `SignedVaultDecision`, `VaultVersion`, `VaultRevisionNotice` with the
    outcomes `accepted_by_all` (2), `rejected` (3), `expired_incomplete` (4),
    `client_stopped` (5) and `proposed` (6), carried by `VaultRevisionAccepted`,
    `VaultRevisionRejected`, `VaultRevisionExpired`, `VaultRevisionStopped` and
    `VaultRevisionProposed`; `VaultConflictReport`,
    `VaultLineageRequest`, `VaultLineage` (1 to 64 versions) and `OwnDecisions`. The
    outcome may be empty, and the reader then acts on nothing. `proposed` carries the
    unsigned proposed manifest only to participants the proposal removes, so that the
    signer's operator can record the removal; it is never a decision or evidence of
    finality.
  - Share backups: `RecoveryKeyAnnouncement`, `BackupInventoryRequest`, `BackupInventory`
    and `HeldBackup`, `BackupRoundStart`, `ShareBackup` (canonical at most 270,336
    bytes), `ShareBackups`, `BackupAttestation`, `SignedBackupAttestation` and
    `BackupRoundResult`. An inventory request names one account, and the inventory
    lists that account's copies in one message of at most 1,024 entries.
  - Share restore and key attestation: `KeyAttestation`, `ShareRestoreRequest`,
    `ShareRestorePart`, `ShareRestoreBundle` and `ShareRestoreAttestation`. A bundle
    carries 1 to 4 parts, and a part inside a bundle carries no backup (rule
    `parts_carry_no_backup`). A bundle also carries the 2 to 5 recovery key
    announcements its backup was encrypted to (`recovery_keys`, 8), so the new holder
    can verify the backup's ciphertext.
  - Rules stated for transfers: a transfer attempt's `CeremonyAbort` carries the hash
    of that attempt's own account manifest; a transfer manifest keeps the account id,
    address format and protocol block of the account's certificate; a signer answers
    nothing to a certificate, a transfer manifest or a restore request it cannot judge
    yet, and the hub sends it again.
  - Every deadline field of these messages is required and greater than 0.
- `SignerFrame` cases `key_attestation` (14), `vault_conflict_report` (15),
  `vault_lineage_request` (16), `recovery_key_announcement` (17), `backup_inventory`
  (18), `share_backup` (19), `backup_attestation` (20), `share_restore_part` (21) and
  `share_restore_attestation` (22).
- `HubFrame` cases `vault_revision_notice` (19), `vault_lineage` (20),
  `backup_inventory_request` (21), `backup_round_start` (22), `share_backups` (23),
  `share_restore_request` (24), `share_restore_bundle` (25), `own_decisions` (26) and
  `backup_round_result` (27).
- `AccountManifest.base_key_epoch` (7): the hub's unsigned statement of the certified key
  epoch a transfer starts from. No signature or hash covers it, and the signer treats it
  as evidence of nothing.
- `AccountManifest.spent_epoch_proofs` (8) and `ShareRestoreRequest.spent_epoch_proofs`
  (9): at most five signed certificate acceptances of the account by holders of the
  manifest's vault version, one per holder, which let a signer that did not sign at the
  key epochs the other holders signed at admit the next transfer. No signature or hash
  of the manifest covers them; the signer verifies each itself, refuses a frame with an
  invalid one, and stores nothing from them. Rule `spent_epoch_proofs_only_for_transfer`:
  the manifest carries none when `key_epoch` is 0. A reader that does not know the
  fields refuses the key epoch as before. A signer that refuses a transfer manifest for
  its key epoch and has signed a certificate acceptance of the account sends that
  acceptance again in `SignerFrame.certificate_acceptance`; a hub keeps a verified
  acceptance even when it matches no certificate it collects acceptances for, and does
  not treat it as a fault.
- README section on the stream message size limit (4 MiB unless a deployment configures
  another), with the largest legal size of each new frame.

### Changed

- `protocol_version` in `SignerHello` and `HubHello` must be greater than 0. The schema no
  longer pins it to 1; each receiver decides which protocol versions it supports.
- `RelayEnvelope.protocol_version` must be greater than 0. It was pinned to 1, which
  rejected every protocol 2 envelope; each receiver decides which versions it supports.
- Reading rules. `SignerFrame.payload` and `HubFrame.payload` no longer require a case,
  and `SignerBundleResult.outcome` no longer requires one. A frame with an unrecognised
  case decodes with an empty payload and passes validation. After the hello exchange
  completes, the receiver answers it with `PROTOCOL_ERROR_CODE_UNSUPPORTED_MESSAGE` and
  keeps the session; before that, the frame ends the attempt.
- Enum fields no longer require defined values: `HubHello.signer_name_status`,
  `ProtocolError.code` and `SignerBundleResult.error`. A receiver reads an unrecognised
  value as unknown. Where a value decides whether to sign, unknown means refusing that
  operation only; the session continues. `ProtocolError.code` and
  `SignerBundleResult.error` still reject 0.
- `VaultInvitation` may carry a manifest of any depth: layout 2 of the core vault
  manifest, where a later version is a manifest with a larger sequence.
- `AccountCertificate` may carry layout 2 of the core account certificate;
  `CertificateAcceptance` then accepts that certificate's hash.
- `AccountManifest` also announces a transfer of an existing account (key epoch above
  zero), which never starts key generation. It gains the message rule
  `base_key_epoch_below_key_epoch`: `base_key_epoch` is 0 when `key_epoch` is 0, and below
  `key_epoch` otherwise. A message without the new field has `base_key_epoch` 0 and
  stays valid, so every previously valid `AccountManifest` is still valid. The signer
  replacement additions tighten no validation rule of an existing message or field.
- `CeremonyAbort` also closes a transfer attempt. `AccountClosed` does not apply to
  transfers: it never ends a transfer of an active account.

- Allow an explicit immutable commit compatibility baseline through `BASELINE_REF`;
  retain strict release-tag fallback and fail on unavailable requested baselines.
- Update development Go to 1.27.4, gRPC to 1.85.0, and Protovalidate to 1.4.1,
  without raising the consumer Go minimum.
- Document the protocol and contributor commands in English and add repository-local CI.

- The README now defines behaviour it left open for the signer replacement frames: a
  signer answers an announced vault version with the latest decision it holds; the hub
  gives no answer to a lineage request from a signer with no part in the vault;
  `own_decisions` follows each lineage sent in answer to a request; a conflict report
  is sent when the conflict is recorded and once in every later session, and names any
  other version at that depth; a receiver refuses the all-zero identifier itself. No
  schema change.
- The README now defines behaviour it left open for share backups: a signer sends its
  newest `recovery_key_announcement` for a vault once in every session and at once after
  it issues a key, unless it has recorded its removal from the vault, and the hub never
  asks for it; a signer answers nothing to a round start, a copy or a round result it
  refuses, and leaves a refused copy out of its attestation; a signer refuses a round
  whose key set raises a signer's issue number less than 12 hours after it last accepted
  a new issue number from that signer; a signer refuses a start once it has attested 8
  rounds of the account under its current final version that are newer than the newest
  round it confirmed; the rounds of one account are ordered by `round_id` as bytes, the id is a
  UUID version 7 identifier, and a signer drops a start for a new round whose id is not
  version 7, is more than 24 hours ahead of its clock or is not greater than the
  greatest id it stored for the account; `round_deadline_unix_ms` is the time until
  which the hub expects an answer, and a signer does not act on it; which seats publish
  a copy, that every holder attests, that an attestation may list fewer copies than the
  frame held and that a holder may attest a round after a newer one started; a round is
  confirmed when every holder attested the same list, holds exactly the copies that list
  names and may lack a copy of some publishing seat, the hub sends the result for the
  newest round it confirmed while its version is current and sends none for a round
  with different lists, and a holder then deletes older
  copies only of the seats it lists; `own_decisions` carries the signer's announcements
  the hub stored. The comments of `BackupRoundStart.round_id`,
  `BackupRoundStart.round_deadline_unix_ms`, `BackupRoundResult` and
  `OwnDecisions.recovery_keys` say the same. No schema change.
- Documented `key_attestation` (14) and `activation_request` (8) for a transfer attempt:
  the key attestations of the new version's holders, and the self-test of each minimal
  quorum with its result party. No wire change.

### Deprecated

- `SignerFrame.dkg_attestation` (6) and `DKGAttestation`: signers send `key_attestation`
  (14), and a hub answers a `dkg_attestation` frame as unsupported. The number will be
  reserved in a later release.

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
