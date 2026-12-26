package relayv1

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"buf.build/go/protovalidate"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

// validDecision is one structurally valid signed vault decision.
const validDecision = `{acceptance_canonical: "opaque" identity_signature: "ssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssss" identity_public_key: "kkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkk"}`

func TestVaultRevisionMessagesCarryExactArtifacts(t *testing.T) {
	t.Parallel()

	assertFields(t, "SignedVaultDecision", map[protoreflect.FieldNumber]fieldContract{
		1: {"acceptance_canonical", protoreflect.BytesKind, false},
		2: {"identity_signature", protoreflect.BytesKind, false},
		3: {"identity_public_key", protoreflect.BytesKind, false},
	})
	assertFields(t, "VaultVersion", map[protoreflect.FieldNumber]fieldContract{
		1: {"manifest_canonical", protoreflect.BytesKind, false},
		2: {"acceptances", protoreflect.MessageKind, true},
	})
	assertFields(t, "VaultRevisionNotice", map[protoreflect.FieldNumber]fieldContract{
		1: {"manifest_canonical", protoreflect.BytesKind, false},
		2: {"accepted_by_all", protoreflect.MessageKind, false},
		3: {"rejected", protoreflect.MessageKind, false},
		4: {"expired_incomplete", protoreflect.MessageKind, false},
		5: {"client_stopped", protoreflect.MessageKind, false},
		6: {"proposed", protoreflect.MessageKind, false},
	})
	assertFields(t, "VaultRevisionAccepted", map[protoreflect.FieldNumber]fieldContract{
		1: {"acceptances", protoreflect.MessageKind, true},
	})
	assertFields(t, "VaultRevisionRejected", map[protoreflect.FieldNumber]fieldContract{
		1: {"rejections", protoreflect.MessageKind, true},
	})
	assertFields(t, "VaultRevisionExpired", map[protoreflect.FieldNumber]fieldContract{
		1: {"acceptances", protoreflect.MessageKind, true},
	})
	assertFields(t, "VaultRevisionStopped", map[protoreflect.FieldNumber]fieldContract{})
	assertFields(t, "VaultRevisionProposed", map[protoreflect.FieldNumber]fieldContract{})
	assertFields(t, "VaultConflictReport", map[protoreflect.FieldNumber]fieldContract{
		1: {"own_version", protoreflect.MessageKind, false},
		2: {"conflicting_version", protoreflect.MessageKind, false},
	})
	assertFields(t, "VaultLineageRequest", map[protoreflect.FieldNumber]fieldContract{
		1: {"vault_id", protoreflect.BytesKind, false},
	})
	assertFields(t, "VaultLineage", map[protoreflect.FieldNumber]fieldContract{
		1: {"vault_id", protoreflect.BytesKind, false},
		2: {"versions", protoreflect.MessageKind, true},
	})

	for _, ref := range []struct {
		message, field, target string
	}{
		{"VaultVersion", "acceptances", "SignedVaultDecision"},
		{"VaultRevisionNotice", "accepted_by_all", "VaultRevisionAccepted"},
		{"VaultRevisionNotice", "rejected", "VaultRevisionRejected"},
		{"VaultRevisionNotice", "expired_incomplete", "VaultRevisionExpired"},
		{"VaultRevisionNotice", "client_stopped", "VaultRevisionStopped"},
		{"VaultRevisionNotice", "proposed", "VaultRevisionProposed"},
		{"VaultRevisionAccepted", "acceptances", "SignedVaultDecision"},
		{"VaultRevisionRejected", "rejections", "SignedVaultDecision"},
		{"VaultRevisionExpired", "acceptances", "SignedVaultDecision"},
		{"VaultConflictReport", "own_version", "VaultVersion"},
		{"VaultConflictReport", "conflicting_version", "VaultVersion"},
		{"VaultLineage", "versions", "VaultVersion"},
	} {
		field := messageDescriptor(t, protoreflect.Name(ref.message)).Fields().ByName(protoreflect.Name(ref.field))
		if got := field.Message().FullName(); got != packageName+"."+protoreflect.FullName(ref.target) {
			t.Errorf("%s.%s target = %s, want %s", ref.message, ref.field, got, ref.target)
		}
	}

	notice := messageDescriptor(t, "VaultRevisionNotice")
	if notice.Oneofs().Len() != 1 {
		t.Fatalf("VaultRevisionNotice oneofs = %d, want 1", notice.Oneofs().Len())
	}
	outcome := notice.Oneofs().ByName("outcome")
	if outcome == nil {
		t.Fatal("VaultRevisionNotice has no outcome oneof")
	}
	want := map[protoreflect.FieldNumber]string{
		2: "accepted_by_all",
		3: "rejected",
		4: "expired_incomplete",
		5: "client_stopped",
		6: "proposed",
	}
	if outcome.Fields().Len() != len(want) {
		t.Fatalf("VaultRevisionNotice outcome case count = %d, want %d", outcome.Fields().Len(), len(want))
	}
	for number, name := range want {
		field := outcome.Fields().ByNumber(number)
		if field == nil || string(field.Name()) != name {
			t.Errorf("VaultRevisionNotice outcome case %d = %v, want %s", number, field, name)
		}
	}
}

