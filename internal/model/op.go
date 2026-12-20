// Package model defines the crash-consistency model for Midsave v2.
// It is the foundation every later v2 package depends on: the operation
// stream, volatile/durable state separation, barrier semantics, crash-point
// addressing, and the invariant contract.
// The model is purely deterministic. No wall-clock time, no randomness, and no
// filesystem behavior enter the model. Given the same operation sequence and
// crash point, it produces identical state every time.
package model

// OpKind identifies a persistence operation.
type OpKind int

const (
	// OpWrite writes Payload to Target at Offset.
	OpWrite OpKind = iota
	// OpAppend appends Payload to Target.
	OpAppend
	// OpTruncate truncates Target to Offset.
	OpTruncate
	// OpRename renames Target to Path.
	OpRename
	// OpFsync is a durability barrier for Target (or all targets if empty).
	OpFsync
)

// String returns the lowercase name of the operation kind.
func (k OpKind) String() string {
	switch k {
	case OpWrite:
		return "write"
	case OpAppend:
		return "append"
	case OpTruncate:
		return "truncate"
	case OpRename:
		return "rename"
	case OpFsync:
		return "fsync"
	default:
		return "unknown"
	}
}

// Seq is a monotonic logical clock assigned by the recorder.
type Seq uint64

// Operation is a single persistence intent emitted by the application.
type Operation struct {
	// Seq is the monotonic logical clock. Assigned by the recorder.
	Seq Seq
	// Kind is the operation type.
	Kind OpKind
	// Target is the logical file or key the operation applies to.
	// Opaque to the model.
	Target string
	// Offset is the byte offset (Write/Truncate) or unused otherwise.
	Offset int64
	// Payload is the bytes for Write/Append. Nil otherwise.
	Payload []byte
	// Path is the destination for Rename. Empty otherwise.
	Path string
}

// IsBarrier reports whether the operation is a durability barrier.
func (o Operation) IsBarrier() bool {
	return o.Kind == OpFsync
}

// CrashSide identifies which side of an operation a crash point is on.
type CrashSide int

const (
	// CrashBefore crashes before the operation is applied.
	CrashBefore CrashSide = iota
	// CrashAfter crashes after the operation is applied, before the next.
	CrashAfter
)

// CrashPoint addresses a position in the operation stream.
type CrashPoint struct {
	// Seq is the operation the crash point is relative to.
	Seq Seq
	// Side is Before or After Seq.
	Side CrashSide
}
