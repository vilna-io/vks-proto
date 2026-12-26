package relayv1

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
)

const packageName protoreflect.FullName = "vks.relay.v1"

func TestSignerRelayHasOnlyTheApprovedMethods(t *testing.T) {
	t.Parallel()

	service := serviceDescriptor(t, "SignerRelay")
	if service.Methods().Len() != 1 {
		t.Fatalf("SignerRelay method count = %d, want 1", service.Methods().Len())
	}

	connect := service.Methods().ByName("Connect")
	if connect == nil {
		t.Fatal("SignerRelay.Connect is missing")
	}
	if !connect.IsStreamingClient() || !connect.IsStreamingServer() {
		t.Fatalf("SignerRelay.Connect streaming = (client %t, server %t), want bidirectional",
			connect.IsStreamingClient(), connect.IsStreamingServer())
	}
	assertMessageIdentity(t, connect.Input(), "SignerFrame")
	assertMessageIdentity(t, connect.Output(), "HubFrame")

}

// TestSignerBundleCarriesBothPublicKeyFingerprints checks that the untrusted discovery
// bundle carries both the signer identity key and encryption key. Consumers must verify
// their fingerprints against the accepted immutable manifest before use.
func TestSignerBundleCarriesBothPublicKeyFingerprints(t *testing.T) {
	t.Parallel()

	assertFields(t, "SignerBundle", map[protoreflect.FieldNumber]fieldContract{
		1: {"signer_id", protoreflect.BytesKind, false},
		2: {"identity_public_key", protoreflect.BytesKind, false},
		3: {"encryption_public_key", protoreflect.BytesKind, false},
	})
}

// TestStreamFramesUseExplicitPayloadOneofsAndPreserveWireCases checks stable payload
// field numbers, including the distinct relay_accepted and relay_stored acknowledgements.
// The current Vault/Account contract must not reintroduce group-named cases.
func TestStreamFramesUseExplicitPayloadOneofsAndPreserveWireCases(t *testing.T) {
	t.Parallel()

	assertOneofCases(t, "SignerFrame", map[protoreflect.FieldNumber]string{
		1:  "signer_hello",
		2:  "heartbeat",
		3:  "vault_acceptance",
		4:  "mpc_relay",
		6:  "dkg_attestation",
		7:  "activation_attestation",
		8:  "certificate_acceptance",
		9:  "transaction_approval",
		10: "protocol_error",
		11: "transaction_result",
		12: "relay_accepted",
		13: "signer_bundle_request",
		14: "key_attestation",
		15: "vault_conflict_report",
		16: "vault_lineage_request",
		17: "recovery_key_announcement",
		18: "backup_inventory",
		19: "share_backup",
		20: "backup_attestation",
		21: "share_restore_part",
		22: "share_restore_attestation",
	})
	assertReservedNumber(t, "SignerFrame", 5)

	assertOneofCases(t, "HubFrame", map[protoreflect.FieldNumber]string{
		1:  "hub_hello",
		2:  "heartbeat",
		3:  "vault_invitation",
		4:  "account_manifest",
		5:  "mpc_relay",
		8:  "activation_request",
		9:  "account_certificate",
		11: "protocol_error",
		12: "relay_stored",
		13: "transaction_decision_request",
		14: "signing_attempt_request",
		15: "account_closed",
		16: "ceremony_abort",
		17: "signer_bundle_result",
		18: "update_required",
		19: "vault_revision_notice",
		20: "vault_lineage",
		21: "backup_inventory_request",
		22: "backup_round_start",
		23: "share_backups",
		24: "share_restore_request",
		25: "share_restore_bundle",
		26: "own_decisions",
		27: "backup_round_result",
	})
	assertReservedNumber(t, "HubFrame", 6)
	assertReservedNumber(t, "HubFrame", 7)
	assertReservedNumber(t, "HubFrame", 10)

	// Pin message types as well as oneof field names.
	assertOneofCaseTargetsMessage(t, "HubFrame", 15, "AccountClosed")

	assertOneofCaseTargetsMessage(t, "HubFrame", 16, "CeremonyAbort")

	assertOneofCaseTargetsMessage(t, "HubFrame", 18, "UpdateRequired")

	assertOneofCaseTargetsMessage(t, "SignerFrame", 15, "VaultConflictReport")
	assertOneofCaseTargetsMessage(t, "SignerFrame", 16, "VaultLineageRequest")
	assertOneofCaseTargetsMessage(t, "HubFrame", 19, "VaultRevisionNotice")
	assertOneofCaseTargetsMessage(t, "HubFrame", 20, "VaultLineage")

	assertOneofCaseTargetsMessage(t, "SignerFrame", 17, "RecoveryKeyAnnouncement")
	assertOneofCaseTargetsMessage(t, "SignerFrame", 18, "BackupInventory")
	assertOneofCaseTargetsMessage(t, "SignerFrame", 19, "ShareBackup")
	assertOneofCaseTargetsMessage(t, "SignerFrame", 20, "BackupAttestation")
	assertOneofCaseTargetsMessage(t, "HubFrame", 21, "BackupInventoryRequest")
	assertOneofCaseTargetsMessage(t, "HubFrame", 22, "BackupRoundStart")
	assertOneofCaseTargetsMessage(t, "HubFrame", 23, "ShareBackups")
	assertOneofCaseTargetsMessage(t, "HubFrame", 26, "OwnDecisions")
	assertOneofCaseTargetsMessage(t, "HubFrame", 27, "BackupRoundResult")

	assertOneofCaseTargetsMessage(t, "SignerFrame", 14, "KeyAttestation")
	assertOneofCaseTargetsMessage(t, "SignerFrame", 21, "ShareRestorePart")
	assertOneofCaseTargetsMessage(t, "SignerFrame", 22, "ShareRestoreAttestation")
	assertOneofCaseTargetsMessage(t, "HubFrame", 24, "ShareRestoreRequest")
	assertOneofCaseTargetsMessage(t, "HubFrame", 25, "ShareRestoreBundle")

	for _, frame := range []string{"SignerFrame", "HubFrame"} {
		fields := messageDescriptor(t, protoreflect.Name(frame)).Fields()
		for index := 0; index < fields.Len(); index++ {
			if name := string(fields.Get(index).Name()); strings.Contains(name, "group") {
				t.Errorf("%s payload field %q must not contain %q", frame, name, "group")
			}
		}
	}
}