// assertMessageListBounds loads testdata/structural/<message>.textproto, uses the list's
// first element as a template and checks sizes min-1 (when >= 0), min, max and max+1.
func assertMessageListBounds(t *testing.T, v protovalidate.Validator, message, field string, min, max int) {
	t.Helper()

	text, err := os.ReadFile("testdata/structural/" + message + ".textproto")
	if err != nil {
		t.Fatal(err)
	}
	sizes := []int{min, max, max + 1}
	if min > 0 {
		sizes = append([]int{min - 1}, sizes...)
	}
	for _, size := range sizes {
		m := dynamicpb.NewMessage(messageDescriptor(t, protoreflect.Name(message)))
		if err := prototext.Unmarshal(text, m); err != nil {
			t.Fatal(err)
		}
		f := m.Descriptor().Fields().ByName(protoreflect.Name(field))
		list := m.Mutable(f).List()
		if list.Len() == 0 {
			t.Fatalf("%s fixture has no %s element to use as a template", message, field)
		}
		template := list.Get(0).Message().Interface()
		list.Truncate(0)
		for i := 0; i < size; i++ {
			list.Append(protoreflect.ValueOfMessage(template.ProtoReflect()))
		}
		valid := v.Validate(m) == nil
		want := size >= min && size <= max
		if valid != want {
			t.Errorf("%s.%s size %d: validity = %t, want %t", message, field, size, valid, want)
		}
	}
}

func TestVaultRevisionCollectionBounds(t *testing.T) {
	t.Parallel()

	v := structuralValidator(t)
	assertMessageListBounds(t, v, "VaultVersion", "acceptances", 0, 5)
	assertMessageListBounds(t, v, "VaultLineage", "versions", 1, 64)

	for _, tc := range []struct {
		outcome, field string
		min, max       int
	}{
		{"accepted_by_all", "acceptances", 2, 5},
		{"rejected", "rejections", 1, 5},
		{"expired_incomplete", "acceptances", 0, 4},
	} {
		sizes := []int{tc.min, tc.max, tc.max + 1}
		if tc.min > 0 {
			sizes = append([]int{tc.min - 1}, sizes...)
		}
		for _, size := range sizes {
			decisions := strings.Repeat(" "+tc.field+": "+validDecision, size)
			text := fmt.Sprintf(`manifest_canonical: "opaque" %s: {%s}`, tc.outcome, decisions)
			t.Run(fmt.Sprintf("%s_%d", tc.outcome, size), func(t *testing.T) {
				validateText(t, v, "VaultRevisionNotice", text, size >= tc.min && size <= tc.max)
			})
		}
	}
}

// An outcome added by a newer hub reaches an older reader as an empty outcome.
func TestVaultRevisionNoticeOutcomeMayBeEmpty(t *testing.T) {
	t.Parallel()

	v := structuralValidator(t)
	validateText(t, v, "VaultRevisionNotice", `manifest_canonical: "opaque"`, true)
	validateText(t, v, "VaultRevisionNotice", `manifest_canonical: "opaque" client_stopped: {}`, true)
}

func TestVaultRevisionNoticeCarriesAProposal(t *testing.T) {
	t.Parallel()

	v := structuralValidator(t)
	validateText(t, v, "VaultRevisionNotice", `manifest_canonical: "opaque" proposed: {}`, true)
	validateText(t, v, "VaultRevisionNotice", `proposed: {}`, false)
}

