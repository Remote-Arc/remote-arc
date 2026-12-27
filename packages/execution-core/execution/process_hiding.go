package execution

import "bytes"

// hiding replaces a secret in output that comes in pieces, before it leaves the
// watcher: the next Agent does not know the secret, and need not.
type hiding struct {
	forms [][]byte
	held  []byte
}

// secretIn hides secret as the command may print it.
func secretIn(secret string) hiding {
	h := hiding{}
	if secret == "" {
		return h
	}
	h.forms = append(h.forms, []byte(secret))
	if other := encodeOutput(secret); len(other) > 0 && !bytes.Equal(other, h.forms[0]) {
		h.forms = append(h.forms, other)
	}
	return h
}

// next returns what of the output can be shown. An end that may be the beginning
// of the secret waits for the next piece, unless this is the last one.
func (h *hiding) next(piece []byte, last bool) []byte {
	if len(h.forms) == 0 {
		return piece
	}
	text := append(h.held, piece...)
	h.held = nil
	for _, form := range h.forms {
		text = bytes.ReplaceAll(text, form, []byte("[secret]"))
	}
	if last {
		return text
	}
	keep := 0
	for _, form := range h.forms {
		for n := min(len(form)-1, len(text)); n > keep; n-- {
			if bytes.HasSuffix(text, form[:n]) {
				keep = n
			}
		}
	}
	h.held = append([]byte{}, text[len(text)-keep:]...)
	return text[:len(text)-keep]
}