func TestSignedHellosCarryProtocolVersionAndIdentityBindings(t *testing.T) {
	t.Parallel()

	assertFields(t, "SignerHello", map[protoreflect.FieldNumber]fieldContract{
		1:  {"signer_id", protoreflect.BytesKind, false},
		3:  {"hub_nonce", protoreflect.BytesKind, false},
		4:  {"session_generation", protoreflect.Uint64Kind, false},
		5:  {"sent_at_unix_ms", protoreflect.Int64Kind, false},
		6:  {"identity_signature", protoreflect.BytesKind, false},
		8:  {"protocol_version", protoreflect.Uint64Kind, false},
		9:  {"hub_id", protoreflect.BytesKind, false},
		11: {"name", protoreflect.StringKind, false},
		12: {"backend_descriptors", protoreflect.MessageKind, true},
		13: {"release_version", protoreflect.StringKind, false},
		14: {"capabilities", protoreflect.StringKind, true},
	})
	assertReservedNumber(t, "SignerHello", 2)
	assertReservedNumber(t, "SignerHello", 7)
	assertReservedNumber(t, "SignerHello", 10)

	assertFields(t, "HubHello", map[protoreflect.FieldNumber]fieldContract{
		1:  {"hub_identity_public_key", protoreflect.BytesKind, false},
		2:  {"nonce", protoreflect.BytesKind, false},
		3:  {"sent_at_unix_ms", protoreflect.Int64Kind, false},
		4:  {"identity_signature", protoreflect.BytesKind, false},
		5:  {"protocol_version", protoreflect.Uint64Kind, false},
		6:  {"hub_id", protoreflect.BytesKind, false},
		7:  {"signer_id", protoreflect.BytesKind, false},
		8:  {"signer_name", protoreflect.StringKind, false},
		9:  {"signer_name_status", protoreflect.EnumKind, false},
		10: {"hub_release_version", protoreflect.StringKind, false},
		11: {"support", protoreflect.MessageKind, false},
	})
	if messageDescriptor(t, "HubHello").Fields().ByName("session_generation") != nil {
		t.Fatal("HubHello must not invent a session generation")
	}
}