func TestVaultConflictReportNeedsBothVersions(t *testing.T) {
	t.Parallel()

	v := structuralValidator(t)
	const version = `{manifest_canonical: "opaque" acceptances: ` + validDecision + `}`
	validateText(t, v, "VaultConflictReport", `own_version: `+version+` conflicting_version: `+version, true)
	validateText(t, v, "VaultConflictReport", `conflicting_version: `+version, false)
	validateText(t, v, "VaultConflictReport", `own_version: `+version, false)
	// A version inside the report is validated like any other.
	validateText(t, v, "VaultConflictReport", `own_version: {} conflicting_version: `+version, false)
}

// Valid backup frame parts; each test below changes one value at a time.
const (
	validID   = `"1234567890123456"`
	validHash = `"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"`
	validSeat = `"urn:vks:seat:12345678-1234-1234-1234-123456789abc"`
	validSig  = `"ssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssss"`
)

func TestBackupMessagesCarryExactArtifacts(t *testing.T) {
	t.Parallel()

	assertFields(t, "RecoveryKeyAnnouncement", map[protoreflect.FieldNumber]fieldContract{
		1: {"canonical", protoreflect.BytesKind, false},
		2: {"identity_signature", protoreflect.BytesKind, false},
	})
	assertFields(t, "BackupInventoryRequest", map[protoreflect.FieldNumber]fieldContract{
		1: {"vault_id", protoreflect.BytesKind, false},
		2: {"account_id", protoreflect.BytesKind, false},
	})
	assertFields(t, "BackupInventory", map[protoreflect.FieldNumber]fieldContract{
		1: {"vault_id", protoreflect.BytesKind, false},
		2: {"account_id", protoreflect.BytesKind, false},
		3: {"backups", protoreflect.MessageKind, true},
	})
	assertFields(t, "HeldBackup", map[protoreflect.FieldNumber]fieldContract{
		1: {"seat", protoreflect.StringKind, false},
		2: {"backup_hash", protoreflect.BytesKind, false},
	})
	assertFields(t, "BackupRoundStart", map[protoreflect.FieldNumber]fieldContract{
		1: {"account_id", protoreflect.BytesKind, false},
		2: {"round_id", protoreflect.BytesKind, false},
		3: {"vault_hash", protoreflect.BytesKind, false},
		4: {"recovery_keys", protoreflect.MessageKind, true},
		5: {"account_certificate", protoreflect.MessageKind, false},
		6: {"round_deadline_unix_ms", protoreflect.Int64Kind, false},
	})
	assertFields(t, "ShareBackup", map[protoreflect.FieldNumber]fieldContract{
		1: {"canonical", protoreflect.BytesKind, false},
		2: {"identity_signature", protoreflect.BytesKind, false},
	})
	assertFields(t, "ShareBackups", map[protoreflect.FieldNumber]fieldContract{
		1: {"account_id", protoreflect.BytesKind, false},
		2: {"round_id", protoreflect.BytesKind, false},
		3: {"vault_hash", protoreflect.BytesKind, false},
		4: {"backups", protoreflect.MessageKind, true},
	})
	assertFields(t, "BackupAttestation", map[protoreflect.FieldNumber]fieldContract{
		1: {"canonical", protoreflect.BytesKind, false},
		2: {"identity_signature", protoreflect.BytesKind, false},
	})
	assertFields(t, "SignedBackupAttestation", map[protoreflect.FieldNumber]fieldContract{
		1: {"canonical", protoreflect.BytesKind, false},
		2: {"identity_signature", protoreflect.BytesKind, false},
		3: {"identity_public_key", protoreflect.BytesKind, false},
	})
	assertFields(t, "BackupRoundResult", map[protoreflect.FieldNumber]fieldContract{
		1: {"vault_id", protoreflect.BytesKind, false},
		2: {"account_id", protoreflect.BytesKind, false},
		3: {"round_id", protoreflect.BytesKind, false},
		4: {"vault_hash", protoreflect.BytesKind, false},
		5: {"key_set_hash", protoreflect.BytesKind, false},
		6: {"attestations", protoreflect.MessageKind, true},
	})
	assertFields(t, "OwnDecisions", map[protoreflect.FieldNumber]fieldContract{
		1: {"vault_id", protoreflect.BytesKind, false},
		2: {"decisions", protoreflect.MessageKind, true},
		3: {"recovery_keys", protoreflect.MessageKind, true},
	})

	for _, ref := range []struct {
		message, field, target string
	}{
		{"BackupInventory", "backups", "HeldBackup"},
		{"BackupRoundStart", "recovery_keys", "RecoveryKeyAnnouncement"},
		{"BackupRoundStart", "account_certificate", "AccountCertificate"},
		{"ShareBackups", "backups", "ShareBackup"},
		{"BackupRoundResult", "attestations", "SignedBackupAttestation"},
		{"OwnDecisions", "decisions", "VaultAcceptance"},
		{"OwnDecisions", "recovery_keys", "RecoveryKeyAnnouncement"},
	} {
		field := messageDescriptor(t, protoreflect.Name(ref.message)).Fields().ByName(protoreflect.Name(ref.field))
		if got := field.Message().FullName(); got != packageName+"."+protoreflect.FullName(ref.target) {
			t.Errorf("%s.%s target = %s, want %s", ref.message, ref.field, got, ref.target)
		}
	}
}

