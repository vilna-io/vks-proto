package relayv1

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// TestSignerHelloAnnouncesAndHubHelloAnswersTheSignerName proves the signer
// name fields are unsigned display metadata outside every signed body, like
// backend_descriptors: SignerHello.name (8) is set by the node's administrator,
// and HubHello.signer_name (8) / signer_name_status (9) are the hub's answer
// about its own catalogue. No decision rests on this name; a signed canonical
// body never carries it.
func TestSignerHelloAnnouncesAndHubHelloAnswersTheSignerName(t *testing.T) {
	t.Parallel()

	hello := messageDescriptor(t, "SignerHello")
	name := hello.Fields().ByNumber(8)
	if name == nil {
		t.Fatal("SignerHello field 8 is missing")
	}
	if name.Name() != "name" {
		t.Fatalf("SignerHello field 8 name = %s, want name", name.Name())
	}
	if name.Kind() != protoreflect.StringKind {
		t.Fatalf("SignerHello.name kind = %s, want string", name.Kind())
	}
	if name.Cardinality() == protoreflect.Repeated {
		t.Fatal("SignerHello.name must not be repeated")
	}

	hub := messageDescriptor(t, "HubHello")

	signerName := hub.Fields().ByNumber(8)
	if signerName == nil {
		t.Fatal("HubHello field 8 is missing")
	}
	if signerName.Name() != "signer_name" {
		t.Fatalf("HubHello field 8 name = %s, want signer_name", signerName.Name())
	}
	if signerName.Kind() != protoreflect.StringKind {
		t.Fatalf("HubHello.signer_name kind = %s, want string", signerName.Kind())
	}
	if signerName.Cardinality() == protoreflect.Repeated {
		t.Fatal("HubHello.signer_name must not be repeated")
	}

	status := hub.Fields().ByNumber(9)
	if status == nil {
		t.Fatal("HubHello field 9 is missing")
	}
	if status.Name() != "signer_name_status" {
		t.Fatalf("HubHello field 9 name = %s, want signer_name_status", status.Name())
	}
	if status.Kind() != protoreflect.EnumKind {
		t.Fatalf("HubHello.signer_name_status kind = %s, want enum", status.Kind())
	}
	if status.Cardinality() == protoreflect.Repeated {
		t.Fatal("HubHello.signer_name_status must not be repeated")
	}

	wantEnum := packageName + ".SignerNameStatus"
	if status.Enum().FullName() != wantEnum {
		t.Fatalf("HubHello.signer_name_status enum = %s, want %s", status.Enum().FullName(), wantEnum)
	}

	type enumValue struct {
		name   string
		number protoreflect.EnumNumber
	}
	want := []enumValue{
		{"SIGNER_NAME_STATUS_UNSPECIFIED", 0},
		{"SIGNER_NAME_STATUS_ACCEPTED", 1},
		{"SIGNER_NAME_STATUS_CONFLICT", 2},
	}
	enum := enumDescriptor(t, "SignerNameStatus")
	if enum.Values().Len() != len(want) {
		t.Fatalf("SignerNameStatus value count = %d, want %d", enum.Values().Len(), len(want))
	}
	for index, expect := range want {
		value := enum.Values().Get(index)
		if string(value.Name()) != expect.name {
			t.Errorf("SignerNameStatus value %d name = %s, want %s", index, value.Name(), expect.name)
		}
		if value.Number() != expect.number {
			t.Errorf("SignerNameStatus value %s number = %d, want %d", value.Name(), value.Number(), expect.number)
		}
	}
}
