package relayv1

import (
	"testing"

	"buf.build/go/protovalidate"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/dynamicpb"
)

func structuralValidator(t *testing.T) protovalidate.Validator {
	t.Helper()
	var descriptors []protoreflect.MessageDescriptor
	protoregistry.GlobalFiles.RangeFiles(func(file protoreflect.FileDescriptor) bool {
		if file.Package() == packageName {
			for i := 0; i < file.Messages().Len(); i++ {
				descriptors = append(descriptors, file.Messages().Get(i))
			}
		}
		return true
	})
	v, err := protovalidate.New(protovalidate.WithMessageDescriptors(descriptors...), protovalidate.WithDisableLazy())
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func validateText(t *testing.T, v protovalidate.Validator, name, text string, valid bool) {
	t.Helper()
	m := dynamicpb.NewMessage(messageDescriptor(t, protoreflect.Name(name)))
	if err := prototext.Unmarshal([]byte(text), m); err != nil {
		t.Fatal(err)
	}
	err := v.Validate(m)
	if (err == nil) != valid {
		t.Fatalf("%s validity = %t, want %t: %v", name, err == nil, valid, err)
	}
}

func TestSignerStructuralAdmission(t *testing.T) {
	v := structuralValidator(t)
	for _, name := range []string{"VaultInvitation", "RelayEnvelope", "SignerHello", "HubHello", "UpdateRequired",
		"VaultRevisionNotice", "VaultConflictReport", "VaultLineageRequest", "VaultLineage",
		"BackupRoundStart", "ShareBackup", "ShareBackups", "BackupInventory", "BackupRoundResult",
		"ShareRestoreRequest", "ShareRestoreBundle",
	} {
		t.Run(name, func(t *testing.T) { validateText(t, v, name, "", false) })
	}
	validateText(t, v, "ProtocolError", "", false)
}

func TestProtocolErrorUnknownCorrelationsRemainOptional(t *testing.T) {
	v := structuralValidator(t)
	validateText(t, v, "ProtocolError", "code: PROTOCOL_ERROR_CODE_INVALID_ENVELOPE", true)
	validateText(t, v, "ProtocolError", `code: PROTOCOL_ERROR_CODE_INVALID_ENVELOPE account_id: "" attempt_id: "" message_id: "" signer_id: "" control_resource_id: "" account_manifest_hash: "" key_epoch: 0 session_generation: 0`, true)
}

func TestHelloInvalidDisplayNameDoesNotRejectSession(t *testing.T) {
	v := structuralValidator(t)
	const hello = `signer_id: "1234567890123456" hub_id: "1234567890123456" hub_nonce: "12345678901234567890123456789012" identity_signature: "ssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssss" protocol_version: 2 backend_descriptors: {} release_version: "0.10.0"`
	for _, name := range []string{"", ` name: ""`, ` name: "bad\nname"`} {
		validateText(t, v, "SignerHello", hello+name, true)
	}
}