func TestBackupCollectionBounds(t *testing.T) {
	t.Parallel()

	v := structuralValidator(t)
	assertMessageListBounds(t, v, "BackupRoundStart", "recovery_keys", 2, 5)
	assertMessageListBounds(t, v, "ShareBackups", "backups", 1, 5)
	assertMessageListBounds(t, v, "BackupInventory", "backups", 0, 1024)
	assertMessageListBounds(t, v, "OwnDecisions", "decisions", 0, 1024)
	assertMessageListBounds(t, v, "OwnDecisions", "recovery_keys", 0, 1024)
	assertMessageListBounds(t, v, "BackupRoundResult", "attestations", 2, 5)
}

func TestBackupInventoryNamesItsVaultAndAccount(t *testing.T) {
	t.Parallel()

	v := structuralValidator(t)
	for _, message := range []string{"BackupInventoryRequest", "BackupInventory"} {
		validateText(t, v, message, `vault_id: `+validID+` account_id: `+validID, true)
		validateText(t, v, message, `vault_id: `+validID, false)
		validateText(t, v, message, `account_id: `+validID, false)
		validateText(t, v, message, `vault_id: `+validID+` account_id: "short"`, false)
	}
}

func TestHeldBackupSeatIsASeatName(t *testing.T) {
	t.Parallel()

	v := structuralValidator(t)
	held := func(seat string) string {
		return `backup_hash: ` + validHash + seat
	}
	validateText(t, v, "HeldBackup", held(` seat: `+validSeat), true)
	validateText(t, v, "HeldBackup", held(` seat: "urn:vks:signer:12345678-1234-1234-1234-123456789abc"`), true)
	validateText(t, v, "HeldBackup", held(""), false)
	for _, seat := range []string{
		`""`,
		`"party1"`,
		`"urn:vks:seat:12345678-1234-1234-1234-123456789ABC"`,
		`"urn:vks:host:12345678-1234-1234-1234-123456789abc"`,
		`"urn:vks:seat:12345678-1234-1234-1234-123456789abc "`,
	} {
		validateText(t, v, "HeldBackup", held(` seat: `+seat), false)
	}
	// A held copy inside an inventory is validated like any other.
	validateText(t, v, "BackupInventory",
		`vault_id: `+validID+` account_id: `+validID+` backups: {backup_hash: `+validHash+` seat: "party1"}`, false)
}

func TestShareBackupCanonicalBound(t *testing.T) {
	t.Parallel()

	v := structuralValidator(t)
	for _, tc := range []struct {
		size  int
		valid bool
	}{{1, true}, {270336, true}, {270337, false}} {
		m := dynamicpb.NewMessage(messageDescriptor(t, "ShareBackup"))
		m.Set(m.Descriptor().Fields().ByName("canonical"), protoreflect.ValueOfBytes(make([]byte, tc.size)))
		m.Set(m.Descriptor().Fields().ByName("identity_signature"), protoreflect.ValueOfBytes(make([]byte, 64)))
		if (v.Validate(m) == nil) != tc.valid {
			t.Errorf("ShareBackup canonical of %d bytes: validity = %t, want %t", tc.size, v.Validate(m) == nil, tc.valid)
		}
	}
}

