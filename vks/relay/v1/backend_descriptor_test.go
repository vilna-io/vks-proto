package relayv1

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// TestSignerHelloReportsRepeatedSignerBackendDescriptorsInTheHello checks that the hello
// carries the signer's full self-reported MPC backend set. Every vault participant must
// report its suite, curve, backend, and version so support for the account's address
// format can be checked before a DKG attempt. The former singular field 10 remains reserved.
func TestSignerHelloReportsRepeatedSignerBackendDescriptorsInTheHello(t *testing.T) {
	t.Parallel()

	hello := messageDescriptor(t, "SignerHello")

	if hello.Fields().ByNumber(10) != nil {
		t.Fatal("SignerHello field 10 (backend_descriptor) must be reserved, not a live field")
	}
	if !hello.ReservedRanges().Has(10) {
		t.Fatal("SignerHello field number 10 is not reserved")
	}

	field := hello.Fields().ByNumber(12)
	if field == nil {
		t.Fatal("SignerHello field 12 is missing")
	}
	if field.Name() != "backend_descriptors" {
		t.Fatalf("SignerHello field 12 name = %s, want backend_descriptors", field.Name())
	}
	if field.Kind() != protoreflect.MessageKind {
		t.Fatalf("SignerHello.backend_descriptors kind = %s, want message", field.Kind())
	}
	if field.Cardinality() != protoreflect.Repeated {
		t.Fatal("SignerHello.backend_descriptors must be repeated")
	}

	descriptor := field.Message()
	want := packageName + ".SignerBackendDescriptor"
	if descriptor.FullName() != want {
		t.Fatalf("SignerHello.backend_descriptors message = %s, want %s", descriptor.FullName(), want)
	}

	assertFields(t, "SignerBackendDescriptor", map[protoreflect.FieldNumber]fieldContract{
		1: {"suite", protoreflect.StringKind, false},
		2: {"curve", protoreflect.StringKind, false},
		3: {"backend", protoreflect.StringKind, false},
		4: {"version", protoreflect.StringKind, false},
	})
}
