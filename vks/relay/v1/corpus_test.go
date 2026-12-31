package relayv1

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

func TestReviewedSignerCorpusAndWirePresence(t *testing.T) {
	v := structuralValidator(t)
	paths, err := filepath.Glob("testdata/structural/*.textproto")
	if err != nil || len(paths) != 39 {
		t.Fatalf("corpus inventory: %d fixtures, %v", len(paths), err)
	}
	for _, path := range paths {
		name := strings.TrimSuffix(filepath.Base(path), ".textproto")
		t.Run(name, func(t *testing.T) {
			text, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			m := dynamicpb.NewMessage(messageDescriptor(t, protoreflect.Name(name)))
			if err := prototext.Unmarshal(text, m); err != nil {
				t.Fatal(err)
			}
			if err := v.Validate(m); err != nil {
				t.Fatal(err)
			}
			wire, err := proto.Marshal(m)
			if err != nil {
				t.Fatal(err)
			}
			wire = protowire.AppendTag(wire, 200, protowire.VarintType)
			wire = protowire.AppendVarint(wire, 42)
			decoded := dynamicpb.NewMessage(m.Descriptor())
			if err := proto.Unmarshal(wire, decoded); err != nil {
				t.Fatal(err)
			}
			if len(decoded.GetUnknown()) == 0 {
				t.Fatal("unknown additive field discarded")
			}
			if err := v.Validate(decoded); err != nil {
				t.Fatal(err)
			}
			m.SetUnknown(decoded.GetUnknown())
			if !proto.Equal(m, decoded) {
				t.Fatal("wire round trip changed presence or bytes")
			}
			for i := 0; i < m.Descriptor().Fields().Len(); i++ {
				f := m.Descriptor().Fields().Get(i)
				// Concrete non-error byte identities/artifacts are mandatory; the
				// certificate result-party signature and error correlations are optional.
				if f.Kind() != protoreflect.BytesKind || f.IsList() || name == "ProtocolError" || f.Name() == "quorum_signature" {
					continue
				}
				malformedValues := [][]byte{nil, {1}}
				if strings.HasSuffix(string(f.Name()), "canonical") {
					malformedValues = [][]byte{nil, {}}
				}
				for _, malformed := range malformedValues {
					bad := proto.Clone(m).ProtoReflect()
					if malformed == nil {
						bad.Clear(f)
					} else {
						bad.Set(f, protoreflect.ValueOfBytes(malformed))
					}
					if v.Validate(bad.Interface()) == nil {
						t.Fatalf("accepted invalid %s.%s", name, f.Name())
					}
				}
			}
		})
	}
}

// A frame case added by a newer peer reaches an older reader as an unknown field. The
// frame decodes with no payload, keeps the unknown bytes and passes validation.
func TestUnknownFramePayloadDecodesEmptyAndIsPreserved(t *testing.T) {
	v := structuralValidator(t)
	wire := protowire.AppendTag(nil, 99, protowire.BytesType)
	wire = protowire.AppendBytes(wire, []byte{0x0a, 0x03, 'n', 'e', 'w'})
	for _, frame := range []proto.Message{&HubFrame{}, &SignerFrame{}} {
		name := string(frame.ProtoReflect().Descriptor().Name())
		if err := proto.Unmarshal(wire, frame); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		m := frame.ProtoReflect()
		if m.WhichOneof(m.Descriptor().Oneofs().ByName("payload")) != nil {
			t.Fatalf("%s: unknown case decoded into a known payload", name)
		}
		if !bytes.Equal(m.GetUnknown(), wire) {
			t.Fatalf("%s: unknown payload bytes not preserved", name)
		}
		if err := v.Validate(frame); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		again, err := proto.Marshal(frame)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !bytes.Equal(again, wire) {
			t.Fatalf("%s: re-marshal changed the unknown payload", name)
		}
	}
}

func TestSignerFramePayloadsBelongToRelayPackage(t *testing.T) {
	for _, name := range []protoreflect.Name{"SignerFrame", "HubFrame"} {
		fields := messageDescriptor(t, name).Fields()
		for i := 0; i < fields.Len(); i++ {
			if fields.Get(i).Message().ParentFile().Package() != packageName {
				t.Fatal("signer frame payload belongs to a different protocol package")
			}
		}
	}
}

func TestSignerCollectionBounds(t *testing.T) {
	v := structuralValidator(t)
	for _, tc := range []struct {
		message, field string
		min, max       int
	}{
		{"SignerBundleRequest", "signer_ids", 0, 64},
		{"ActivationRequest", "quorum_signer_ids", 1, 5},
		{"SigningAttemptRequest", "quorum_signer_ids", 1, 5},
	} {
		text, err := os.ReadFile("testdata/structural/" + tc.message + ".textproto")
		if err != nil {
			t.Fatal(err)
		}
		for _, size := range []int{0, tc.min, tc.max, tc.max + 1} {
			m := dynamicpb.NewMessage(messageDescriptor(t, protoreflect.Name(tc.message)))
			if err := prototext.Unmarshal(text, m); err != nil {
				t.Fatal(err)
			}
			f := m.Descriptor().Fields().ByName(protoreflect.Name(tc.field))
			list := m.Mutable(f).List()
			list.Truncate(0)
			for i := 0; i < size; i++ {
				list.Append(protoreflect.ValueOfBytes([]byte(fmt.Sprintf("%016d", i+1))))
			}
			if (v.Validate(m) == nil) != (size >= tc.min && size <= tc.max) {
				t.Fatalf("%s.%s size %d", tc.message, tc.field, size)
			}
		}
	}
}

func TestEnrollmentBooleanPresenceAndLookupOutcome(t *testing.T) {
	v := structuralValidator(t)
	raw, err := os.ReadFile("testdata/structural/BeginEnrollmentResponse.textproto")
	if err != nil {
		t.Fatal(err)
	}
	m := dynamicpb.NewMessage(messageDescriptor(t, "BeginEnrollmentResponse"))
	if err := prototext.Unmarshal(raw, m); err != nil {
		t.Fatal(err)
	}
	f := m.Descriptor().Fields().ByName("is_completed")
	if !m.Has(f) || m.Get(f).Bool() {
		t.Fatal("explicit false completion state lost")
	}
	m.Clear(f)
	if v.Validate(m) == nil {
		t.Fatal("missing completion state accepted")
	}
	for _, text := range []string{
		`request_id: "1234567890123456" error: SIGNER_BUNDLE_ERROR_UNSPECIFIED`,
		`request_id: "\000\000\000\000\000\000\000\000\000\000\000\000\000\000\000\000" response: {}`,
	} {
		validateText(t, v, "SignerBundleResult", text, false)
	}
}