// TestControlMessagesAreOperationSpecificArtifactCarriers checks the Vault/Account
// messages, their canonical artifacts, and the account_id/account_manifest_hash
// routing projections.
func TestControlMessagesAreOperationSpecificArtifactCarriers(t *testing.T) {
	t.Parallel()

	contracts := map[string]map[protoreflect.FieldNumber]fieldContract{
		"VaultInvitation": {
			1: {"manifest_canonical", protoreflect.BytesKind, false},
		},
		"VaultAcceptance": {
			1: {"acceptance_canonical", protoreflect.BytesKind, false},
			2: {"identity_signature", protoreflect.BytesKind, false},
		},
		"AccountManifest": {
			1: {"account_id", protoreflect.BytesKind, false},
			2: {"attempt_id", protoreflect.BytesKind, false},
			3: {"starts_at_unix_ms", protoreflect.Int64Kind, false},
			4: {"manifest_canonical", protoreflect.BytesKind, false},
			5: {"key_epoch", protoreflect.Uint64Kind, false},
			6: {"attempt_deadline_unix_ms", protoreflect.Int64Kind, false},
			7: {"base_key_epoch", protoreflect.Uint64Kind, false},
			8: {"spent_epoch_proofs", protoreflect.MessageKind, true},
		},
		"DKGAttestation": {
			1: {"canonical", protoreflect.BytesKind, false},
			2: {"identity_signature", protoreflect.BytesKind, false},
		},
		"ActivationRequest": {
			1: {"challenge_canonical", protoreflect.BytesKind, false},
			2: {"quorum_signer_ids", protoreflect.BytesKind, true},
			3: {"attempt_id", protoreflect.BytesKind, false},
			4: {"attempt_deadline_unix_ms", protoreflect.Int64Kind, false},
		},
		"ActivationAttestation": {
			1: {"canonical", protoreflect.BytesKind, false},
			2: {"identity_signature", protoreflect.BytesKind, false},
			3: {"quorum_signature", protoreflect.BytesKind, false},
		},
		"AccountCertificate": {
			1: {"certificate_canonical", protoreflect.BytesKind, false},
			2: {"acceptances", protoreflect.MessageKind, true},
		},
		"CertificateAcceptance": {
			1: {"canonical", protoreflect.BytesKind, false},
			2: {"identity_signature", protoreflect.BytesKind, false},
		},
		"TransactionDecisionRequest": {
			1: {"intent_canonical", protoreflect.BytesKind, false},
		},
		"TransactionApproval": {
			1: {"canonical", protoreflect.BytesKind, false},
			2: {"identity_signature", protoreflect.BytesKind, false},
		},
		"SigningAttemptRequest": {
			1: {"intent_canonical", protoreflect.BytesKind, false},
			2: {"quorum_signer_ids", protoreflect.BytesKind, true},
			3: {"attempt_id", protoreflect.BytesKind, false},
			4: {"attempt_deadline_unix_ms", protoreflect.Int64Kind, false},
		},
		"TransactionResult": {
			4: {"canonical", protoreflect.BytesKind, false},
		},
		// Account closure has its own message shape as well as a stable oneof case.
		"AccountClosed": {
			1: {"account_id", protoreflect.BytesKind, false},
			2: {"account_manifest_hash", protoreflect.BytesKind, false},
			3: {"reason", protoreflect.StringKind, false},
		},
		// Ceremony termination carries attempt/account identities, without a reason field.
		"CeremonyAbort": {
			1: {"attempt_id", protoreflect.BytesKind, false},
			2: {"account_id", protoreflect.BytesKind, false},
			3: {"account_manifest_hash", protoreflect.BytesKind, false},
		},
	}
	for name, fields := range contracts {
		assertFields(t, name, fields)
	}
	for number := protoreflect.FieldNumber(1); number <= 3; number++ {
		assertReservedNumber(t, "TransactionResult", number)
	}

	for _, retired := range []string{"GroupInvitation", "ManifestAcceptance", "CeremonyStart", "GroupCertificate"} {
		fullName := packageName + "." + protoreflect.FullName(retired)
		if _, err := protoregistry.GlobalFiles.FindDescriptorByName(fullName); err == nil {
			t.Errorf("retired message %s still exists", fullName)
		}
	}
}

func TestRelayEnvelopeCarriesExactSignedRoutingAndPayloadBytes(t *testing.T) {
	t.Parallel()

	assertFields(t, "RelayEnvelope", map[protoreflect.FieldNumber]fieldContract{
		1:  {"header_canonical", protoreflect.BytesKind, false},
		2:  {"encapsulation", protoreflect.BytesKind, false},
		3:  {"ciphertext", protoreflect.BytesKind, false},
		4:  {"sender_signature", protoreflect.BytesKind, false},
		5:  {"protocol_version", protoreflect.Uint64Kind, false},
		6:  {"message_id", protoreflect.BytesKind, false},
		7:  {"account_id", protoreflect.BytesKind, false},
		8:  {"account_manifest_hash", protoreflect.BytesKind, false},
		9:  {"key_epoch", protoreflect.Uint64Kind, false},
		10: {"attempt_id", protoreflect.BytesKind, false},
		11: {"suite", protoreflect.StringKind, false},
		12: {"sender_signer_id", protoreflect.BytesKind, false},
		13: {"recipient_signer_id", protoreflect.BytesKind, false},
		14: {"round", protoreflect.Uint64Kind, false},
		15: {"sequence", protoreflect.Uint64Kind, false},
		16: {"issued_at_unix_ms", protoreflect.Int64Kind, false},
		17: {"expires_at_unix_ms", protoreflect.Int64Kind, false},
	})
	for _, name := range []string{"RelayStored", "RelayAccepted"} {
		assertFields(t, name, map[protoreflect.FieldNumber]fieldContract{
			1: {"message_id", protoreflect.BytesKind, false},
			2: {"attempt_id", protoreflect.BytesKind, false},
		})
	}
}

