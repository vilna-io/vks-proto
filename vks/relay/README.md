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
- `VaultRevisionNotice.outcome` may be empty. An unset outcome and one the reader does not recognise mean the same: the signer acts on nothing. `proposed` is a recognised outcome, but it is evidence of nothing: it only lets the signer's operator record the signer's removal, as described in [Signer replacement](#signer-replacement).
- Unsigned routing fields never override the signed artifact they accompany. Account, vault, round, attempt, seat and hash fields next to an artifact tell the receiver where the frame belongs. The receiver takes these values from the verified artifact; a routing field that disagrees with it changes nothing, and some frames are refused for it, as [Signer replacement](#signer-replacement) describes.
- `AccountManifest.base_key_epoch` is unsigned. No signature or hash covers it, and the core `AccountManifest` does not contain it.
- `SignerFrame.dkg_attestation` (6) and `DKGAttestation` are deprecated. Signers send `key_attestation` (14). A hub built to this contract answers a `dkg_attestation` frame with `PROTOCOL_ERROR_CODE_UNSUPPORTED_MESSAGE`.
- A field may be added additively only outside a signed body. A new signed field changes the body layout, which an older peer cannot verify, so it needs a new `protocol_version`.

## Message size

Every frame must fit the receiver's message size limit: 4 MiB (4,194,304 bytes) unless a deployment configures another. A larger frame fails the receive at the transport, which ends the stream, not only that frame. Because every frame is bounded by that limit, fields that carry an exact signed artifact have no per-field maximum: a per-field maximum would freeze artifact sizes into the wire contract. The artifact decoders of the [vks-core](https://github.com/vilna-io/vks-core) library bound most of these artifacts; the account certificate and the address inside a key attestation have no byte bound there and are limited by the transport alone. `ShareBackup.canonical` is the exception, at most 270,336 bytes.

The largest legal size of each new frame under the schema's count and length rules is below. A figure marked "schema" follows from the schema alone. A figure marked "core" also depends on the largest artifact the core decoders accept; a vault manifest of five participants is at most about 1.33 KB. A figure marked "estimate" rests on an artifact with no exact byte bound: the account certificate, dominated by a lineage of up to 64 versions, is taken as about 0.3 MB, an account manifest as a few KB, and the address in a key attestation as at most 128 bytes. Every figure is approximate, and sizes are given in the unit that reads most naturally for each.

| Frame | Largest legal size | Basis |
| --- | --- | --- |
| `VaultLineageRequest` | 18 B | schema |
| `BackupInventoryRequest` | 36 B | schema |
| `ShareRestoreAttestation` | about 0.4 KB | core |
| `KeyAttestation` | about 0.62 KB | estimate |
| `BackupAttestation` | about 0.9 KB | core |
| `RecoveryKeyAnnouncement` | about 1.7 KB | core |
| `VaultRevisionNotice` | about 2.45 KB | core |
| `VaultConflictReport` | about 4.9 KB | core |
| `BackupRoundResult` | about 5.1 KB | core |
| `BackupInventory` | about 131.1 KB | schema |
| `VaultLineage` | about 157 KB | core |
| `ShareBackup` | about 270.4 KB | schema |
| `ShareRestorePart` | about 275 KB with its copy, about 4.5 KB without | core |
| `BackupRoundStart` | about 0.31 MB with a certificate, about 9 KB without | estimate |
| `ShareRestoreRequest` | about 0.31 MB with a certificate | estimate |
| `ShareRestoreBundle` | about 0.6 MB | estimate |
| `ShareBackups` | about 1.29 MiB | schema |
| `OwnDecisions` | about 1.88 MiB | core |

`AccountManifest.base_key_epoch` adds at most 11 bytes to an existing frame.

## Signed identities and unsigned metadata

The canonical encodings of the signed bodies are defined by the [vks-core](https://github.com/vilna-io/vks-core) library. Besides the identity and session fields described above, the bodies sign these fields:

- `SignerHelloBody` signs `SignerHello.release_version` and `capabilities`. Capabilities are signed in the order sent, and that order must be strictly ascending by byte order. The schema only checks that they are unique. The receiver refuses a hello whose list is not ascending.
- `HubHelloBody` signs `HubHello.hub_release_version` and all six `SupportStatus` fields: `state`, `latest_release`, `supported_until_unix_ms`, `update_required`, `reason` and `detail`.
- `UpdateRequired` is a signed body of its own. It signs `hub_id`, `signer_id`, `hello_nonce`, `minimum_release`, `reason`, `detail` and `sent_at_unix_ms`.

`SignerHello.backend_descriptors` (field 12) reports all supported MPC backends through `suite`, `curve`, `backend`, and `version`. This diagnostic array is unsigned and outside `SignerHelloBody`. Each hello replaces the previous array rather than merging or accumulating entries. Participants must announce a backend supporting the account's address format before a DKG attempt is created. `HubHello` does not acknowledge these descriptors. The signed key attestation checked against the manifest remains the binding cryptographic check; metadata cannot substitute for it. The former singular descriptor field 10 is reserved, not reused.

`SignerHello.name` (field 11) is unsigned display metadata outside `SignerHelloBody`. The authenticated session identifies its sender, but the name carries no authentication authority. `HubHello.signer_name` (field 8) returns the catalogue name, or empty if none is held; `signer_name_status` (field 9) reports unspecified, accepted, or conflict; a receiver reads other values as unknown. A case-insensitive conflict with another enrolled signer's name leaves the existing catalogue entry unchanged. Enrollment, DKG, and signing decisions must not depend on display names.

## Acknowledgements and lifecycle controls

`RelayStored` and `RelayAccepted` carry `message_id` and `attempt_id` at fields 1 and 2. Their frame cases remain `HubFrame.relay_stored = 12` and `SignerFrame.relay_accepted = 12`. Storage and admission acknowledgements have distinct meanings; a generic acknowledgement must not replace them.

`AccountClosed` announces that a non-active account is failed, expired, or aborted. It carries `account_id`, `account_manifest_hash` (ASCII `sha256:<lowercase hex>`), and `reason`, without a close timestamp. Repeated announcements for an already terminal account are idempotent and answered with silence. Closing an active account, or control that would advance a terminal account, produces `PROTOCOL_ERROR_CODE_ACCOUNT_STATE_INVALID`. `AccountClosed` does not end a transfer of an active account; `CeremonyAbort` does.

`CeremonyAbort` announces that one DKG, transfer, activation, or signing attempt has ended. It carries only `attempt_id`, `account_id`, and `account_manifest_hash`; the signer records its own terminal reason. For a transfer attempt, `account_manifest_hash` is the hash of that attempt's own account manifest, not of the manifest the account was created with. The announcement is idempotent, derived from committed state, and repeated only until that attempt's deadline. `ActivationRequest.attempt_deadline_unix_ms` is the activation attempt's own deadline, not the parent account-manifest window.

`PROTOCOL_ERROR_CODE_INTENT_INVALID` is a terminal refusal of an announced intent invalid for the account's chain family. Redelivery must not trigger further signing work.

Upgrade receivers before sending newly introduced frame cases such as `account_closed`, `ceremony_abort`, `update_required` or the [signer replacement](#signer-replacement) cases (`SignerFrame` 14 to 22, `HubFrame` 19 to 27): FILE compatibility alone does not guarantee that an older application can map and process an unknown oneof payload. A receiver built to the reading rules above answers an unknown case with `PROTOCOL_ERROR_CODE_UNSUPPORTED_MESSAGE`; an older one may still fail on it.

## Signer replacement

The frames in `signer_replacement.proto` let a vault change its composition, keep encrypted backups of each seat's share, and restore a seat's share on a new signer without generating a new account key. The signed artifacts they carry and the checks on them are defined by the [vks-core](https://github.com/vilna-io/vks-core) library. A receiver verifies every signed artifact itself. The other fields of these frames are unsigned.

Terms used here and in the schema comments:

- A vault **version** is one exact canonical core `VaultManifest`. The versions of a vault form its lineage from depth 0; each later version names its previous one. A signer treats a version as **final** only when both hold: it has itself verified the acceptance of every participant of that version, under the identity key whose fingerprint the version records for that participant; and the version follows, through a lineage the signer verified itself, from the signer's own current final version of that vault, or, for a signer that holds none yet, from a version or vault hash it trusts by other means, with every step a valid successor. A version that only carries valid acceptances of its own participants proves nothing about the vault it claims to continue. The first version is the exception to the first condition for its own participants: a signer whose managers accepted the first version treats it as its current final version from that acceptance on, and keeps the other participants' acceptances when a lineage it verified brings them. This gives no participant a key it did not agree to: an account key is generated only with every holder of the version taking part, and a holder takes part only under its own current final version.
- A **seat** is a place in the vault's access rule, named `urn:vks:seat:<uuid>`, or `urn:vks:signer:<uuid>` for a seat inherited from a vault created before versions existed. The seat's **holder** is the signer a version assigns to it.
- The **client** is the party that decides a vault's composition. It asks the hub for a new version and may stop a revision.
- A signer's **managers** are the people who decide on that signer's behalf, for example whether it accepts or rejects a proposed version.
- A signer's **operator** is the person who runs the signer node.

A signer announces `vault.revise.v1`, `account.backup.v1` and `account.restore.v1` in its hello when its build handles vault revision, share backups and share restore. The hub sends the hub frames of a row below only to a signer that announced the row's capability, and a signer sends the signer frames of a row only if it announced it. A capability is an advertisement, never an authorization: it grants nothing and relaxes no check.

| Capability | Hub frames | Signer frames |
| --- | --- | --- |
| `vault.revise.v1` | `vault_invitation` (3) for a later version (sequence above 0), `vault_revision_notice` (19), `vault_lineage` (20) | `vault_conflict_report` (15), `vault_lineage_request` (16) |
| `account.backup.v1` | `backup_inventory_request` (21), `backup_round_start` (22), `share_backups` (23), `backup_round_result` (27) | `recovery_key_announcement` (17), `backup_inventory` (18), `share_backup` (19), `backup_attestation` (20) |
| `account.restore.v1` | `account_manifest` (4) for a transfer (key epoch above 0), `share_restore_request` (24), `share_restore_bundle` (25) | `share_restore_part` (21), `share_restore_attestation` (22) |

The hub sends `own_decisions` (26) to a signer that announced `vault.revise.v1` or `account.backup.v1`.

No capability gates `key_attestation` (14), a layout-2 first version (sequence 0) in `vault_invitation` (3), or layout-2 certificates in `account_certificate` (9) and the acceptances of them. They come with the release of this contract that defines them, and every signer built to it handles them.

Apart from its own decision on a proposed version, a signer signs nothing on a version that is not final for it. Identity keys that arrive with signed decisions and attestations are checked against the identity fingerprint the relevant version records for that signer before any signature is verified. Where a frame carries no identity key (`RecoveryKeyAnnouncement`, `ShareBackup` and `ShareRestorePart`), the receiver takes the signer's key from the signed decisions of a lineage it verified itself, or from a signer catalogue lookup (`SignerFrame.signer_bundle_request` (13) and `HubFrame.signer_bundle_result` (17)), and checks it against the identity fingerprint its own version records for that signer before it verifies the signature. The hub holds no key that opens a share backup or a restore part: backups are encrypted to the round's recovery keys, and a restore part is sealed so that only the seat's new holder can open it.

Every deadline in these frames (`round_deadline_unix_ms`, `attempt_deadline_unix_ms`) is required and greater than 0. The schema requires an identifier in these frames to be 16 bytes long. It does not refuse the all-zero identifier: a receiver refuses that one itself.

### Vault revision

- `HubFrame.vault_invitation` (3) may carry any version of a vault. A later version is a manifest with a larger sequence and a link to its previous version. A signer answers an announced version with the latest decision it holds on that version, also after the version's deadline: a rejection it signed after an acceptance is the answer, not the acceptance. A signer that holds no decision on the version sends no answer.
- `HubFrame.vault_lineage` (20) carries every version of one vault, depth 0 first, always complete. The hub sends it to a new participant before a proposal, on connect, and in answer to `SignerFrame.vault_lineage_request` (16). The hub answers a request only from a signer that holds a seat in a version of the vault or that a version removes. Any other request gets no answer: a vault the hub does not know and a vault the signer has no part in look the same. The receiver verifies the whole chain. It also checks that the first version matches a version or vault hash it already trusts and that the last version is the current one it expects, because every prefix of a genuine lineage verifies too. A first version whose manifest uses layout 1 carries no acceptances. A layout-2 first version carries the acceptance of every one of its participants, and the receiver verifies each of them like the acceptances of a later version.
- `HubFrame.vault_revision_notice` (19) is the hub's statement of where a proposed version stands. It goes to the version's participants and to the participants of the previous version that the version removes, and it is repeated on connect. The outcomes are:
  - `accepted_by_all`: every participant's acceptance. The receiver verifies each one, and treats the version as final only as defined above.
  - `rejected`: the rejections that ended the version. A signer acts on a rejection only after it has verified that it is a rejection of this version's hash, signed by a participant of this version under the identity key whose fingerprint the version records for that participant. An unverified rejection changes nothing; in particular, it does not release the signer's own acceptance.
  - `expired_incomplete`: the version expired before every participant accepted it. It carries the acceptances the hub holds. It is a hub statement, only a precondition for a signer's managers to revoke the signer's acceptance, and never evidence that the version is final.
  - `client_stopped`: the client stopped the revision. It is the hub's statement and never evidence that the version is or is not final. It asks participants that have not decided to reject the version and does not withdraw a version that every participant accepted.
  - `proposed`: the proposed version itself, unsigned. It goes only to participants of the previous version that the proposal removes, so that the operator of such a signer can record its removal. The signer accepts that record only if the hash the operator entered equals the hash of this manifest, the manifest's previous version is the signer's current one, the version is not withdrawn, and the signer holds no other live acceptance or record on that previous version. It is never a decision, never evidence of acceptance or finality, and never makes the signer act on the version.
- `SignerFrame.vault_conflict_report` (15) is a signer's unsigned report of two versions of one vault at the same depth. The proof is the signed decisions inside: `own_version` is the reporter's final version at that depth, and `conflicting_version` is another version at that depth, with all its acceptances. A signer sends the report when it records the conflict and once in every later session while the record exists. The report has no answer.
- `HubFrame.own_decisions` (26) returns to a signer its own signed vault decisions for one vault and the recovery key announcements of that signer the hub stored for the vault. The hub sends it after each lineage it sends in answer to a request. The signer verifies each under its own identity key and ignores any it did not make. The list may be incomplete: a missing entry is never evidence that the signer did not make it. A signer that cannot account for its own past decisions by other means does not sign a new acceptance or announce a new recovery key issue on the strength of this list alone.

### Share backups

A signer answers nothing to a `backup_round_start`, a copy in `share_backups` or a `backup_round_result` it refuses, and logs the refusal.

- `SignerFrame.recovery_key_announcement` (17) carries a seat holder's signed announcement of its newest recovery key for one vault, with the issues it still holds. A signer sends its newest announcement for a vault once in every session, for every vault where it holds a seat in its own current final version, has not recorded its removal from the vault and is not marked as restored from a backup, and sends it at once after it issues a key. The hub never asks for it.
- `HubFrame.backup_round_start` (22) asks the holders of one version to back up the share of one account, encrypted to the recovery keys it carries. `account_id`, `round_id` and `vault_hash` are the hub's unsigned statement. A signer takes part only when `vault_hash` is the hash of its own current final version of the vault, and refuses a round for any other version, because whoever names the version chooses who can decrypt the copies. The receiver verifies every announcement and builds the recovery key set for its own version from them before it encrypts anything, never from a version or key set the frame implies. Announcements can be replayed, so the receiver refuses the round if, for any signer, the set holds an announcement older than the newest one it has seen from that signer, or a different key under an issue number it has already seen. It also refuses the round if, for any signer, the set holds a higher issue number than the one it has seen while less than 12 hours have passed since it last accepted a new issue number from that signer. A signer refuses a start when it has already attested 8 rounds of the account under its current final version that are newer than the newest round of the account it confirmed. The account certificate is present for a signer that does not hold the account's state or holds an older one; the receiver verifies it as a final certificate, with its acceptances, and requires it to lie on its own chain of final versions. `round_deadline_unix_ms` is the time until which the hub expects an answer to this transmission of the start; a signer does not act on it.
- The rounds of one account are ordered by `round_id` compared as bytes; "newer" and "older" in this section mean this order. `round_id` is a UUID version 7 identifier. A signer drops a start for a round it has not stored if the id is not version 7, if the time in the id is more than 24 hours ahead of the signer's clock, or if the id is not greater than the greatest round id the signer has stored for the account. It answers a repeated start of a round it has stored with the copy it stored for that round.
- A round's **publishing seats** are the seats whose holder is the same signer, with the same identity and encryption keys, in the account's own version (the version its account manifest names) and in the round's version. Only the holders of publishing seats send a copy. Every holder of the round's version attests the round, including a holder that does not hold the account's state.
- `SignerFrame.share_backup` (19) carries one holder's signed, encrypted backup of the share of its own seat in one round.
- `HubFrame.share_backups` (23) delivers a round's backups to the holders of the round's version. The receiver checks every copy against the round before it stores or attests anything. A frame carries at most one copy per seat. The seat is named only inside each copy, so the receiver checks this itself: if a frame holds two validly signed copies for one seat, it keeps neither of them. A copy the receiver refuses is left out of its attestation.
- `SignerFrame.backup_attestation` (20) is a holder's signed statement that it received and verified the copies of one round that it lists. The list may name fewer copies than the frame held. A holder may attest a round after a newer round of the account started.
- `HubFrame.backup_round_result` (27) delivers every holder's attestation of one round, each with the holder's identity key. The hub sends it for the newest round of an account that it confirmed, while the round's version is the vault's current final one, and may repeat it; it sends no result for a round whose holders attested different lists. The hub confirms a round when every holder of the round's version attested the same list of copies. That list may be shorter than the set of copies the hub sent, and the confirmed round holds exactly the copies the list names, so a round may be confirmed without a copy of every publishing seat. A signer counts a round as confirmed only if the core round confirmation check passes over these attestations, never on the strength of the frame's `vault_hash` or `key_set_hash`. On a confirmation a holder deletes the copies of older rounds only for the seats the confirmed round holds a copy of; the seats it leaves out keep their older copies.
- `HubFrame.backup_inventory_request` (21) asks a signer which copies of one account it holds. The signer answers with one `SignerFrame.backup_inventory` (18) that names the vault and the account and lists each copy by seat and hash, read at one moment. The listing is unsigned and states only what the signer reports to hold; it is never evidence that a copy exists or is valid. A signer that holds no copy of the account in that vault sends an empty list, also for an account it does not know. It sends nothing for a vault in which it holds no seat, and nothing when it holds more than 1,024 copies of the account, so a list is never cut short. A signer may limit how many requests it answers in one session and drop the rest without an answer, so that a hub cannot make it read without bound; the hub repeats a request it still needs.

### Share restore

- `HubFrame.account_manifest` (4) also announces a transfer of an existing account: a key epoch above zero never starts key generation. A manifest with key epoch zero for an account the signer already knows starts nothing either: the signer answers a repeat of the manifest it admitted with the result it stored for that attempt, and refuses a manifest that differs from the one it admitted. A signer that did not announce `account.restore.v1` refuses a manifest with a key epoch above zero with `PROTOCOL_ERROR_CODE_STALE_ATTEMPT` and stores nothing. `base_key_epoch` (7) is the hub's unsigned statement of the certified key epoch a transfer starts from. It is zero with key epoch zero and below the key epoch otherwise. The signer checks it against the certificate it holds for that key epoch and treats it as evidence of nothing. A transfer manifest keeps the account id, the address format and the protocol block of the account's certificate at the base key epoch; a signer that holds that certificate refuses a manifest that changes any of them, before it stores or decrypts anything. A seat holder that does not hold the account's state receives the certificate of the base key epoch in `HubFrame.account_certificate` before the transfer manifest. It stores the certificate once it can verify it, and answers nothing.
- A signer refuses only what it can judge. It answers nothing to an account certificate, a transfer manifest or a restore request, and stores nothing for it, while the certificate of the base key epoch has not reached it or it does not yet know the named vault version as final. The hub sends such a frame again. Frames travel on separate paths inside a signer and may overtake each other, so a hub must not read this silence as a refusal.
- `HubFrame.share_restore_request` (24) asks a seat holder for its part in restoring the share of another seat for that seat's new holder. `manifest_canonical` is the exact canonical core `AccountManifest` of the account's new state; the other fields are the hub's unsigned statement. The receiver decides from its own state whether to answer with its part or a refusal, and refuses a request whose `account_id` differs from the account manifest's. `backup_hash` selects one of the copies the signer holds for the seat; with `include_backup` the signer also returns that copy. The account certificate is present for a signer that does not hold the account's state; the receiver verifies it as a final certificate, with its acceptances, and requires it to lie on its own chain of final versions. The receiver seals its part only to the encryption key its own current version records for the seat's holder, never to a key the request implies.
- `SignerFrame.share_restore_part` (21) answers the request with the signed part, which only the seat's new holder can open, or with a refusal. It carries the requested copy only when the request asked for it and the part is not a refusal.
- `HubFrame.share_restore_bundle` (25) gives the seat's new holder the account's current certificate, the seat's backup copy, the recovery key announcements the copy was encrypted to and the other holders' parts. The receiver verifies the certificate as a final certificate, with its acceptances, and verifies the copy. `recovery_keys` (8) holds one announcement for every seat of the vault version the copy names. The receiver verifies each under the identity key its own verified lineage records for the signer in that version, builds the recovery key set of that version from them, and requires the set's hash to equal the key set hash the copy names before it verifies the copy's ciphertext. The signed copy fixes the set, so an announcement older than the newest one the receiver has seen from a signer is not a reason to refuse it here. Before it uses any part, it checks that every part names this bundle's account manifest, the hash of this bundle's copy, the same attempt and seat, the receiver itself as the signer the part is for, and the receiver's own current final version. It also checks that the signer of every part holds another seat of that version and signed under the identity key whose fingerprint that version records, and that no part is a refusal. If a part is a refusal, the receiver uses none of the bundle's parts. A part inside a bundle carries no copy; the schema refuses one that does. For a bundle of a restore the receiver itself expects, one whose `account_id`, `attempt_id` and account manifest match a transfer it received in `account_manifest` (4) and whose seat its own final version gives to it, the receiver answers with a `ShareRestoreAttestation` that names that restore as the receiver recorded it, never with values taken from the bundle's unsigned fields: the restored share, or a refusal, with `parts_inconsistent` when the parts fail these checks, include a refusal or do not decrypt the copy, `backup_invalid` when the copy or its recovery key set does not verify or the copy is not the one the restore names, and `certificate_invalid` when the certificate does not verify or the restored share is not the one it records for the seat. It signs no attestation for a bundle it cannot match to such a restore, and answers nothing to it.
- `SignerFrame.share_restore_attestation` (22) is the new holder's signed statement that it restored the seat's share, with the public part of the restored share, or why it did not.

### Keys and certificates

- `SignerFrame.key_attestation` (14) carries a seat holder's signed statement about the account key it holds a share of, with the public part of its share and how it obtained the share. It replaces `dkg_attestation`: a signer sends it as the result of a key generation attempt, stating key generation as the share's origin, key epoch zero and no base certificate. The hub builds the account's certificate once every holder of the account's version has sent one for the attempt and they agree, and refuses an attestation whose seat is not the sender's seat in that version. Receivers check the identity key inside against the fingerprint the version records for that signer before they verify the signature.
- For a transfer attempt, every holder of the account's new version also sends `key_attestation` (14) about the share it brings into that version, naming the attempt, its account manifest and key epoch, and the certificate the transfer starts from. A holder that keeps its seat states the share's origin as carried and sends the attestation in answer to the transfer's `account_manifest` (4), from the moment it admits the attempt. The seat's new holder states the origin as restored and sends it once it has restored the share, after its `share_restore_attestation` (22), also in answer to the manifest. A signer signs one such attestation per attempt and repeats the same bytes.
- `HubFrame.activation_request` (8) also asks for the self-test of a transfer attempt, run with the shares of the account's new version. The challenge then names the hash of that attempt's account manifest, its key epoch and the account key of the certificate the transfer starts from. The hub mints one self-test attempt for each minimal quorum of the new version, per transfer attempt, and sends `quorum_signer_ids` in ascending byte order. A signer does not depend on that order: it runs the quorum sorted by identifier bytes, and the signer with the smallest identifier is the result party, which sends the quorum signature in the same frame as its own `ActivationAttestation`. A signer answers nothing to a self-test request it cannot judge yet or cannot take at that moment; the hub sends the request again while the self-test attempt is live.
- `AccountCertificate` may carry certificate layout 2 of the core library, which includes the vault's lineage and the holders' key attestations. `CertificateAcceptance` then accepts that certificate's hash; the acceptance itself keeps its layout. A transfer attempt ends with `CeremonyAbort` like any other attempt; `AccountClosed` does not apply to it.