func TestBackupRoundDeadlineIsPositive(t *testing.T) {
	t.Parallel()

	v := structuralValidator(t)
	const key = `{canonical: "opaque" identity_signature: ` + validSig + `}`
	start := `account_id: ` + validID + ` round_id: ` + validID + ` vault_hash: ` + validHash +
		` recovery_keys: ` + key + ` recovery_keys: ` + key
	validateText(t, v, "BackupRoundStart", start+` round_deadline_unix_ms: 1`, true)
	validateText(t, v, "BackupRoundStart", start+` round_deadline_unix_ms: 0`, false)
	validateText(t, v, "BackupRoundStart", start+` round_deadline_unix_ms: -1`, false)
	validateText(t, v, "BackupRoundStart", start, false)
}

// The account certificate is optional; when present it is validated like any other.
func TestBackupRoundStartCertificateIsOptional(t *testing.T) {
	t.Parallel()

	v := structuralValidator(t)
	const key = `{canonical: "opaque" identity_signature: ` + validSig + `}`
	start := `account_id: ` + validID + ` round_id: ` + validID + ` vault_hash: ` + validHash +
		` recovery_keys: ` + key + ` recovery_keys: ` + key + ` round_deadline_unix_ms: 1`
	validateText(t, v, "BackupRoundStart", start, true)
	validateText(t, v, "BackupRoundStart", start+` account_certificate: {certificate_canonical: "opaque"}`, true)
	validateText(t, v, "BackupRoundStart", start+` account_certificate: {}`, false)
}

func TestRestoreMessagesCarryExactArtifacts(t *testing.T) {
	t.Parallel()

	assertFields(t, "KeyAttestation", map[protoreflect.FieldNumber]fieldContract{
		1: {"canonical", protoreflect.BytesKind, false},
		2: {"identity_signature", protoreflect.BytesKind, false},
	})
	assertFields(t, "ShareRestoreRequest", map[protoreflect.FieldNumber]fieldContract{
		1: {"account_id", protoreflect.BytesKind, false},
		2: {"attempt_id", protoreflect.BytesKind, false},
		3: {"manifest_canonical", protoreflect.BytesKind, false},
		4: {"seat", protoreflect.StringKind, false},
		5: {"backup_hash", protoreflect.BytesKind, false},
		6: {"attempt_deadline_unix_ms", protoreflect.Int64Kind, false},
		7: {"include_backup", protoreflect.BoolKind, false},
		8: {"account_certificate", protoreflect.MessageKind, false},
		9: {"spent_epoch_proofs", protoreflect.MessageKind, true},
	})
	assertFields(t, "ShareRestorePart", map[protoreflect.FieldNumber]fieldContract{
		1: {"canonical", protoreflect.BytesKind, false},
		2: {"identity_signature", protoreflect.BytesKind, false},
		3: {"backup", protoreflect.MessageKind, false},
	})
	assertFields(t, "ShareRestoreBundle", map[protoreflect.FieldNumber]fieldContract{
		1: {"account_id", protoreflect.BytesKind, false},
		2: {"attempt_id", protoreflect.BytesKind, false},
		3: {"manifest_canonical", protoreflect.BytesKind, false},
		4: {"account_certificate", protoreflect.MessageKind, false},
		5: {"backup", protoreflect.MessageKind, false},
		6: {"parts", protoreflect.MessageKind, true},
		7: {"attempt_deadline_unix_ms", protoreflect.Int64Kind, false},
		8: {"recovery_keys", protoreflect.MessageKind, true},
	})
	assertFields(t, "ShareRestoreAttestation", map[protoreflect.FieldNumber]fieldContract{
		1: {"canonical", protoreflect.BytesKind, false},
		2: {"identity_signature", protoreflect.BytesKind, false},
	})

	for _, ref := range []struct {
		message, field, target string
	}{
		{"ShareRestoreRequest", "account_certificate", "AccountCertificate"},
		{"ShareRestoreRequest", "spent_epoch_proofs", "CertificateAcceptance"},
		{"AccountManifest", "spent_epoch_proofs", "CertificateAcceptance"},
		{"ShareRestorePart", "backup", "ShareBackup"},
		{"ShareRestoreBundle", "account_certificate", "AccountCertificate"},
		{"ShareRestoreBundle", "backup", "ShareBackup"},
		{"ShareRestoreBundle", "parts", "ShareRestorePart"},
		{"ShareRestoreBundle", "recovery_keys", "RecoveryKeyAnnouncement"},
	} {
		field := messageDescriptor(t, protoreflect.Name(ref.message)).Fields().ByName(protoreflect.Name(ref.field))
		if got := field.Message().FullName(); got != packageName+"."+protoreflect.FullName(ref.target) {
			t.Errorf("%s.%s target = %s, want %s", ref.message, ref.field, got, ref.target)
		}
	}
}