func TestProtocolErrorCodesKeepTheirNumbersAndEveryCorrelationAxis(t *testing.T) {
	t.Parallel()

	wantCodes := []string{
		"PROTOCOL_ERROR_CODE_UNSPECIFIED",
		"PROTOCOL_ERROR_CODE_CONTROL_OVERLOAD",
		"PROTOCOL_ERROR_CODE_STALE_ATTEMPT",
		"PROTOCOL_ERROR_CODE_ATTEMPT_EXPIRED",
		"PROTOCOL_ERROR_CODE_ENVELOPE_REPLAY",
		"PROTOCOL_ERROR_CODE_INVALID_ENVELOPE",
		"PROTOCOL_ERROR_CODE_NATIVE_STATE_LOST",
		"PROTOCOL_ERROR_CODE_PUBLIC_KEY_MISMATCH",
		"PROTOCOL_ERROR_CODE_SESSION_PREEMPTED",
		"PROTOCOL_ERROR_CODE_UNSUPPORTED_PROTOCOL",
		"PROTOCOL_ERROR_CODE_IDENTITY_MISMATCH",
		"PROTOCOL_ERROR_CODE_ACCOUNT_STATE_INVALID",
		"PROTOCOL_ERROR_CODE_INTENT_INVALID",
		"PROTOCOL_ERROR_CODE_UNSUPPORTED_MESSAGE",
	}
	enum := enumDescriptor(t, "ProtocolErrorCode")
	gotCodes := make([]string, 0, enum.Values().Len())
	for index := 0; index < enum.Values().Len(); index++ {
		gotCodes = append(gotCodes, string(enum.Values().Get(index).Name()))
	}
	if strings.Join(gotCodes, ",") != strings.Join(wantCodes, ",") {
		t.Fatalf("ProtocolErrorCode values = %v, want %v", gotCodes, wantCodes)
	}

	// Pin wire numbers independently of enum names.
	codes := map[string]int32{
		"PROTOCOL_ERROR_CODE_UNSPECIFIED":           0,
		"PROTOCOL_ERROR_CODE_CONTROL_OVERLOAD":      1,
		"PROTOCOL_ERROR_CODE_STALE_ATTEMPT":         2,
		"PROTOCOL_ERROR_CODE_ATTEMPT_EXPIRED":       3,
		"PROTOCOL_ERROR_CODE_ENVELOPE_REPLAY":       4,
		"PROTOCOL_ERROR_CODE_INVALID_ENVELOPE":      5,
		"PROTOCOL_ERROR_CODE_NATIVE_STATE_LOST":     6,
		"PROTOCOL_ERROR_CODE_PUBLIC_KEY_MISMATCH":   7,
		"PROTOCOL_ERROR_CODE_SESSION_PREEMPTED":     8,
		"PROTOCOL_ERROR_CODE_UNSUPPORTED_PROTOCOL":  9,
		"PROTOCOL_ERROR_CODE_IDENTITY_MISMATCH":     10,
		"PROTOCOL_ERROR_CODE_ACCOUNT_STATE_INVALID": 11,
		"PROTOCOL_ERROR_CODE_INTENT_INVALID":        12,
		"PROTOCOL_ERROR_CODE_UNSUPPORTED_MESSAGE":   13,
	}
	for name, wantNum := range codes {
		if got := int32(enum.Values().ByName(protoreflect.Name(name)).Number()); got != wantNum {
			t.Fatalf("%s = %d, want %d", name, got, wantNum)
		}
	}

	assertFields(t, "ProtocolError", map[protoreflect.FieldNumber]fieldContract{
		1:  {"code", protoreflect.EnumKind, false},
		2:  {"message", protoreflect.StringKind, false},
		4:  {"control_resource_id", protoreflect.BytesKind, false},
		5:  {"account_id", protoreflect.BytesKind, false},
		6:  {"account_manifest_hash", protoreflect.BytesKind, false},
		7:  {"key_epoch", protoreflect.Uint64Kind, false},
		8:  {"attempt_id", protoreflect.BytesKind, false},
		9:  {"message_id", protoreflect.BytesKind, false},
		10: {"signer_id", protoreflect.BytesKind, false},
		11: {"session_generation", protoreflect.Uint64Kind, false},
	})
	assertReservedNumber(t, "ProtocolError", 3)
}

func TestHeartbeatIsBoundToTheCurrentSignerSession(t *testing.T) {
	t.Parallel()

	assertFields(t, "Heartbeat", map[protoreflect.FieldNumber]fieldContract{
		1: {"sent_at_unix_ms", protoreflect.Int64Kind, false},
		2: {"signer_id", protoreflect.BytesKind, false},
		3: {"session_generation", protoreflect.Uint64Kind, false},
	})
}

