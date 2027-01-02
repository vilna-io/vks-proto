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

The hub coordinates signer nodes ("nodes" below); each node holds key shares and signs only what it verified itself. `SignerRelay.Connect` is the relay RPC: one bidirectional stream of `SignerFrame` (node to hub) and `HubFrame` (hub to node). Key discovery uses authenticated stream traffic: `SignerFrame.signer_bundle_request` (11) carries a nonzero raw 16-byte UUID `request_id` at field 2; `HubFrame.signer_bundle_result` (14) returns that UUID and exactly one response/error outcome. Empty lookup rosters remain representable. Applications reject duplicate identities and require complete, fingerprint-verified bundles.

`SignerSupportService.GetSupportPolicy` is a unary operation on the same TLS endpoint. It takes no credentials and returns the hub's support policy as opaque bytes with a 64-byte `identity_signature`. The bytes are the canonical support policy encoding defined by the `support` package of the [vks-core](https://github.com/vilna-io/vks-core) library. The signer verifies the signature with the hub identity key it enrolled with before it reads the policy. On `UNIMPLEMENTED` or any other error from this operation, the signer treats the policy as unavailable, keeps working and retries later. The operation never gates signing.

`SignerEnrollmentService.BeginEnrollment` and `CompleteEnrollment` use the same TLS endpoint and operation-owned request/response messages. Applications implement token parsing, credential checks, challenge reconstruction, replay handling, and gRPC error classification. Operator registration identifiers do not enter this protocol.