func TestRestoreCollectionBounds(t *testing.T) {
	t.Parallel()

	v := structuralValidator(t)
	assertMessageListBounds(t, v, "ShareRestoreBundle", "parts", 1, 4)
	assertMessageListBounds(t, v, "ShareRestoreBundle", "recovery_keys", 2, 5)
}

// Valid restore frame parts; each test below changes one value at a time.
const (
	validBackup      = `{canonical: "opaque" identity_signature: ` + validSig + `}`
	validCertificate = `{certificate_canonical: "opaque"}`
	restoreRequest   = `account_id: ` + validID + ` attempt_id: ` + validID + ` manifest_canonical: "opaque"` +
		` backup_hash: ` + validHash
	restoreBundle = `account_id: ` + validID + ` attempt_id: ` + validID + ` manifest_canonical: "opaque"` +
		` parts: ` + validBackup + ` recovery_keys: ` + validBackup + ` recovery_keys: ` + validBackup
)

func TestShareRestoreRequestRefusesABadSeat(t *testing.T) {
	t.Parallel()

	v := structuralValidator(t)
	request := func(seat string) string {
		return restoreRequest + ` attempt_deadline_unix_ms: 1` + seat
	}
	validateText(t, v, "ShareRestoreRequest", request(` seat: `+validSeat), true)
	validateText(t, v, "ShareRestoreRequest", request(` seat: "urn:vks:signer:12345678-1234-1234-1234-123456789abc"`), true)
	validateText(t, v, "ShareRestoreRequest", request(""), false)
	for _, seat := range []string{
		`""`,
		`"party1"`,
		`"urn:vks:seat:12345678-1234-1234-1234-123456789ABC"`,
		`"urn:vks:other:12345678-1234-1234-1234-123456789abc"`,
	} {
		validateText(t, v, "ShareRestoreRequest", request(` seat: `+seat), false)
	}
}

func TestAccountManifestBaseKeyEpochIsBelowKeyEpoch(t *testing.T) {
	t.Parallel()

	v := structuralValidator(t)
	const manifest = `account_id: ` + validID + ` attempt_id: ` + validID + ` manifest_canonical: "opaque"`
	for _, tc := range []struct {
		epochs string
		valid  bool
	}{
		{` key_epoch: 0 base_key_epoch: 0`, true},
		{` key_epoch: 0 base_key_epoch: 1`, false},
		{` key_epoch: 3 base_key_epoch: 2`, true},
		{` key_epoch: 3 base_key_epoch: 3`, false},
		{` key_epoch: 3 base_key_epoch: 4`, false},
		{` key_epoch: 1`, true},
	} {
		validateText(t, v, "AccountManifest", manifest+tc.epochs, tc.valid)
	}
}

// Proofs of a spent key epoch belong to a transfer only, are bounded by the seats of a
// vault version and are validated like any other certificate acceptance.
func TestSpentEpochProofsAreBoundedAndOnlyForTransfer(t *testing.T) {
	t.Parallel()

	v := structuralValidator(t)
	const proof = ` spent_epoch_proofs: {canonical: "opaque" identity_signature: ` + validSig + `}`
	proofs := func(n int) string { return strings.Repeat(proof, n) }
	const manifest = `account_id: ` + validID + ` attempt_id: ` + validID + ` manifest_canonical: "opaque"`
	transfer := manifest + ` key_epoch: 3 base_key_epoch: 2`
	validateText(t, v, "AccountManifest", manifest+` key_epoch: 0`+proofs(1), false)
	request := restoreRequest + ` seat: ` + validSeat + ` attempt_deadline_unix_ms: 1`
	for _, tc := range []struct{ message, text string }{
		{"AccountManifest", transfer},
		{"ShareRestoreRequest", request},
	} {
		for _, n := range []int{0, 1, 5} {
			validateText(t, v, tc.message, tc.text+proofs(n), true)
		}
		validateText(t, v, tc.message, tc.text+proofs(6), false)
		validateText(t, v, tc.message, tc.text+` spent_epoch_proofs: {canonical: "" identity_signature: `+validSig+`}`, false)
		validateText(t, v, tc.message, tc.text+` spent_epoch_proofs: {canonical: "opaque" identity_signature: "`+strings.Repeat("s", 63)+`"}`, false)
	}
}