func TestCandidateContainsExactlyNineConcernSchemasAndNoForbiddenSurface(t *testing.T) {
	t.Parallel()

	wantFiles := []string{
		"vks/relay/v1/control.proto",
		"vks/relay/v1/mpc_relay.proto",
		"vks/relay/v1/session.proto",
		"vks/relay/v1/signer_catalogue.proto",
		"vks/relay/v1/signer_enrollment_service.proto",
		"vks/relay/v1/signer_relay_service.proto",
		"vks/relay/v1/signer_replacement.proto",
		"vks/relay/v1/signer_support_service.proto",
		"vks/relay/v1/stream.proto",
	}
	var gotFiles []string
	protoregistry.GlobalFiles.RangeFiles(func(file protoreflect.FileDescriptor) bool {
		if file.Package() == packageName {
			gotFiles = append(gotFiles, file.Path())
		}
		return true
	})
	sort.Strings(gotFiles)
	if strings.Join(gotFiles, ",") != strings.Join(wantFiles, ",") {
		t.Fatalf("relay descriptor files = %v, want %v", gotFiles, wantFiles)
	}

	for _, forbidden := range []protoreflect.Name{
		"EnrollmentFrame",
		"RecoveryRequest",
		"RefreshRequest",
		"ReshareRequest",
		"BackupRequest",
		"RelayAck",
		"Activity",
		"Capability",
		"Capabilities",
		"GroupInvitation",
		"ManifestAcceptance",
		"CeremonyStart",
		"GroupCertificate",
		"GroupManifest",
		"GroupConfiguration",
	} {
		fullName := packageName + "." + protoreflect.FullName(forbidden)
		if _, err := protoregistry.GlobalFiles.FindDescriptorByName(fullName); err == nil {
			t.Errorf("forbidden descriptor %s exists", fullName)
		}
	}
	for _, frame := range []string{"HubFrame", "SignerFrame"} {
		fields := messageDescriptor(t, protoreflect.Name(frame)).Fields()
		for index := 0; index < fields.Len(); index++ {
			if name := string(fields.Get(index).Name()); forbiddenFrameFieldName(name) {
				t.Errorf("%s has forbidden stream field %s", frame, name)
			}
		}
	}
}

// forbiddenFrameFieldName reports whether a stream frame field name contains a forbidden
// substring and is not one of the allowed frame fields.
func forbiddenFrameFieldName(name string) bool {
	name = strings.ToLower(name)
	// Frame fields that carry the replacement surface by name. Everything else keeps every forbidden substring.
	allowed := map[string]bool{
		"recovery_key_announcement": true, "backup_inventory": true, "backup_inventory_request": true,
		"backup_round_start": true, "backup_round_result": true, "share_backup": true,
		"share_backups": true, "backup_attestation": true,
	}
	if allowed[name] {
		return false
	}
	for _, forbidden := range []string{"enroll", "recover", "refresh", "reshare", "backup", "capabilit", "activity", "ack", "group"} {
		if strings.Contains(name, forbidden) {
			return true
		}
	}
	return false
}

func TestGuardStillForbidsOtherBackupAndRecoveryNames(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"backup_request", "recover_share", "relay_ack", "backup_ack", "refresh_shares"} {
		if !forbiddenFrameFieldName(name) {
			t.Errorf("frame field name %s is allowed, want forbidden", name)
		}
	}
	for _, name := range []string{
		"recovery_key_announcement", "backup_inventory", "backup_inventory_request", "backup_round_start",
		"backup_round_result", "share_backup", "share_backups", "backup_attestation",
	} {
		if forbiddenFrameFieldName(name) {
			t.Errorf("frame field name %s is forbidden, want allowed", name)
		}
	}
}

// Valid hello, refusal and envelope fixtures; each test below changes one value at a time.
const (
	validRelayEnvelope = `header_canonical: "opaque" encapsulation: "kkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkk" ciphertext: "cccccccccccccccc" sender_signature: "ssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssss" message_id: "1234567890123456" account_id: "1234567890123456" account_manifest_hash: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" attempt_id: "1234567890123456" sender_signer_id: "1234567890123456" recipient_signer_id: "1234567890123456"`
	validSignerHello   = `signer_id: "1234567890123456" hub_id: "1234567890123456" hub_nonce: "kkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkk" identity_signature: "ssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssss" backend_descriptors: {} release_version: "0.10.0"`
	validHubHello      = `hub_identity_public_key: "kkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkk" nonce: "kkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkk" identity_signature: "ssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssss" hub_id: "1234567890123456" signer_id: "1234567890123456" hub_release_version: "0.10.0"`
	validSupport       = ` support: {state: SUPPORT_STATE_SUPPORTED latest_release: "0.10.0"}`
	validRefusal       = `hub_id: "1234567890123456" signer_id: "1234567890123456" hello_nonce: "kkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkk" minimum_release: "0.11.0" reason: "line_expired" sent_at_unix_ms: 1 identity_signature: "ssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssss"`
)

