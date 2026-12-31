package relayv1

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	"buf.build/go/protovalidate"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

type boundaryCase struct {
	Name    string `json:"name"`
	Message string `json:"message"`
	File    string `json:"file"`
	Valid   bool   `json:"valid"`
	Field   string `json:"field"`
	Rule    string `json:"rule"`
}

func TestSignerIsolatedValidationBoundaries(t *testing.T) {
	v := structuralValidator(t)
	raw, err := os.ReadFile("testdata/boundaries/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []boundaryCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) != 83 {
		t.Fatalf("boundary inventory: %d cases, want 83", len(cases))
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			text, err := os.ReadFile("testdata/boundaries/" + tc.File)
			if err != nil {
				t.Fatal(err)
			}
			m := dynamicpb.NewMessage(messageDescriptor(t, protoreflect.Name(tc.Message)))
			if err := prototext.Unmarshal(text, m); err != nil {
				t.Fatal(err)
			}
			err = v.Validate(m)
			if tc.Valid {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var invalid *protovalidate.ValidationError
			if !errors.As(err, &invalid) || len(invalid.Violations) == 0 {
				t.Fatalf("expected isolated %s/%s rejection, got %v", tc.Field, tc.Rule, err)
			}
			for _, violation := range invalid.Violations {
				if field := protovalidate.FieldPathString(violation.Proto.GetField()); field != tc.Field || violation.Proto.GetRuleId() != tc.Rule {
					t.Fatalf("unrelated rejection: field=%s rule=%s; want %s/%s", field, violation.Proto.GetRuleId(), tc.Field, tc.Rule)
				}
			}
		})
	}
}