The schemas fix field numbers, canonical bytes, and Unix millisecond timestamps. The schema does not pin `protocol_version`: it must be greater than 0, and each receiver decides which versions it supports. Structural Protovalidate rules reject missing required identities/artifacts, malformed fixed-size bytes and values above the stated bounds. They do not require a frame payload case or, except where [Reading rules](#reading-rules) says so, a defined enum value. Zero epochs/counters and absent or explicitly empty error correlations remain representable. Generated gRPC bindings do not install validation: receivers validate every frame before dispatch, and frames that fail validation are refused. Structural validity alone does not authenticate a signed artifact.

## Handshake and replay resistance

The signer speaks first. Before sending `SignerHello`, it increments and durably persists `session_generation`. The hello carries `signer_id`, `hub_id`, that generation, `protocol_version`, `sent_at_unix_ms`, an `identity_signature` over canonical `SignerHelloBody`, and a fresh 32-byte challenge in `hub_nonce`. It also announces `release_version` (`MAJOR.MINOR.PATCH`, no `v` prefix or suffix) and `capabilities`. The protocol number this contract defines is 1.

The hub validates the signer against its catalogue, its own hub identity, the protocol version, signature, timestamp skew window, and generation. It durably records the accepted generation before answering. An equal or lower generation produces `SESSION_PREEMPTED` without changing state; a strictly newer generation preempts the older stream.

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

A signer sends one `SignerHello` per stream. The hub answers a second one on the same stream with `PROTOCOL_ERROR_CODE_IDENTITY_MISMATCH` and ends the session.

Until the hello exchange completes, the only frames accepted are `SignerHello` from the signer and `HubHello`, `UpdateRequired` or `ProtocolError` from the hub. Any other frame, including one with no recognised payload, ends the attempt. The `UNSUPPORTED_MESSAGE` answer applies only after the handshake. `UpdateRequired` is valid only as the answer to a hello, and it is the only form of a release refusal.

## Version, capabilities and support data

Release version, capabilities and support status describe a build for compatibility decisions. They are not an authorization. A receiver must not grant access, skip a signature check or relax a validation rule because a peer announced a release or a capability. A signer is admitted by its catalogue entry and signed identity.

The capabilities this contract defines are the network families, `family.<family>.v1`: a node announces the families its build can serve, and the hub uses them to decide which nodes may hold an account of a family. Every operation of protocol 1 is implied by the protocol number and needs no capability. A reader keeps well-formed capability names and release strings it has never seen; only malformed strings fail validation. A signer release newer than the hub's policy knows is not an error: the signer may update before the hub does.

## Reading rules

The schema only grows. Fields, frame cases, enum values and operations are added; existing numbers are not reused or repurposed. A reader therefore keeps what it does not know:

- After the handshake, a frame whose payload case the receiver does not recognise decodes with an empty payload and passes validation. The receiver answers `PROTOCOL_ERROR_CODE_UNSUPPORTED_MESSAGE` and keeps the session. It does not close the stream or treat the frame as a protocol violation.
- A receiver never answers a `ProtocolError` with a `ProtocolError`. After the handshake, it logs a `ProtocolError` code it does not know and keeps the session. A `ProtocolError` received before the hello exchange completes ends the attempt, whatever its code.
- `NotYetReason` and `RefusalReason` are closed: the schema refuses a value it does not define (`defined_only`), so a receiver refuses such an answer. Every other enum value the receiver does not recognise is read as unknown. This covers `SupportState`, `SignerNameStatus`, `ProtocolErrorCode` and `SignerBundleError`. Where a value decides whether to sign, unknown means refusing that operation only. The session continues.
- Unknown fields are preserved by the Protobuf runtime.
- `ProtocolError.code`, `SignerBundleResult.error` and the reasons of `NotYet` and `Refused` reject 0 (unspecified).
- `SignerBundleResult.outcome` may be empty. An empty outcome means the lookup failed in a way this reader does not know. The signer treats the request as failed and may request again.
- `VaultRevisionNotice.outcome` may be empty. An unset outcome and one the reader does not recognise mean the same: the signer acts on nothing. `proposed` is a recognised outcome, but it is evidence of nothing: it only lets the signer's operator record the signer's removal, as described in [Vault versions](#vault-versions).
- Unsigned routing fields never override the signed artifact they accompany. Account, vault, attempt and hash fields next to an artifact tell the receiver where the frame belongs. The receiver takes these values from the verified artifact; a routing field that disagrees with it changes nothing, and some frames are refused for it, as [Accounts and changes of access](#accounts-and-changes-of-access) describes.
- `AccountManifest.attempt_id`, `starts_at_unix_ms`, `attempt_deadline_unix_ms`, `base_key_epoch`, `spent_epoch_proofs` and `quorum_signer_ids` are unsigned. No signature or hash of the manifest covers them, and the core `AccountManifest` does not contain them. Each spent-epoch proof is a signed artifact of its own, which the receiver verifies itself.
- A field may be added additively only outside a signed body. A new signed field changes the signed encoding, which an older peer cannot verify, so it needs a new `protocol_version`.

## Message size

Every frame must fit the receiver's message size limit: 4 MiB (4,194,304 bytes) unless a deployment configures another. A larger frame fails the receive at the transport, which ends the stream, not only that frame. Because every frame is bounded by that limit, fields that carry an exact signed artifact have no per-field maximum, except where the artifact has a fixed size: a canonical `CertificateAcceptance` is exactly 206 bytes and a canonical `CertificateStored` exactly 134 bytes, and the schema bounds them there. A per-field maximum for any other artifact would freeze its size into the wire contract. The artifact decoders of the [vks-core](https://github.com/vilna-io/vks-core) library bound most of these artifacts; the account certificate and the address inside a key attestation have no byte bound there and are limited by the transport alone.

The largest legal size of some frames under the schema's count and length rules is below. A figure marked "schema" follows from the schema alone. A figure marked "core" also depends on the largest artifact the core decoders accept; a vault manifest of five participants is at most about 1.33 KB. A figure marked "estimate" rests on an artifact with no exact byte bound: the address in a key attestation is taken as at most 128 bytes. Every figure is approximate, and sizes are given in the unit that reads most naturally for each.

| Frame | Largest legal size | Basis |
| --- | --- | --- |
| `VaultLineageRequest` | 18 B | schema |
| `SignerAnswer` | about 0.3 KB | schema |
| `KeyAttestation` | about 0.62 KB | estimate |
| `VaultRevisionNotice` | about 2.45 KB | core |
| `VaultConflictReport` | about 4.9 KB | core |
| `VaultLineage` | about 157 KB | core |

In `AccountManifest`, `spent_epoch_proofs` adds at most five `CertificateAcceptance` messages: one proof takes 278 bytes on the wire and five take 1,390 bytes, about 1.4 KB per frame (schema). `quorum_signer_ids` adds at most five 16-byte ids, 90 bytes.

## Signed identities and unsigned metadata

The canonical encodings of the signed bodies are defined by the [vks-core](https://github.com/vilna-io/vks-core) library. Besides the identity and session fields described above, the bodies sign these fields:

- `SignerHelloBody` signs `SignerHello.release_version` and `capabilities`. Capabilities are signed in the order sent, and that order must be strictly ascending by byte order. The schema only checks that they are unique. The receiver refuses a hello whose list is not ascending.
- `HubHelloBody` signs `HubHello.hub_release_version` and all six `SupportStatus` fields: `state`, `latest_release`, `supported_until_unix_ms`, `update_required`, `reason` and `detail`.
- `UpdateRequired` is a signed body of its own. It signs `hub_id`, `signer_id`, `hello_nonce`, `minimum_release`, `reason`, `detail` and `sent_at_unix_ms`.

`SignerHello.backend_descriptors` (field 9) lists every signing suite the node's build implements, one to eight entries. Each `SignerBackendDescriptor` carries `suite`, a `protocol.Suite` of the core library such as `cb-mpc/ecdsa-mp-ac/v1` (required, at most 64 bytes), and `backend` and `version`, informational text about the build (at most 64 and 256 bytes) that decides nothing. The list is unsigned and outside `SignerHelloBody`. Each hello replaces the previous list rather than merging or accumulating entries. The hub uses the suites to decide whether every participant of a vault can hold an account whose address format needs a suite, and derives everything else, such as the curve, from the suite. `HubHello` does not acknowledge these descriptors. The signed key attestations checked against the account manifest remain the binding check; metadata cannot substitute for it.

`SignerHello.name` (field 8, at most 256 bytes) is unsigned display metadata outside `SignerHelloBody`, set by the node's administrator. The authenticated session identifies its sender, but the name carries no authentication authority. The hub applies its own name rules and never refuses a session for a name. `HubHello.signer_name` (field 8) returns the catalogue name, or empty if none is held; `signer_name_status` (field 9) reports unspecified, accepted, or conflict; a receiver reads other values as unknown. A case-insensitive conflict with another enrolled signer's name leaves the existing catalogue entry unchanged. Enrollment, key generation and signing decisions must not depend on display names.

## Acknowledgements and lifecycle controls

`RelayStored` and `RelayAccepted` carry `message_id` and `attempt_id` at fields 1 and 2. Their frame cases are `HubFrame.relay_stored = 9` and `SignerFrame.relay_accepted = 10`. Storage and admission acknowledgements have distinct meanings; a generic acknowledgement must not replace them.

`AccountClosed` (`HubFrame` 12) is the hub's statement that an account that never became active is over: failed, expired or aborted. It carries `account_id` and `account_manifest_hash` (ASCII `sha256:<lowercase hex>`), without a reason or a close timestamp. It is idempotent, derived from committed state and repeated on connect and on every reconciliation tick. A node retires on it a provisioning account whose key generation it took part in. It answers with silence a repeat for an account it already retired and a frame for an account it does not hold. For an active account, and for an account it is becoming a holder of through a change of access, it refuses the frame with `REFUSAL_REASON_CHECK_FAILED` and changes nothing. `AccountClosed` does not end a session of an active account; `CeremonyAbort` does.

`CeremonyAbort` (`HubFrame` 13) is the hub's statement that one session is over: expired, replaced by a new run or closed by a reported failure. It carries only `attempt_id`, `account_id` and `account_manifest_hash`; for a change of access the hash is that of the session's own account manifest. It is idempotent, derived from committed state, repeated until the session's own deadline and silent afterwards. It carries no reason: the node records its own. `ActivationRequest.attempt_deadline_unix_ms` is the self-test's own deadline, and no participant extends it.

## Node answers

`SignerFrame.answer` (15) carries a `SignerAnswer`: a node's answer to work the hub delivers to it. It names the subject and says "not yet" with a reason, "refused" with a reason, or, for a final certificate, "stored" with a signed statement. Silence means only absence or overload.

The subject is one of:

- `vault_version`: a vault and a version's hash, for an invitation, a revision notice or a lineage;
- `attempt`: an account and a session (a key generation, a change of access, a self-test or a signing attempt), also for a relay envelope of one;
- `certificate`: an account, a key epoch and a certificate hash, draft or final;
- `intent`: an account and a transaction intent the hub asked a decision on;
- `account`: an account, for an `AccountClosed`.

`NotYetReason` says why a node cannot take the subject now but expects to later: `VAULT_VERSION_BEHIND` (the node does not yet hold, as final, the vault version the subject needs), `ACCOUNT_STATE_BEHIND` (it does not yet hold the account state, a certificate, the subject builds on), `WINDOW_LIMIT` (its own limit for this account in its current window is spent) and `VERSION_UNDECIDED` (its managers have not decided on the vault version the subject needs). `RefusalReason` says why a node will not take the subject: `NOT_PARTICIPANT` (it holds no seat the subject needs, or does not know the subject), `NO_SHARE` (it holds no share of the account state the subject needs), `ACCOUNT_LIMIT` (taking the subject would exceed its limit of accounts), `CHECK_FAILED` (the subject did not pass its checks), `VERSION_LEFT` (the subject is under a vault version the node has left for a later final one) and `ATTEMPT_FAILED` (the node's run of the session ended without a result: the library failed, the run's live state was lost, or the run's deadline passed; a new run is needed). Both sets are closed.

`stored` carries an exact signed canonical core `CertificateStored`: the node's statement that it verified the final certificate the subject names, with every holder's acceptance, and stored it. The schema allows `stored` only with a `certificate` subject (rule `answer.stored_names_certificate`).

Rules for both sides:

- An answer changes only the pace at which the hub delivers that subject to this node and what the hub shows its operator. No answer closes an account, spends another node's tries or changes the state of a vault version.
- "Not yet" and "refused" are unsigned: they are the node's word about itself on its own authenticated stream. After either about an attempt, a certificate, an intent or an account, the hub holds that subject back from this node for a while within the session. Relay envelopes and the `CeremonyAbort` of a held attempt are still delivered, a new subject (a new attempt, a later certificate) is not held, and a new session starts with no holds.
- An answer about a vault version holds nothing. The invitations, revision notices and lineages that name the version keep the pace the hub gives them whatever the node answered: what ends "undecided" or "behind" for a version is the node's own progress or its managers' decision, and the node sends its acceptance or rejection only in reply to a frame about the version: an invitation, or a revision notice that the client stopped the revision.
- A node does not withhold an answer because it answered the subject before: it answers each arrival as its row of the table below says.
- A node answers an unknown subject and a subject of another vault alike (`REFUSAL_REASON_NOT_PARTICIPANT`): the reason tells the hub nothing it does not already know. A node never acts on the hub's reading of an answer.
- The hub drops and counts, creating no state, an answer whose subject it has not delivered to this node, and a stored statement that names another account, key epoch or certificate hash than the subject. The hub admits a node's frames at a bounded rate, and every frame but a heartbeat counts against it, answers included: a node over the rate has its stream ended with the gRPC status `RESOURCE_EXHAUSTED` and no `ProtocolError`, so a flood costs only the sender's stream. The hub sends no frame in reply to an answer, except `PROTOCOL_ERROR_CODE_CONTROL_OVERLOAD` when a fault of its own keeps it from taking the answer in; that answer holds nothing, and the subject arrives again.
- A draft and its final certificate have one hash and so one subject; "stored" is valid only for a certificate the hub holds as final.
- "Stored" stops the routine resending of that certificate to this node and lifts the holds of its account in the session. It is not permanent: when the node later answers `NOT_YET_REASON_ACCOUNT_STATE_BEHIND`, `REFUSAL_REASON_NO_SHARE` or `REFUSAL_REASON_NOT_PARTICIPANT` to another subject of that account the hub delivered (an attempt, an intent, an `AccountClosed` or the draft certificate of a change of access), the hub clears its mark and delivers the account's current final certificate, with its predecessors if needed, once more within its per-node delivery pace. An answer about any other certificate of the account clears nothing. The same answer to the account's current final certificate itself stops its delivery to this node until the account has a later final certificate or such an answer to another subject clears the mark. The hub never takes a stored statement as evidence that the node holds the account.

Which hub frame is answered how. Every answer names the subject in the column "Subject"; silence is allowed only where a row says so. A frame whose artifact does not decode is answered `CHECK_FAILED` when the frame's own fields name the subject, as the attempt of an account manifest does; an invitation or an account certificate that does not decode names no subject and gets silence.

| Hub frame (field) | Subject | Not yet | Refused | Other answer |
| --- | --- | --- | --- | --- |
| `vault_invitation` (3) | `vault_version` | `VERSION_UNDECIDED` while the managers have not decided; `VAULT_VERSION_BEHIND` for a later version whose previous version the node does not hold as final | `NOT_PARTICIPANT` (not named in the version); `CHECK_FAILED` (manifest invalid, conflicting lineage); `VERSION_LEFT` (the version continues one the node left) | the node's latest signed decision in `vault_acceptance` (3) |
| `vault_revision_notice` (16), `vault_lineage` (17) | `vault_version`; for a lineage, the frame's vault and the hash of the last version it carries | `VAULT_VERSION_BEHIND` when the lineage does not reach the node's current version; `VERSION_UNDECIDED` while the version waits for a decision of the node's managers or operator | `NOT_PARTICIPANT` (a notice of a vault the node does not know, or a version that gives the node no seat); `CHECK_FAILED`; `VERSION_LEFT` (the vault continued without the node) | none otherwise: silence for a frame the node applied or already holds, and for a lineage a new participant keeps until its invitation arrives; a conflict report when it records one; the node's own rejection in `vault_acceptance` (3) when a `client_stopped` notice reaches a participant that has not decided |
| `account_manifest` (4), key epoch 0 | `attempt` | `VAULT_VERSION_BEHIND`; `VERSION_UNDECIDED` | `NOT_PARTICIPANT`; `ACCOUNT_LIMIT`; `CHECK_FAILED` (manifest differs from one admitted, suite unsupported, deadlines invalid); `ATTEMPT_FAILED` | `key_attestation` (12) when the run succeeds; silence while this node's run is pending or running |
| `account_manifest` (4), key epoch above 0 | `attempt` | `VAULT_VERSION_BEHIND`; `ACCOUNT_STATE_BEHIND` (no certificate at `base_key_epoch` yet); `WINDOW_LIMIT` (own per-window limits) | `NOT_PARTICIPANT`; `NO_SHARE` (a holder that stays in the new version and holds no share of the active state); `ACCOUNT_LIMIT` (a holder new to the account); `CHECK_FAILED` (T, base key epoch, key epoch window, proofs, account id, address format or suite fail the checks of [Accounts and changes of access](#accounts-and-changes-of-access)); `VERSION_LEFT`; `ATTEMPT_FAILED` | `key_attestation` (12) when the run succeeds and the new share's public key equals the account's; silence while this node's run is pending or running |
| `mpc_relay` (5) | `attempt` | none: an envelope of an attempt the node has not admitted is dropped with silence | `ATTEMPT_FAILED` (the run is over at this node) | `relay_accepted` (10); `protocol_error` `ENVELOPE_REPLAY` or `INVALID_ENVELOPE` for the envelope itself |
| `activation_request` (6) | `attempt` (the self-test attempt) | `ACCOUNT_STATE_BEHIND` (no share of the state under test yet); `WINDOW_LIMIT` (self-test budget spent) | `NOT_PARTICIPANT`; `NO_SHARE`; `CHECK_FAILED`; `VERSION_LEFT` (the node's vault moved past the version under test); `ATTEMPT_FAILED` | `activation_attestation` (5); silence while this node runs it, while it is busy with another self-test or has spent its rate of self-test admissions, and for a challenge that does not decode, which names no account to answer about |
| `account_certificate` (7), draft | `certificate` | `VAULT_VERSION_BEHIND`; `ACCOUNT_STATE_BEHIND` (predecessor not held); `WINDOW_LIMIT` (acceptance budget spent) | `NOT_PARTICIPANT`; `NO_SHARE` (no share of that state, for example a node raised from an old snapshot); `CHECK_FAILED` (the draft fails the core draft or successor checks or the own-share comparison); `VERSION_LEFT` (the node's vault moved past the draft's version) | `certificate_acceptance` (6) |
| `account_certificate` (7), final | `certificate` | `VAULT_VERSION_BEHIND`; `ACCOUNT_STATE_BEHIND` | `NOT_PARTICIPANT`; `NO_SHARE`; `CHECK_FAILED` | `answer.stored` once it verified and stored it |
| `transaction_decision_request` (10) | `intent` | none | `NOT_PARTICIPANT`; `CHECK_FAILED` (intent invalid for the family) | `transaction_approval` (7) once the managers decide; silence until then |
| `signing_attempt_request` (11) | `attempt` | `ACCOUNT_STATE_BEHIND` | `NOT_PARTICIPANT`; `NO_SHARE`; `CHECK_FAILED`; `ATTEMPT_FAILED` | `transaction_result` (9) from the result party; silence from every other party of a session that succeeded, and while this node runs it |
| `account_closed` (12) | `account` | none | `CHECK_FAILED` (the node holds the account active, or is becoming a holder of it through a change of access) | silence for a repeat, a provisioning account it retired, or an account it does not hold |
| `ceremony_abort` (13) | none | none | none | silence |

## Vault versions

The frames for vault versions let a vault change its composition. The signed artifacts they carry and the checks on them are defined by the [vks-core](https://github.com/vilna-io/vks-core) library. A receiver verifies every signed artifact itself. The other fields of these frames are unsigned.

Terms used here and in the schema comments:

- A vault **version** is one exact canonical core `VaultManifest`. The versions of a vault form its lineage from depth 0; each later version names its previous one. A signer treats a version as **final** only when both hold: it has itself verified the acceptance of every participant of that version, under the identity key whose fingerprint the version records for that participant; and the version follows, through a lineage the signer verified itself, from the signer's own current final version of that vault, or, for a signer that holds none yet, from a version or vault hash it trusts by other means, with every step a valid successor. A version that only carries valid acceptances of its own participants proves nothing about the vault it claims to continue. The first version is the exception to the first condition for its own participants: a signer whose managers accepted the first version treats it as its current final version from that acceptance on, and keeps the other participants' acceptances when a lineage it verified brings them. This gives no participant a key it did not agree to: an account key is generated only with every holder of the version taking part, and a holder takes part only under its own current final version.
- A **seat** is a place in the vault's access rule, named `urn:vks:seat:<uuid>`. The seat's **holder** is the signer a version assigns to it.
- The **client** is the party that decides a vault's composition. It asks the hub for a new version and may stop a revision.
- A signer's **managers** are the people who decide on that signer's behalf, for example whether it accepts or rejects a proposed version.
- A signer's **operator** is the person who runs the signer node.

Apart from its own decision on a proposed version, a signer signs nothing on a version that is not final for it. Identity keys that arrive with signed decisions and attestations are checked against the identity fingerprint the relevant version records for that signer before any signature is verified.

The schema requires an identifier in these frames to be 16 bytes long. It does not refuse the all-zero identifier: a receiver refuses that one itself.

- `HubFrame.vault_invitation` (3) carries the first version of a vault (sequence 0) or a later version (a larger sequence naming its previous version). A signer answers an announced version with the latest decision it holds on that version, also after the version's deadline: a rejection it signed after an acceptance is the answer, not the acceptance. A signer whose managers have not decided answers `NOT_YET_REASON_VERSION_UNDECIDED`, and the other answers follow [Node answers](#node-answers).
- `HubFrame.vault_lineage` (17) carries every version of one vault, depth 0 first, always complete. The hub sends it to a new participant before a proposal, on connect, and in answer to `SignerFrame.vault_lineage_request` (14). The hub answers a request only from a signer that holds a seat in a version of the vault or that a version removes. Any other request gets no answer: a vault the hub does not know and a vault the signer has no part in look the same. The receiver verifies the whole chain. It also checks that the first version matches a version or vault hash it already trusts and that the last version is the current one it expects, because every prefix of a genuine lineage verifies too. A final version carries the acceptance of every one of its participants, and the receiver verifies each of them.
- `HubFrame.vault_revision_notice` (16) is the hub's statement of where a proposed version stands. It goes to the version's participants and to the participants of the previous version that the version removes, and it is repeated on connect. The outcomes are:
  - `accepted_by_all`: every participant's acceptance. The receiver verifies each one, and treats the version as final only as defined above.
  - `rejected`: the rejections that ended the version. A signer acts on a rejection only after it has verified that it is a rejection of this version's hash, signed by a participant of this version under the identity key whose fingerprint the version records for that participant. An unverified rejection changes nothing; in particular, it does not release the signer's own acceptance.
  - `expired_incomplete`: the version expired before every participant accepted it. It carries the acceptances the hub holds. It is a hub statement, only a precondition for a signer's managers to revoke the signer's acceptance, and never evidence that the version is final.
  - `client_stopped`: the client stopped the revision. It is the hub's statement and never evidence that the version is or is not final. It asks participants that have not decided to reject the version and does not withdraw a version that every participant accepted.
  - `proposed`: the proposed version itself, unsigned. It goes only to participants of the previous version that the proposal removes, so that the operator of such a signer can record its removal. The signer accepts that record only if the hash the operator entered equals the hash of this manifest, the manifest's previous version is the signer's current one, the version is not withdrawn, and the signer holds no other live acceptance or record on that previous version. It is never a decision, never evidence of acceptance or finality, and never makes the signer act on the version.
- `SignerFrame.vault_conflict_report` (13) is a signer's unsigned report of two versions of one vault at the same depth. The proof is the signed decisions inside: `own_version` is the reporter's final version at that depth, and `conflicting_version` is another version at that depth, with all its acceptances. A signer sends the report when it records the conflict and once in every later session while the record exists. The report has no answer.

## Accounts and changes of access

An account's key is held in shares by the holders of a vault version. `HubFrame.account_manifest` (4) starts one hub-minted session for an account: a key generation at key epoch zero, or a change of access at a key epoch above zero, which moves the account from the holders of its active state to the holders of the vault's current final version. `manifest_canonical` is the exact canonical core `AccountManifest`; the node verifies the vault hash inside it itself. `key_epoch` is a routing projection of the manifest's own key epoch; a node refuses a frame whose `key_epoch` differs from the manifest's. An account stands on the vault version of its active state and signs with that version's holders, including holders a later version removed, until a change of access moves it.

Sessions. The relay carries the rounds of four session kinds, each named by `attempt_id`: a key generation and a change of access (both started by `AccountManifest`), a self-test (`ActivationRequest`) and a signing attempt (`SigningAttemptRequest`). A recipient admits an envelope only to the live run of the attempt its header names, with the header's account, account manifest hash and key epoch equal to that run's; an envelope of another attempt, including an earlier run of the same account, is refused before the library sees it. An envelope of an attempt the node has not admitted is dropped and answered with silence; the node stores nothing for it and the hub delivers it again.

Signer lists. Every signer list the hub sends, the set T of a change of access and the quorums of a self-test and of a signing attempt, is unique and strictly ascending by byte order, and a node refuses any other list. The schema checks uniqueness; the node checks the order.

A change of access:

- keeps the account id, the address format and the suite of the certificate at `base_key_epoch`; a node that holds that certificate refuses a manifest that changes any of them before it stores anything. `base_key_epoch` (7) is the key epoch of the account's active state the change starts from, zero with key epoch zero and below `key_epoch` otherwise (rule `base_key_epoch_below_key_epoch`); the node checks it against the certificate it holds for that key epoch and treats it as evidence of nothing.
- is run by the set T, `quorum_signer_ids` (9): the signer ids of the holders of the account's active state that run the change, one to five, empty with key epoch zero and not empty above it (rule `quorum_signer_ids_only_for_change`). T must be a set of holders of the active state that keep a seat in the new version and satisfy the old access rule. The node never derives or changes T itself.
- takes the signing library's inputs from the node's own verified records, never from the frame: the old access structure from the vault version of the certificate at `base_key_epoch`; the new access structure from the node's own current final version of the vault; the job roster and the party names of the new version's holders, together with T; and, for a holder of the active state, its own key share of that state. The job roster is the participants of the new version ordered by signer id bytes, and a holder's party name for the library is `urn:vks:signer:<signer id>`. The frame contributes only the attempt id, T and the deadlines, each checked.
- gives the library no expected public key: every holder compares the public key of its new share with the public key of the certificate at `base_key_epoch` before it signs a key attestation.
- admits a node only if the manifest names its current final version, it holds a seat in it, the account belongs to the vault, and T satisfies the rule above. A holder of the active state is in T only if it holds a share.

Key epochs and retries:

- A node admits a change at a key epoch above its floor and at most 16 above it. The floor is the greater of `base_key_epoch` and the greatest key epoch for which the node itself signed a certificate acceptance of the account.
- `spent_epoch_proofs` (8) may raise the floor for one judgement. Each entry is an exact signed canonical core `CertificateAcceptance` of this account by a holder of the vault version the manifest names, at most one per holder and five in all; the schema refuses them with key epoch zero (rule `spent_epoch_proofs_only_for_change`). The node verifies each under the identity key its own record of that version gives the proof's signer and refuses the frame, storing nothing, if any proof fails or two have one signer. From valid proofs it raises its floor for this one judgement: to the greatest proof key epoch above the floor and at most 4,294,967,296 above it; and, without that limit, to the greatest key epoch `v` such that the signers of the proofs at or above `v` are a set the version's access rule authorizes. It stores nothing from a proof. A proof that raises nothing is not an error.
- `attempt_id` is the session number. A run whose session failed is never continued: a new run gets a new `attempt_id` and starts again from the shares of the account's active state. A node answers a repeat of a request it holds a run of from that run, ended or not, and refuses another request under an `attempt_id` it holds a run of.
- A node keeps one live change run per account. Above key epoch zero, while the node has signed no certificate acceptance at a key epoch, a new run at that key epoch may carry the same manifest or a new one; either way it has a new `attempt_id`, the node erases the pending share of any earlier run at that key epoch, and T may differ. Once the node has accepted a certificate at key epoch `k`, every new run is above `k`.
- `attempt_deadline_unix_ms` is capped by the account manifest's own expiry. A node runs a change of access until the deadline of the frame that admitted it: a repeat of the request, also with a later deadline, does not extend it. After the deadline the hub starts a new run under a new `attempt_id`, which counts against the node's runs of the account.

Key attestations, self-test and certificates:

- `SignerFrame.key_attestation` (12) carries an exact signed canonical core `KeyAttestation`: a seat holder's statement about the account key it holds a share of, with the public part of its share and the session id its signing library returned for the run that produced the share. Every holder of the account's version sends one when its run succeeds, for a key generation and for a change of access. A node signs a key attestation only for a run whose result it checked: for a holder new to the account, the share's public key equals the account's key in the certificate it verified. The hub builds the account's certificate once every holder of the version has sent one for the attempt and they agree, including on the session id, and refuses an attestation whose seat is not the sender's seat in that version. Receivers check the identity key inside against the fingerprint the version records for that signer before they verify the signature.
- `HubFrame.activation_request` (6) carries an exact canonical core `ActivationChallenge` and asks one minimal quorum to sign it, as the self-test of a key generation or of a change of access. The hub mints a self-test attempt for each minimal quorum of the version, and for a change of access never while a signer of the quorum has another self-test in progress. For one run a node takes part in one self-test of a quorum at a time and in none once one succeeded; a self-test that ended without success may be asked again under a new `attempt_id`, within the node's self-test budget of the account. The signer with the smallest id in `quorum_signer_ids` is the result party; it sends the quorum's signature (at most 256 bytes) in `quorum_signature` of its own `ActivationAttestation` (5), and the hub verifies it under the account's public key. The self-test's deadline is its own and is never extended by a participant.
- `HubFrame.account_certificate` (7) carries an exact canonical core `AccountCertificate`. Without acceptances it is a draft the holders verify and accept with `SignerFrame.certificate_acceptance` (6); with every holder's acceptance it is final. A holder of an account's new state receives the final certificate of the active state before the manifest of a change. The canonical `CertificateAcceptance` is exactly 206 bytes.
- A node answers a final certificate it verified and stored with `answer.stored`: a signed `CertificateStored` (exactly 134 canonical bytes) for that account, key epoch and certificate hash. A node signs it only for a final certificate it verified and stored, including the certificate of the active state a holder new to the account receives. The hub uses it only to stop the routine resending of that certificate to the node, and clears that mark as [Node answers](#node-answers) describes.

`HubFrame.transaction_decision_request` (10) asks the node's managers for a decision on an intent before any signing attempt exists; the intent owns the account, account manifest and key epoch, and the node answers with the signed `transaction_approval` (7). `HubFrame.signing_attempt_request` (11) announces a hub-minted signing attempt after approvals; its deadline never extends the intent's expiry, and the result party sends the exact immutable `transaction_result` (9).

## What a hub frame can never do

The node validates every frame against the schema, then every artifact with the core library, then against its own records. The hub is not trusted:

- Nothing the hub sends ends the node process or runs code on it: a frame that fails validation is refused; a `ProtocolError` is logged; `UpdateRequired` ends the session and the node keeps running; an oversized frame ends the stream and the node reconnects.
- The library inputs of a change of access come from the node's own verified records, never from the frame: the old access structure (the base certificate's version), the new access structure (its current final version), the job roster and the party names of the new version's holders together with T, and, for a holder of the active state, its own key share. The library accepts no expected public key; the frame contributes only the attempt id, T and deadlines, each checked.
- An envelope of an attempt the node has not admitted is dropped with silence and nothing is stored for it, so no hub frame makes the node allocate without bound.
- A node answers a repeat of a request it holds a run of from that run, ended or not, and refuses another request under an attempt id it holds a run of.
- A node signs a key attestation only for a run whose result it checked: the new share's public key equals the account's key in the certificate it verified.
- A node signs `CertificateStored` only for a final certificate it verified and stored.
- A node signs nothing on a vault version that is not final for it, except its own decision on a proposed version.
