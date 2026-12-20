package relayv1

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestEnrollmentDescriptorAndStreamLookup(t *testing.T) {
	service := serviceDescriptor(t, "SignerEnrollmentService")
	for _, name := range []protoreflect.Name{"BeginEnrollment", "CompleteEnrollment"} {
		method := service.Methods().ByName(name)
		if method == nil || method.IsStreamingClient() || method.IsStreamingServer() {
			t.Fatalf("%s must exist as unary enrollment operation", name)
		}
	}
	if serviceDescriptor(t, "SignerRelay").Methods().ByName("ResolveSigners") != nil {
		t.Fatal("unauthenticated unary discovery must be removed")
	}
	assertOneofCaseTargetsMessage(t, "SignerFrame", 13, "SignerBundleRequest")
	assertOneofCaseTargetsMessage(t, "HubFrame", 17, "SignerBundleResult")
	assertFields(t, "SignerBundleRequest", map[protoreflect.FieldNumber]fieldContract{
		1: {"signer_ids", protoreflect.BytesKind, true},
		2: {"request_id", protoreflect.BytesKind, false},
	})
	assertFields(t, "BeginEnrollmentRequest", map[protoreflect.FieldNumber]fieldContract{
		1: {"token", protoreflect.StringKind, false},
	})
	assertFields(t, "BeginEnrollmentResponse", map[protoreflect.FieldNumber]fieldContract{
		1: {"hub_id", protoreflect.BytesKind, false},
		2: {"hub_identity_public_key", protoreflect.BytesKind, false},
		3: {"endpoint", protoreflect.StringKind, false},
		4: {"challenge", protoreflect.BytesKind, false},
		5: {"expires_at_unix_ms", protoreflect.Int64Kind, false},
		6: {"is_completed", protoreflect.BoolKind, false},
	})
	assertFields(t, "CompleteEnrollmentRequest", map[protoreflect.FieldNumber]fieldContract{
		1: {"token", protoreflect.StringKind, false},
		2: {"signer_id", protoreflect.BytesKind, false},
		3: {"identity_public_key", protoreflect.BytesKind, false},
		4: {"encryption_public_key", protoreflect.BytesKind, false},
		5: {"signed_at_unix_ms", protoreflect.Int64Kind, false},
		6: {"challenge_signature", protoreflect.BytesKind, false},
	})
	assertFields(t, "CompleteEnrollmentResponse", map[protoreflect.FieldNumber]fieldContract{
		1: {"hub_id", protoreflect.BytesKind, false},
		2: {"hub_identity_public_key", protoreflect.BytesKind, false},
		3: {"endpoint", protoreflect.StringKind, false},
	})
	assertFields(t, "SignerBundleResult", map[protoreflect.FieldNumber]fieldContract{
		1: {"request_id", protoreflect.BytesKind, false},
		2: {"response", protoreflect.MessageKind, false},
		3: {"error", protoreflect.EnumKind, false},
	})
}

func TestSupportServiceReturnsOpaqueSignedPolicy(t *testing.T) {
	t.Parallel()

	service := serviceDescriptor(t, "SignerSupportService")
	if service.Methods().Len() != 1 {
		t.Fatalf("SignerSupportService has %d methods, want 1", service.Methods().Len())
	}
	method := service.Methods().ByName("GetSupportPolicy")
	if method == nil || method.IsStreamingClient() || method.IsStreamingServer() {
		t.Fatal("GetSupportPolicy must exist as a unary operation")
	}
	if got := method.Input().Name(); got != "GetSupportPolicyRequest" {
		t.Fatalf("GetSupportPolicy input = %s", got)
	}
	if got := method.Output().Name(); got != "GetSupportPolicyResponse" {
		t.Fatalf("GetSupportPolicy output = %s", got)
	}
	assertFields(t, "GetSupportPolicyRequest", map[protoreflect.FieldNumber]fieldContract{})
	assertFields(t, "GetSupportPolicyResponse", map[protoreflect.FieldNumber]fieldContract{
		1: {"policy", protoreflect.BytesKind, false},
		2: {"identity_signature", protoreflect.BytesKind, false},
	})

	v := structuralValidator(t)
	signature := strings.Repeat("s", 64)
	validateText(t, v, "GetSupportPolicyRequest", ``, true)
	validateText(t, v, "GetSupportPolicyResponse", `policy: "p" identity_signature: "`+signature+`"`, true)
	validateText(t, v, "GetSupportPolicyResponse", `policy: "`+strings.Repeat("p", 65536)+`" identity_signature: "`+signature+`"`, true)
	validateText(t, v, "GetSupportPolicyResponse", `identity_signature: "`+signature+`"`, false)
	validateText(t, v, "GetSupportPolicyResponse", `policy: "`+strings.Repeat("p", 65537)+`" identity_signature: "`+signature+`"`, false)
	validateText(t, v, "GetSupportPolicyResponse", `policy: "p" identity_signature: "`+signature[:63]+`"`, false)
	validateText(t, v, "GetSupportPolicyResponse", `policy: "p"`, false)
}