func TestHellosCarryReleaseCapabilitiesAndSupportStatus(t *testing.T) {
	t.Parallel()

	v := structuralValidator(t)
	const capabilities = ` capabilities: "relay.frame.update.v1" capabilities: "relay.support.v1"`
	validateText(t, v, "SignerHello", validSignerHello+" protocol_version: 2", true)
	validateText(t, v, "SignerHello", validSignerHello+" protocol_version: 2"+capabilities, true)

	withoutRelease := strings.Replace(validSignerHello, ` release_version: "0.10.0"`, "", 1)
	for _, release := range []string{"v0.10.0", "0.10", "00.1.0", "1000000.0.0", "0.10.0-rc.1"} {
		validateText(t, v, "SignerHello", withoutRelease+` protocol_version: 2 release_version: "`+release+`"`, false)
	}
	validateText(t, v, "SignerHello", withoutRelease+" protocol_version: 2", false)
	validateText(t, v, "SignerHello", withoutRelease+` protocol_version: 2 release_version: "999999.0.0"`, true)

	for _, invalid := range []string{
		` capabilities: "Relay.support.v1"`,
		` capabilities: "relay.support.v1" capabilities: "relay.support.v1"`,
		` capabilities: "relay.v1"`,
		` capabilities: "relay.support.v0"`,
		` capabilities: "relay.support"`,
		` capabilities: "r` + strings.Repeat("a", 59) + `.b.v1"`,
	} {
		validateText(t, v, "SignerHello", validSignerHello+" protocol_version: 2"+invalid, false)
	}
	validateText(t, v, "SignerHello", validSignerHello+` protocol_version: 2 capabilities: "r`+strings.Repeat("a", 58)+`.b.v1"`, true)

	var many strings.Builder
	for index := 0; index < 65; index++ {
		fmt.Fprintf(&many, ` capabilities: "relay.c%d.v1"`, index)
	}
	validateText(t, v, "SignerHello", validSignerHello+" protocol_version: 2"+many.String(), false)
	sixtyFour := many.String()[:strings.LastIndex(many.String(), " capabilities:")]
	validateText(t, v, "SignerHello", validSignerHello+" protocol_version: 2"+sixtyFour, true)

	validateText(t, v, "HubHello", validHubHello+" protocol_version: 2", false)
	validateText(t, v, "HubHello", validHubHello+" protocol_version: 2"+validSupport, true)
	validateText(t, v, "HubHello", strings.Replace(validHubHello, ` hub_release_version: "0.10.0"`, "", 1)+" protocol_version: 2"+validSupport, false)
	validateText(t, v, "HubHello", strings.Replace(validHubHello, `"0.10.0"`, `"v0.10.0"`, 1)+" protocol_version: 2"+validSupport, false)
}

func TestSupportStatusShape(t *testing.T) {
	t.Parallel()

	assertFields(t, "SupportStatus", map[protoreflect.FieldNumber]fieldContract{
		1: {"state", protoreflect.EnumKind, false},
		2: {"latest_release", protoreflect.StringKind, false},
		3: {"supported_until_unix_ms", protoreflect.Int64Kind, false},
		4: {"update_required", protoreflect.BoolKind, false},
		5: {"reason", protoreflect.StringKind, false},
		6: {"detail", protoreflect.StringKind, false},
	})
	assertEnumValues(t, "SupportState", []string{
		"SUPPORT_STATE_UNSPECIFIED",
		"SUPPORT_STATE_SUPPORTED",
		"SUPPORT_STATE_UPDATE_AVAILABLE",
	})

	v := structuralValidator(t)
	const status = `state: SUPPORT_STATE_UPDATE_AVAILABLE supported_until_unix_ms: 1 update_required: true`
	validateText(t, v, "SupportStatus", status+` latest_release: "1.2.3" reason: "`+strings.Repeat("r", 64)+`" detail: "`+strings.Repeat("d", 256)+`"`, true)
	validateText(t, v, "SupportStatus", status, false)
	validateText(t, v, "SupportStatus", status+` latest_release: "1.2"`, false)
	validateText(t, v, "SupportStatus", status+` latest_release: "1.2.3" reason: "`+strings.Repeat("r", 65)+`"`, false)
	validateText(t, v, "SupportStatus", status+` latest_release: "1.2.3" detail: "`+strings.Repeat("d", 257)+`"`, false)
	// A state value a newer Hub adds still reads.
	validateText(t, v, "SupportStatus", `state: 99 latest_release: "1.2.3"`, true)
}

func TestProtocolVersionIsNotPinnedBySchema(t *testing.T) {
	t.Parallel()

	v := structuralValidator(t)
	for _, version := range []string{"2", "3"} {
		validateText(t, v, "SignerHello", validSignerHello+" protocol_version: "+version, true)
		validateText(t, v, "HubHello", validHubHello+validSupport+" protocol_version: "+version, true)
		validateText(t, v, "RelayEnvelope", validRelayEnvelope+" protocol_version: "+version, true)
	}
	for _, unset := range []string{"", " protocol_version: 0"} {
		validateText(t, v, "SignerHello", validSignerHello+unset, false)
		validateText(t, v, "HubHello", validHubHello+validSupport+unset, false)
		validateText(t, v, "RelayEnvelope", validRelayEnvelope+unset, false)
	}
}

