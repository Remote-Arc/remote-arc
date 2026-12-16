package desktop

import "sync"

// The owner's input from a viewer runs in order on one goroutine, off the
// Relay connection's read loop, which never waits for the computer. Pointer
// moves arrive about 30 a second; when the computer takes longer than that
// to post one, the moves still waiting collapse into the newest, so the
// pointer goes straight to where the hand is now instead of replaying the
// path behind it. Typed text waiting its turn joins the text before it in
// the same way, so typing never falls behind a computer that pastes it.
// Everything else (a button pressed or released, a click, a scroll, a key,
// the end of a session) keeps its place and is never merged, dropped by
// merging or reordered: a move queued before a press is posted before it,
// and moves after it wait behind it.

// inputJob is one viewer message waiting to be sent.
type inputJob struct {
	session    string
	seq        int64
	event      map[string]any
	end        bool
	generation int64
}

// move reports whether the job is a plain pointer move, which a newer one
// can replace.
func (j *inputJob) move() bool {
	kind, _ := j.event["kind"].(string)
	return !j.end && kind == "move"
}

// text is the job's typed text, if it is text.
func (j *inputJob) text() (string, bool) {
	if j.end {
		return "", false
	}
	kind, _ := j.event["kind"].(string)
	text, ok := j.event["text"].(string)
	return text, kind == "text" && ok && text != ""
}

// follows reports whether j comes after last from the same viewer and
// connection, so the two may become one.
func (j *inputJob) follows(last *inputJob) bool {
	return last.session == j.session && last.generation == j.generation && j.seq > last.seq
}

// inputQueue holds at most limit jobs and runs them one at a time with run.
// The zero value is not ready: use newInputQueue.
type inputQueue struct {
	mu      sync.Mutex
	room    *sync.Cond
	jobs    []*inputJob
	running bool
	limit   int
	run     func(*inputJob)
}

func newInputQueue(limit int, run func(*inputJob)) *inputQueue {
	q := &inputQueue{limit: limit, run: run}
	q.room = sync.NewCond(&q.mu)
	return q
}

// add queues a job and reports whether it was taken. A move replaces a move
// from the same session and connection that is last in line and not yet
// started; an older one (a replay) never replaces a newer one. Text joins
// such text the same way, up to maxRemoteText characters. A full queue
// refuses other input, but an end waits for room: held keys must be released.
func (q *inputQueue) add(job *inputJob) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if n := len(q.jobs); n > 0 && job.move() {
		if last := q.jobs[n-1]; last.move() && last.session == job.session && last.generation == job.generation {
			if job.seq > last.seq {
				q.jobs[n-1] = job
			}
			return true
		}
	}
	if n := len(q.jobs); n > 0 {
		last := q.jobs[n-1]
		before, wasText := last.text()
		after, isText := job.text()
		if wasText && isText && job.follows(last) && len([]rune(before+after)) <= maxRemoteText {
			joined := *job
			joined.event = map[string]any{"kind": "text", "text": before + after}
			q.jobs[n-1] = &joined
			return true
		}
	}
	for len(q.jobs) >= q.limit {
		if !job.end {
			return false
		}
		q.room.Wait()
	}
	q.jobs = append(q.jobs, job)
	if !q.running {
		q.running = true
		go q.drain()
	}
	return true
}

// drain runs the queued jobs in order until none is left.
func (q *inputQueue) drain() {
	q.mu.Lock()
	for len(q.jobs) > 0 {
		job := q.jobs[0]
		q.jobs[0] = nil
		q.jobs = q.jobs[1:]
		q.room.Broadcast()
		q.mu.Unlock()
		q.run(job)
		q.mu.Lock()
	}
	q.running = false
	q.mu.Unlock()
}
