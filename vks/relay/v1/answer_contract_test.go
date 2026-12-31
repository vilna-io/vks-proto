package relayv1

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// Valid answer parts; each case below combines one subject with one outcome.
const (
	answerHash        = `"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"`
	answerVault       = `vault_version: {vault_id: ` + validID + ` vault_hash: ` + answerHash + `}`
	answerAttempt     = `attempt: {account_id: ` + validID + ` attempt_id: ` + validID + `}`
	answerCertificate = `certificate: {account_id: ` + validID + ` key_epoch: 1 certificate_hash: ` + answerHash + `}`
	answerIntent      = `intent: {account_id: ` + validID + ` intent_id: ` + validID + `}`
	answerAccount     = `account: {account_id: ` + validID + `}`
	answerNotYet      = ` not_yet: {reason: NOT_YET_REASON_ACCOUNT_STATE_BEHIND}`
	answerRefused     = ` refused: {reason: REFUSAL_REASON_CHECK_FAILED}`
	answerStored      = ` stored: {canonical: "opaque" identity_signature: ` + validSig + `}`
)

func TestSignerAnswerNamesOneSubjectAndOneOutcome(t *testing.T) {
	t.Parallel()

	assertOneofCaseTargetsMessage(t, "SignerFrame", 15, "SignerAnswer")
	if field := messageDescriptor(t, "SignerFrame").Fields().ByNumber(15); field.Name() != "answer" {
		t.Fatalf("SignerFrame field 15 = %s, want answer", field.Name())
	}

	answer := messageDescriptor(t, "SignerAnswer")
	for _, oneof := range []struct {
		name   protoreflect.Name
		fields map[protoreflect.FieldNumber][2]string
	}{
		{"subject", map[protoreflect.FieldNumber][2]string{
			1: {"vault_version", "AnswerVaultVersion"},
			2: {"attempt", "AnswerAttempt"},
			3: {"certificate", "AnswerCertificate"},
			4: {"intent", "AnswerIntent"},
			5: {"account", "AnswerAccount"},
		}},
		{"outcome", map[protoreflect.FieldNumber][2]string{
			6: {"not_yet", "NotYet"},
			7: {"refused", "Refused"},
			8: {"stored", "CertificateStored"},
		}},
	} {
		group := answer.Oneofs().ByName(oneof.name)
		if group == nil {
			t.Fatalf("SignerAnswer has no %s oneof", oneof.name)
		}
		if group.Fields().Len() != len(oneof.fields) {
			t.Fatalf("SignerAnswer.%s case count = %d, want %d", oneof.name, group.Fields().Len(), len(oneof.fields))
		}
		for number, want := range oneof.fields {
			field := group.Fields().ByNumber(number)
			if field == nil || string(field.Name()) != want[0] {
				t.Errorf("SignerAnswer.%s case %d = %v, want %s", oneof.name, number, field, want[0])
				continue
			}
			assertOneofCaseTargetsMessage(t, "SignerAnswer", number, want[1])
		}
	}
	if answer.Fields().Len() != 8 || answer.Oneofs().Len() != 2 {
		t.Fatalf("SignerAnswer has %d fields in %d oneofs, want 8 in 2", answer.Fields().Len(), answer.Oneofs().Len())
	}

	for name, fields := range map[string]map[protoreflect.FieldNumber]fieldContract{
		"AnswerVaultVersion": {
			1: {"vault_id", protoreflect.BytesKind, false},
			2: {"vault_hash", protoreflect.BytesKind, false},
		},
		"AnswerAttempt": {
			1: {"account_id", protoreflect.BytesKind, false},
			2: {"attempt_id", protoreflect.BytesKind, false},
		},
		"AnswerCertificate": {
			1: {"account_id", protoreflect.BytesKind, false},
			2: {"key_epoch", protoreflect.Uint64Kind, false},
			3: {"certificate_hash", protoreflect.BytesKind, false},
		},
		"AnswerIntent": {
			1: {"account_id", protoreflect.BytesKind, false},
			2: {"intent_id", protoreflect.BytesKind, false},
		},
		"AnswerAccount": {
			1: {"account_id", protoreflect.BytesKind, false},
		},
		"NotYet": {
			1: {"reason", protoreflect.EnumKind, false},
		},
		"Refused": {
			1: {"reason", protoreflect.EnumKind, false},
		},
		"CertificateStored": {
			1: {"canonical", protoreflect.BytesKind, false},
			2: {"identity_signature", protoreflect.BytesKind, false},
		},
	} {
		assertFields(t, name, fields)
	}

	assertEnumValues(t, "NotYetReason", []string{
		"NOT_YET_REASON_UNSPECIFIED",
		"NOT_YET_REASON_VAULT_VERSION_BEHIND",
		"NOT_YET_REASON_ACCOUNT_STATE_BEHIND",
		"NOT_YET_REASON_WINDOW_LIMIT",
		"NOT_YET_REASON_VERSION_UNDECIDED",
	})
	assertEnumValues(t, "RefusalReason", []string{
		"REFUSAL_REASON_UNSPECIFIED",
		"REFUSAL_REASON_NOT_PARTICIPANT",
		"REFUSAL_REASON_NO_SHARE",
		"REFUSAL_REASON_ACCOUNT_LIMIT",
		"REFUSAL_REASON_CHECK_FAILED",
		"REFUSAL_REASON_VERSION_LEFT",
		"REFUSAL_REASON_ATTEMPT_FAILED",
	})
}

func TestSignerAnswerValidity(t *testing.T) {
	t.Parallel()

	v := structuralValidator(t)
	for _, tc := range []struct {
		name, text string
		valid      bool
	}{
		{"vault version not yet", answerVault + ` not_yet: {reason: NOT_YET_REASON_VERSION_UNDECIDED}`, true},
		{"attempt refused", answerAttempt + ` refused: {reason: REFUSAL_REASON_ATTEMPT_FAILED}`, true},
		{"certificate not yet", answerCertificate + answerNotYet, true},
		{"certificate stored", answerCertificate + answerStored, true},
		{"intent refused", answerIntent + answerRefused, true},
		{"account refused", answerAccount + answerRefused, true},
		// A short hash breaks both its length and its spelling, so it is checked here rather
		// than as an isolated boundary.
		{"certificate hash of 70 bytes", strings.Replace(answerCertificate, answerHash, `"sha256:`+strings.Repeat("a", 63)+`"`, 1) + answerNotYet, false},
		{"vault hash of 70 bytes", strings.Replace(answerVault, answerHash, `"sha256:`+strings.Repeat("a", 63)+`"`, 1) + answerNotYet, false},
		{"stored without a signature", answerCertificate + ` stored: {canonical: "opaque"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) { validateText(t, v, "SignerAnswer", tc.text, tc.valid) })
	}
}