func TestUnknownFramesAndEnumValuesPassValidation(t *testing.T) {
	t.Parallel()

	v := structuralValidator(t)
	// An empty payload is how a frame added by a newer peer decodes.
	validateText(t, v, "SignerFrame", "", true)
	validateText(t, v, "HubFrame", "", true)
	validateText(t, v, "ProtocolError", "code: 99", true)
	validateText(t, v, "ProtocolError", "code: 0", false)
	validateText(t, v, "HubHello", validHubHello+validSupport+" protocol_version: 2 signer_name_status: 99", true)
	validateText(t, v, "SignerBundleResult", `request_id: "1234567890123456"`, true)
	validateText(t, v, "SignerBundleResult", `request_id: "1234567890123456" error: 99`, true)
	validateText(t, v, "SignerBundleResult", `request_id: "1234567890123456" error: SIGNER_BUNDLE_ERROR_UNSPECIFIED`, false)
}

func TestUpdateRequiredShape(t *testing.T) {
	t.Parallel()

	assertFields(t, "UpdateRequired", map[protoreflect.FieldNumber]fieldContract{
		1: {"hub_id", protoreflect.BytesKind, false},
		2: {"signer_id", protoreflect.BytesKind, false},
		3: {"hello_nonce", protoreflect.BytesKind, false},
		4: {"minimum_release", protoreflect.StringKind, false},
		5: {"reason", protoreflect.StringKind, false},
		6: {"detail", protoreflect.StringKind, false},
		7: {"sent_at_unix_ms", protoreflect.Int64Kind, false},
		8: {"identity_signature", protoreflect.BytesKind, false},
	})

	v := structuralValidator(t)
	validateText(t, v, "UpdateRequired", validRefusal, true)
	validateText(t, v, "UpdateRequired", validRefusal+` detail: "`+strings.Repeat("d", 256)+`"`, true)
	for _, invalid := range []struct{ from, to string }{
		{`hello_nonce: "kkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkk"`, `hello_nonce: "kkkkkkkkkkkkkkkkkkkkkkkkkkkkkkk"`},
		{`identity_signature: "ssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssss"`, `identity_signature: "sssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssss"`},
		{`reason: "line_expired"`, `reason: ""`},
		{`reason: "line_expired"`, `reason: "` + strings.Repeat("r", 65) + `"`},
		{`hub_id: "1234567890123456"`, `hub_id: "123456789012345"`},
		{`signer_id: "1234567890123456"`, ``},
		{`sent_at_unix_ms: 1`, `sent_at_unix_ms: 1 detail: "` + strings.Repeat("d", 257) + `"`},
		{`minimum_release: "0.11.0"`, ``},
		{`minimum_release: "0.11.0"`, `minimum_release: ""`},
		{`minimum_release: "0.11.0"`, `minimum_release: "v0.10.0"`},
	} {
		validateText(t, v, "UpdateRequired", strings.Replace(validRefusal, invalid.from, invalid.to, 1), false)
	}
}

func assertEnumValues(t *testing.T, name protoreflect.Name, want []string) {
	t.Helper()

	values := enumDescriptor(t, name).Values()
	if values.Len() != len(want) {
		t.Fatalf("%s value count = %d, want %d", name, values.Len(), len(want))
	}
	for number, valueName := range want {
		value := values.ByNumber(protoreflect.EnumNumber(number))
		if value == nil || string(value.Name()) != valueName {
			t.Errorf("%s value %d = %v, want %s", name, number, value, valueName)
		}
	}
}

type fieldContract struct {
	name     string
	kind     protoreflect.Kind
	repeated bool
}

func serviceDescriptor(t *testing.T, name protoreflect.Name) protoreflect.ServiceDescriptor {
	t.Helper()

	descriptor, err := protoregistry.GlobalFiles.FindDescriptorByName(packageName + "." + protoreflect.FullName(name))
	if err != nil {
		t.Fatalf("find service %s: %v", name, err)
	}
	service, ok := descriptor.(protoreflect.ServiceDescriptor)
	if !ok {
		t.Fatalf("%s descriptor is %T, want service", name, descriptor)
	}

	return service
}

func messageDescriptor(t *testing.T, name protoreflect.Name) protoreflect.MessageDescriptor {
	t.Helper()

	descriptor, err := protoregistry.GlobalFiles.FindDescriptorByName(packageName + "." + protoreflect.FullName(name))
	if err != nil {
		t.Fatalf("find message %s: %v", name, err)
	}
	message, ok := descriptor.(protoreflect.MessageDescriptor)
	if !ok {
		t.Fatalf("%s descriptor is %T, want message", name, descriptor)
	}

	return message
}

