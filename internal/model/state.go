package model

// State is the full model state: volatile and durable layers, separated.
// Every operation mutates volatile state. Only an Fsync barrier promotes
// volatile state for the affected target(s) into durable state. A crash
// discards volatile state and preserves durable state exactly as of the last
// completed barrier.
// State is not safe for concurrent use. The model is single-threaded and
// deterministic by construction.
type State struct {
	volatile map[string][]byte
	durable  map[string][]byte
}

// NewState returns an empty State with both layers initialized.
func NewState() *State {
	return &State{
		volatile: make(map[string][]byte),
		durable:  make(map[string][]byte),
	}
}

// Volatile returns a copy of the volatile layer. Mutating the returned map
// does not affect the State.
func (s *State) Volatile() map[string][]byte {
	return cloneLayer(s.volatile)
}

// Durable returns a copy of the durable layer. Mutating the returned map does
// not affect the State.
func (s *State) Durable() map[string][]byte {
	return cloneLayer(s.durable)
}

// Apply applies an operation to the volatile layer.
//
// Apply does NOT promote anything to durable. Promotion happens only via
// Apply on an OpFsync barrier. Applying a non-barrier operation after a
// barrier leaves durable state untouched.
func (s *State) Apply(op Operation) {
	switch op.Kind {
	case OpWrite:
		buf := s.volatile[op.Target]
		end := int(op.Offset) + len(op.Payload)
		if end > len(buf) {
			grown := make([]byte, end)
			copy(grown, buf)
			buf = grown
		}
		copy(buf[op.Offset:], op.Payload)
		s.volatile[op.Target] = buf
	case OpAppend:
		s.volatile[op.Target] = append(append([]byte(nil), s.volatile[op.Target]...), op.Payload...)
	case OpTruncate:
		buf := s.volatile[op.Target]
		n := int(op.Offset)
		if n < len(buf) {
			buf = append([]byte(nil), buf[:n]...)
		}
		s.volatile[op.Target] = buf
	case OpRename:
		s.volatile[op.Path] = append([]byte(nil), s.volatile[op.Target]...)
		delete(s.volatile, op.Target)
	case OpFsync:
		s.Promote(op.Target)
	}
}

// Promote copies the volatile layer into the durable layer.
//
// If target is empty, all targets are promoted. Otherwise only the named
// target is promoted.
func (s *State) Promote(target string) {
	if target == "" {
		s.durable = cloneLayer(s.volatile)
		return
	}
	if buf, ok := s.volatile[target]; ok {
		s.durable[target] = append([]byte(nil), buf...)
	}
}

// Discard drops the volatile layer. Durable state is untouched.
//
// This is the crash action: everything not yet promoted is lost.
func (s *State) Discard() {
	s.volatile = make(map[string][]byte)
}

// Recover returns a State whose durable layer is a snapshot of the current
// durable layer and whose volatile layer is empty. This is the model's
// recovered state after a crash.
func (s *State) Recover() *State {
	return &State{
		volatile: make(map[string][]byte),
		durable:  cloneLayer(s.durable),
	}
}

func cloneLayer(src map[string][]byte) map[string][]byte {
	dst := make(map[string][]byte, len(src))
	for k, v := range src {
		dst[k] = append([]byte(nil), v...)
	}
	return dst
}
