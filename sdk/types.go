package sdk

import (
	"github.com/sharanyashetty013-droid/midsave/internal/model"
	"github.com/sharanyashetty013-droid/midsave/internal/trace"
)

// Public names for internal types used by the SDK.
type (
	Seq       = model.Seq
	Operation = model.Operation
	OpKind    = model.OpKind
	Trace     = trace.Trace
)

const (
	OpWrite    = model.OpWrite
	OpAppend   = model.OpAppend
	OpTruncate = model.OpTruncate
	OpRename   = model.OpRename
	OpFsync    = model.OpFsync
)
