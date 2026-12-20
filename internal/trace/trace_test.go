package trace

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sharanyashetty013-droid/midsave/internal/model"
)

func TestNewStartsWithCurrentVersionAndEmptyOps(t *testing.T) {
	tr := New()
	if tr.Version != Version {
		t.Fatalf("Version = %d, want %d", tr.Version, Version)
	}
	if len(tr.Operations) != 0 {
		t.Fatalf("Operations = %v, want empty", tr.Operations)
	}
}

func TestMarshalUnmarshalRoundTrip(t *testing.T) {
	tr := New()
	tr.Operations = []model.Operation{
		{Seq: 1, Kind: model.OpWrite, Target: "data.txt", Offset: 0, Payload: []byte("hello\n")},
		{Seq: 2, Kind: model.OpFsync, Target: "data.txt"},
	}
	tr.Meta = map[string]string{"app": "writer"}

	raw, err := tr.Marshal()
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	got, err := Unmarshal(raw)
	if err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if got.Version != tr.Version {
		t.Fatalf("version: %d, want %d", got.Version, tr.Version)
	}
	if len(got.Operations) != 2 {
		t.Fatalf("ops: %d, want 2", len(got.Operations))
	}
	if string(got.Operations[0].Payload) != "hello\n" {
		t.Fatalf("payload: %q", got.Operations[0].Payload)
	}
	if got.Operations[1].Kind != model.OpFsync {
		t.Fatalf("op2 kind: %v", got.Operations[1].Kind)
	}
}

func TestPayloadIsBase64InWireFormat(t *testing.T) {
	tr := New()
	tr.Operations = []model.Operation{
		{Seq: 1, Kind: model.OpWrite, Target: "a", Offset: 0, Payload: []byte("hello")},
	}
	raw, err := tr.Marshal()
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	// "hello" base64 = "aGVsbG8="
	if !strings.Contains(string(raw), `"payload": "aGVsbG8="`) {
		t.Fatalf("expected base64 payload in wire output, got:\n%s", raw)
	}
}

func TestUnmarshalRejectsBadVersion(t *testing.T) {
	raw := []byte(`{"version": 99, "operations": [{"seq": 1, "kind": "fsync", "target": "a"}]}`)
	_, err := Unmarshal(raw)
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected *ValidationError, got %T: %v", err, err)
	}
	if ve.Field != "version" {
		t.Fatalf("field = %q, want version", ve.Field)
	}
}

func TestValidateRules(t *testing.T) {
	cases := []struct {
		name    string
		trace   *Trace
		wantFld string
	}{
		{
			name:    "empty operations",
			trace:   &Trace{Version: Version},
			wantFld: "operations",
		},
		{
			name: "first seq not 1",
			trace: &Trace{Version: Version, Operations: []model.Operation{
				{Seq: 2, Kind: model.OpFsync, Target: "a"},
			}},
			wantFld: "seq",
		},
		{
			name: "seq gap",
			trace: &Trace{Version: Version, Operations: []model.Operation{
				{Seq: 1, Kind: model.OpFsync, Target: "a"},
				{Seq: 3, Kind: model.OpFsync, Target: "a"},
			}},
			wantFld: "seq",
		},
		{
			name: "empty target",
			trace: &Trace{Version: Version, Operations: []model.Operation{
				{Seq: 1, Kind: model.OpFsync, Target: ""},
			}},
			wantFld: "target",
		},
		{
			name: "rename missing path",
			trace: &Trace{Version: Version, Operations: []model.Operation{
				{Seq: 1, Kind: model.OpRename, Target: "a", Path: ""},
			}},
			wantFld: "path",
		},
		{
			name: "negative offset",
			trace: &Trace{Version: Version, Operations: []model.Operation{
				{Seq: 1, Kind: model.OpWrite, Target: "a", Offset: -1, Payload: []byte("x")},
			}},
			wantFld: "offset",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.trace.Validate()
			var ve *ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("expected *ValidationError, got %T: %v", err, err)
			}
			if ve.Field != tc.wantFld {
				t.Fatalf("field = %q, want %q", ve.Field, tc.wantFld)
			}
		})
	}
}

func TestUnmarshalRejectsInvalidBase64(t *testing.T) {
	raw := []byte(`{"version": 1, "operations": [{"seq": 1, "kind": "write", "target": "a", "payload": "!!!!"}]}`)
	_, err := Unmarshal(raw)
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected *ValidationError, got %T: %v", err, err)
	}
	if ve.Field != "payload" {
		t.Fatalf("field = %q, want payload", ve.Field)
	}
}

func TestFixtures(t *testing.T) {
	valid := []string{
		"valid_minimal.json",
		"valid_full.json",
		"valid_rename.json",
	}
	for _, name := range valid {
		t.Run("valid/"+name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("testdata", name))
			if err != nil {
				t.Fatalf("read fixture: %v", err)
			}
			if _, err := Unmarshal(raw); err != nil {
				t.Fatalf("valid fixture rejected: %v\n%s", err, raw)
			}
		})
	}

	invalid := []string{
		"invalid_version.json",
		"invalid_seq_order.json",
		"invalid_kind.json",
		"invalid_base64.json",
		"invalid_missing_path.json",
	}
	for _, name := range invalid {
		t.Run("invalid/"+name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("testdata", name))
			if err != nil {
				t.Fatalf("read fixture: %v", err)
			}
			if _, err := Unmarshal(raw); err == nil {
				t.Fatalf("invalid fixture was accepted: %s", raw)
			}
		})
	}
}

func TestCanonicalJSONIsDeterministic(t *testing.T) {
	tr := New()
	tr.Operations = []model.Operation{
		{Seq: 1, Kind: model.OpWrite, Target: "a", Offset: 0, Payload: []byte("x")},
		{Seq: 2, Kind: model.OpFsync, Target: "a"},
	}
	tr.Meta = map[string]string{"app": "x"}

	a, err := tr.Marshal()
	if err != nil {
		t.Fatalf("Marshal #1: %v", err)
	}
	b, err := tr.Marshal()
	if err != nil {
		t.Fatalf("Marshal #2: %v", err)
	}
	if string(a) != string(b) {
		t.Fatalf("Marshal is not deterministic:\n%s\n---\n%s", a, b)
	}
}

func TestWireFormatShape(t *testing.T) {
	tr := New()
	tr.Operations = []model.Operation{
		{Seq: 1, Kind: model.OpAppend, Target: "data.txt", Payload: []byte("1\n")},
	}
	raw, err := tr.Marshal()
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var generic map[string]any
	if err := json.Unmarshal(raw, &generic); err != nil {
		t.Fatalf("unmarshal generic: %v", err)
	}
	ops, ok := generic["operations"].([]any)
	if !ok || len(ops) != 1 {
		t.Fatalf("operations shape: %v", generic["operations"])
	}
	op := ops[0].(map[string]any)
	if op["kind"] != "append" {
		t.Fatalf("kind = %v, want append", op["kind"])
	}
	if op["payload"] != base64.StdEncoding.EncodeToString([]byte("1\n")) {
		t.Fatalf("payload = %v, want base64 of 1\\n", op["payload"])
	}
}
