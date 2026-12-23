package desktop

import (
	"errors"
	"sync/atomic"
	"time"
)

// Asking another program for something, such as what its window shows, can take
// as long as that program likes: one that hangs never answers. Such a question
// runs on a thread of its own, never on one that the owner's input or the
// screen needs, and whoever asked waits for a limited time.

var (
	errNoAnswer     = errors.New("the app did not answer in time. It may be busy or not responding")
	errStillWaiting = errors.New("an app that was asked before has still not answered. It may not be responding")
)

// ask runs question through do, on the thread that is only for such questions,
// and gives up on it after limit. The question goes on until the program
// answers or the system gives up on it; busy is true for that long, and
// another question is refused at once instead of waiting behind it. late tells
// the question that nobody waits for it any more, so it must not do what it
// was asked to do.
func ask[T any](busy *atomic.Bool, do func(func() error) error, limit time.Duration, question func(late func() bool) (T, error)) (T, error) {
	type answer struct {
		value T
		err   error
	}
	var none T
	if !busy.CompareAndSwap(false, true) {
		return none, errStillWaiting
	}
	var late atomic.Bool
	answered := make(chan answer, 1)
	go func() {
		var got answer
		got.err = do(func() (err error) {
			got.value, err = question(late.Load)
			return err
		})
		busy.Store(false)
		answered <- got
	}()
	timer := time.NewTimer(limit)
	defer timer.Stop()
	select {
	case got := <-answered:
		return got.value, got.err
	case <-timer.C:
		late.Store(true)
		return none, errNoAnswer
	}
}
