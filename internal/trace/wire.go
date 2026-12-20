package trace

import (
	"encoding/base64"
	"encoding/json"
	"fmt"

	"github.com/sharanyashetty013-droid/midsave/internal/model"
)

// WireOperation is the JSON representation of a model.Operation.
//
// model.Operation uses []byte for Payload and an enum for Kind; the wire
// format uses base64 strings and kind names so traces are portable and
// inspectable.
type WireOperation struct {
	Seq     uint64 `json:"seq"`
	Kind    string `json:"kind"`
	Target  string `json:"target"`
	Offset  int64  `json:"offset,omitempty"`
	Payload string `json:"payload,omitempty"`
	Path    string `json:"path,omitempty"`
}

var kindToName = map[model.OpKind]string{
	model.OpWrite:    "write",
	model.OpAppend:   "append",
	model.OpTruncate: "truncate",
	model.OpRename:   "rename",
	model.OpFsync:    "fsync",
}

var nameToKind = map[string]model.OpKind{
	"write":    model.OpWrite,
	"append":   model.OpAppend,
	"truncate": model.OpTruncate,
	"rename":   model.OpRename,
	"fsync":    model.OpFsync,
}

func toWire(op model.Operation) WireOperation {
	w := WireOperation{
		Seq:    uint64(op.Seq),
		Kind:   kindToName[op.Kind],
		Target: op.Target,
		Offset: op.Offset,
		Path:   op.Path,
	}
	if len(op.Payload) > 0 {
		w.Payload = base64.StdEncoding.EncodeToString(op.Payload)
	}
	return w
}

func fromWire(w WireOperation) (model.Operation, error) {
	kind, ok := nameToKind[w.Kind]
	if !ok {
		return model.Operation{}, &ValidationError{
			Field:  "kind",
			Reason: fmt.Sprintf("unknown kind %q", w.Kind),
		}
	}
	op := model.Operation{
		Seq:    model.Seq(w.Seq),
		Kind:   kind,
		Target: w.Target,
		Offset: w.Offset,
		Path:   w.Path,
	}
	if w.Payload != "" {
		raw, err := base64.StdEncoding.DecodeString(w.Payload)
		if err != nil {
			return model.Operation{}, &ValidationError{
				Field:  "payload",
				Reason: fmt.Sprintf("invalid base64: %v", err),
			}
		}
		op.Payload = raw
	}
	return op, nil
}

// wireTrace mirrors Trace with WireOperation slices for JSON round-tripping.
type wireTrace struct {
	Version    int               `json:"version"`
	Operations []WireOperation   `json:"operations"`
	Meta       map[string]string `json:"meta,omitempty"`
}

// MarshalJSON encodes Trace in the wire format (base64 payloads, string kinds).
func (t *Trace) MarshalJSON() ([]byte, error) {
	wt := wireTrace{
		Version:    t.Version,
		Operations: make([]WireOperation, len(t.Operations)),
		Meta:       t.Meta,
	}
	for i, op := range t.Operations {
		wt.Operations[i] = toWire(op)
	}
	return json.Marshal(wt)
}

// UnmarshalJSON decodes Trace from the wire format.
//
// Validation is deliberately NOT done here so Unmarshal can control ordering
// of parse errors vs validation errors. Call Validate explicitly or use
// Unmarshal, which does both.
func (t *Trace) UnmarshalJSON(data []byte) error {
	var wt wireTrace
	if err := json.Unmarshal(data, &wt); err != nil {
		return err
	}
	t.Version = wt.Version
	t.Meta = wt.Meta
	t.Operations = make([]model.Operation, len(wt.Operations))
	for i, w := range wt.Operations {
		op, err := fromWire(w)
		if err != nil {
			if ve, ok := err.(*ValidationError); ok {
				ve.Seq = int(w.Seq)
			}
			return err
		}
		t.Operations[i] = op
	}
	return nil
}
