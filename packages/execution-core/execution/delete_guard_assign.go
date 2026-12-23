package execution

// Assignments, and the ones that run only sometimes: in a block, or after &&.
// Such a variable has its new value until the block or the chain ends. From
// there on it can have the old value too, and a delete is judged with both.

type maybeValue struct {
	name string
	// before is the value it had; known is false when that cannot be told.
	before string
	known  bool
	// chain: it ends with a run of && commands, and otherwise with its block.
	chain bool
	block int
}

// followAssignments reads a segment of a POSIX shell that only sets variables,
// NAME=value. It reports whether it was one.
func (st *guardState) followAssignments(ws []guardWord, shell shellKind) bool {
	if shell != shellSh {
		return false
	}
	if len(ws) == 0 {
		return false
	}
	for _, w := range ws {
		if !assignRe.MatchString(w.raw) {
			return false
		}
	}
	for _, w := range ws {
		if name, value, ok := assignment(w, true, st); ok {
			st.assign(name, value)
		}
	}
	return true
}

// assign gives a variable a value, or nil for one that cannot be told.
func (st *guardState) assign(name string, value *string) {
	chain := st.op == "&&" || st.op == "||"
	if chain || len(st.opened) > 0 {
		before, known := "", true
		if old, tracked := st.vars[name]; tracked {
			if known = old != nil; known {
				before = *old
			}
		} else if inherited := lookupGuardEnv(st.ctx, name); inherited != "" {
			before = inherited
		}
		st.maybe = append(st.maybe, maybeValue{name, before, known, chain, len(st.opened)})
	}
	st.vars[name] = value
}

// settle joins the old values back in for the assignments that have ended. It
// reports whether there was one.
func (st *guardState) settle(ended func(maybeValue) bool) (any bool) {
	for i := len(st.maybe) - 1; i >= 0; i-- {
		m := st.maybe[i]
		if !ended(m) {
			continue
		}
		any = true
		// Inside another block, that one may not have run either.
		if block := min(m.block, len(st.opened)); block > 0 {
			st.maybe[i].chain, st.maybe[i].block = false, block
		} else {
			st.maybe = append(st.maybe[:i:i], st.maybe[i+1:]...)
		}
		now := st.vars[m.name]
		if now == nil {
			continue
		}
		st.vars[m.name] = nil
		before, after := st.expand(m.before), st.expand(*now)
		if text, ok := st.choose(append(before, after...)); ok && m.known && before != nil && after != nil {
			st.vars[m.name] = &text
		}
	}
	return any
}
