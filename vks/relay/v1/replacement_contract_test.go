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
		if (v.Validate(m) == nil) != (size >= min && size <= max) {
			t.Errorf("%s.%s size %d: validity = %t, want %t", message, field, size, v.Validate(m) == nil, !(size < min || size > max))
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
