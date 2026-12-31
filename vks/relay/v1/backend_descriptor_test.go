package relayv1

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// TestSignerHelloReportsEverySuiteOfTheBuild checks that the hello carries every signing
// suite the node's build implements, with an informational description of the build. The
// hub derives everything else, such as the curve, from the suite.
func TestSignerHelloReportsEverySuiteOfTheBuild(t *testing.T) {
	t.Parallel()

	field := messageDescriptor(t, "SignerHello").Fields().ByNumber(9)
	if field == nil {
		t.Fatal("SignerHello field 9 is missing")
	}
	if field.Name() != "backend_descriptors" {
		t.Fatalf("SignerHello field 9 name = %s, want backend_descriptors", field.Name())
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
		2: {"backend", protoreflect.StringKind, false},
		3: {"version", protoreflect.StringKind, false},
	})
}