func enumDescriptor(t *testing.T, name protoreflect.Name) protoreflect.EnumDescriptor {
	t.Helper()

	descriptor, err := protoregistry.GlobalFiles.FindDescriptorByName(packageName + "." + protoreflect.FullName(name))
	if err != nil {
		t.Fatalf("find enum %s: %v", name, err)
	}
	enum, ok := descriptor.(protoreflect.EnumDescriptor)
	if !ok {
		t.Fatalf("%s descriptor is %T, want enum", name, descriptor)
	}

	return enum
}

func assertMessageIdentity(t *testing.T, descriptor protoreflect.MessageDescriptor, name protoreflect.Name) {
	t.Helper()

	want := packageName + "." + protoreflect.FullName(name)
	if descriptor.FullName() != want {
		t.Errorf("message identity = %s, want %s", descriptor.FullName(), want)
	}
}

func assertOneofCases(t *testing.T, messageName string, want map[protoreflect.FieldNumber]string) {
	t.Helper()

	message := messageDescriptor(t, protoreflect.Name(messageName))
	if message.Oneofs().Len() != 1 || message.Oneofs().Get(0).Name() != "payload" {
		t.Fatalf("%s oneofs = %v, want one explicit payload oneof", messageName, message.Oneofs())
	}
	payload := message.Oneofs().Get(0)
	if payload.Fields().Len() != len(want) {
		t.Fatalf("%s payload case count = %d, want %d", messageName, payload.Fields().Len(), len(want))
	}
	for number, name := range want {
		field := payload.Fields().ByNumber(number)
		if field == nil {
			t.Errorf("%s payload field %d is missing", messageName, number)
			continue
		}
		if string(field.Name()) != name {
			t.Errorf("%s payload field %d = %s, want %s", messageName, number, field.Name(), name)
		}
	}
}

func assertOneofCaseTargetsMessage(t *testing.T, messageName string, number protoreflect.FieldNumber, targetName string) {
	t.Helper()

	field := messageDescriptor(t, protoreflect.Name(messageName)).Fields().ByNumber(number)
	if field == nil || field.Kind() != protoreflect.MessageKind {
		t.Fatalf("%s payload field %d kind = %v, want message", messageName, number, field)
	}
	want := packageName + "." + protoreflect.FullName(targetName)
	if field.Message().FullName() != want {
		t.Fatalf("%s payload field %d target = %s, want %s", messageName, number, field.Message().FullName(), want)
	}
}

func assertFields(t *testing.T, messageName string, want map[protoreflect.FieldNumber]fieldContract) {
	t.Helper()

	fields := messageDescriptor(t, protoreflect.Name(messageName)).Fields()
	if fields.Len() != len(want) {
		t.Fatalf("%s field count = %d, want %d", messageName, fields.Len(), len(want))
	}
	for number, contract := range want {
		field := fields.ByNumber(number)
		if field == nil {
			t.Errorf("%s field %d is missing", messageName, number)
			continue
		}
		if string(field.Name()) != contract.name {
			t.Errorf("%s field %d = %s, want %s", messageName, number, field.Name(), contract.name)
		}
		if field.Kind() != contract.kind {
			t.Errorf("%s.%s kind = %s, want %s", messageName, field.Name(), field.Kind(), contract.kind)
		}
		if field.Cardinality() == protoreflect.Repeated != contract.repeated {
			t.Errorf("%s.%s repeated = %t, want %t", messageName, field.Name(), field.Cardinality() == protoreflect.Repeated, contract.repeated)
		}
	}
}

// TestDKGAttestationFrameCaseIsDeprecated checks that the older attestation frame case
// stays on the wire, with its number and message, but is marked deprecated: signers send
// key_attestation instead.
func TestDKGAttestationFrameCaseIsDeprecated(t *testing.T) {
	t.Parallel()

	field := messageDescriptor(t, "SignerFrame").Fields().ByName("dkg_attestation")
	if field == nil {
		t.Fatal("SignerFrame.dkg_attestation is missing")
	}
	if field.Number() != 6 {
		t.Errorf("SignerFrame.dkg_attestation number = %d, want 6", field.Number())
	}
	if !isDeprecated(field.Options()) {
		t.Error("SignerFrame.dkg_attestation is not deprecated")
	}
	if !isDeprecated(messageDescriptor(t, "DKGAttestation").Options()) {
		t.Error("DKGAttestation is not deprecated")
	}
}

// isDeprecated reports the deprecated option of a field or message without naming the
// generated deprecated accessors.
func isDeprecated(options proto.Message) bool {
	switch typed := options.(type) {
	case *descriptorpb.FieldOptions:
		return typed.GetDeprecated()
	case *descriptorpb.MessageOptions:
		return typed.GetDeprecated()
	default:
		return false
	}
}

func assertReservedNumber(t *testing.T, messageName string, number protoreflect.FieldNumber) {
	t.Helper()

	message := messageDescriptor(t, protoreflect.Name(messageName))
	if !message.ReservedRanges().Has(number) {
		t.Errorf("%s field number %d is not reserved", messageName, number)
	}
}