func TestRestoreDeadlinesArePositive(t *testing.T) {
	t.Parallel()

	v := structuralValidator(t)
	for _, tc := range []struct{ message, text string }{
		{"ShareRestoreRequest", restoreRequest + ` seat: ` + validSeat},
		{"ShareRestoreBundle", restoreBundle + ` account_certificate: ` + validCertificate + ` backup: ` + validBackup},
	} {
		validateText(t, v, tc.message, tc.text+` attempt_deadline_unix_ms: 1`, true)
		validateText(t, v, tc.message, tc.text+` attempt_deadline_unix_ms: 0`, false)
		validateText(t, v, tc.message, tc.text+` attempt_deadline_unix_ms: -1`, false)
		validateText(t, v, tc.message, tc.text, false)
	}
}

// The request's certificate and a part's backup are optional; when present they are
// validated like any other.
func TestRestoreOptionalMessagesAreValidatedWhenPresent(t *testing.T) {
	t.Parallel()

	v := structuralValidator(t)
	request := restoreRequest + ` seat: ` + validSeat + ` attempt_deadline_unix_ms: 1`
	validateText(t, v, "ShareRestoreRequest", request, true)
	validateText(t, v, "ShareRestoreRequest", request+` account_certificate: `+validCertificate, true)
	validateText(t, v, "ShareRestoreRequest", request+` account_certificate: {}`, false)

	part := `canonical: "opaque" identity_signature: ` + validSig
	validateText(t, v, "ShareRestorePart", part, true)
	validateText(t, v, "ShareRestorePart", part+` backup: `+validBackup, true)
	validateText(t, v, "ShareRestorePart", part+` backup: {}`, false)
}

// The bundle's certificate and backup are required and validated like any other.
func TestShareRestoreBundleNeedsCertificateAndBackup(t *testing.T) {
	t.Parallel()

	v := structuralValidator(t)
	bundle := restoreBundle + ` attempt_deadline_unix_ms: 1`
	certificate := ` account_certificate: ` + validCertificate
	backup := ` backup: ` + validBackup
	validateText(t, v, "ShareRestoreBundle", bundle+certificate+backup, true)
	validateText(t, v, "ShareRestoreBundle", bundle+backup, false)
	validateText(t, v, "ShareRestoreBundle", bundle+certificate, false)
	validateText(t, v, "ShareRestoreBundle", bundle+` account_certificate: {}`+backup, false)
	validateText(t, v, "ShareRestoreBundle", bundle+certificate+` backup: {}`, false)
	// A part inside the bundle is validated like any other.
	validateText(t, v, "ShareRestoreBundle", bundle+certificate+backup+` parts: {canonical: "opaque"}`, false)
	// So is a recovery key announcement.
	validateText(t, v, "ShareRestoreBundle", bundle+certificate+backup+` recovery_keys: {canonical: "opaque"}`, false)
}

// The bundle's backup is its only one: a part inside a bundle carries none, while a part
// sent alone may carry the copy its request asked for.
func TestShareRestoreBundlePartsCarryNoBackup(t *testing.T) {
	t.Parallel()

	v := structuralValidator(t)
	const part = `canonical: "opaque" identity_signature: ` + validSig
	bundle := `account_id: ` + validID + ` attempt_id: ` + validID + ` manifest_canonical: "opaque"` +
		` account_certificate: ` + validCertificate + ` backup: ` + validBackup + ` attempt_deadline_unix_ms: 1` +
		` recovery_keys: ` + validBackup + ` recovery_keys: ` + validBackup
	validateText(t, v, "ShareRestoreBundle", bundle+` parts: {`+part+`} parts: {`+part+`}`, true)
	validateText(t, v, "ShareRestoreBundle", bundle+` parts: {`+part+`} parts: {`+part+` backup: `+validBackup+`}`, false)
	validateText(t, v, "ShareRestorePart", part+` backup: `+validBackup, true)
}
