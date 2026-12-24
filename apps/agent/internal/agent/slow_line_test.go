package agent

import (
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func inBothRhythms(t *testing.T, test func(t *testing.T, restless bool)) {
	for name, restless := range map[string]bool{"usual rhythm": false, "watched closely": true} {
		t.Run(name, func(t *testing.T) { synctest.Test(t, func(t *testing.T) { test(t, restless) }) })
	}
}

// The pings waited behind the result in the system's buffer, so no answer came
// for as long as that took, and a line that was only slow was given up.
func TestALineThatIsOnlySlowIsKept(t *testing.T) {
	inBothRhythms(t, func(t *testing.T, restless bool) {
		relay := &askingRelay{calls: 1, allowed: 45 * time.Second}
		relay.over(t, &slowLine{speed: 60 << 10, delay: 50 * time.Millisecond}, 2*megabyte, restless, func() bool {
			return time.Since(relay.began) > 3*time.Minute
		})
		results := relay.seen("result")
		if relay.connected != 1 || len(results) != 1 {
			t.Fatalf("%d connections and %d results, want one of each", relay.connected, len(results))
		}
		if got := results[0]; got.size < 2*megabyte || got.after > 40*time.Second {
			t.Fatalf("%d bytes came after %s: %.200s", got.size, got.after, got.message["error"])
		}
	})
}

// 6 MB need 100 seconds here. The connection ended over it, and the AI, told
// nothing, asked for the same again.
func TestAResultTheLineCannotTakeIsGivenUpAndNotTheLine(t *testing.T) {
	for name, allowed := range map[string]time.Duration{"a call with a deadline": 45 * time.Second, "a long one": 2 * time.Minute, "no deadline": 0} {
		t.Run(name, func(t *testing.T) {
			inBothRhythms(t, func(t *testing.T, restless bool) {
				relay := &askingRelay{calls: 2, allowed: allowed}
				relay.over(t, &slowLine{speed: 60 << 10, delay: 50 * time.Millisecond}, 6*megabyte, restless, func() bool {
					return time.Since(relay.began) > 5*time.Minute
				})
				results := relay.seen("result")
				if relay.connected != 1 || len(results) != 2 {
					t.Fatalf("%d connections and %d results, want 1 and 2", relay.connected, len(results))
				}
				limit := writeLimit
				if allowed > 0 {
					limit = min(limit, allowed)
				}
				for n, result := range results {
					text, _ := result.message["error"].(string)
					if !strings.HasPrefix(text, "RESULT_TOO_LARGE_FOR_CONNECTION: ") || !strings.Contains(text, "6.0 MB") {
						t.Errorf("result %d: %.200s", n, text)
					}
					if n == 0 && result.after > limit {
						t.Errorf("the AI was told after %s, when nobody waited any more", result.after)
					}
				}
				if relay.dropped.Load() != 2 {
					t.Errorf("%d messages were cut short, want 2", relay.dropped.Load())
				}
			})
		})
	}
}

// A line can turn slow in the middle of a result, with much of it on its way.
func TestALineThatTurnsSlowUnderAResultIsKept(t *testing.T) {
	inBothRhythms(t, func(t *testing.T, restless bool) {
		relay := &askingRelay{calls: 1, allowed: 45 * time.Second}
		relay.over(t, &slowLine{speed: 300 << 10, slows: megabyte, delay: 50 * time.Millisecond}, 6*megabyte, restless, func() bool {
			return time.Since(relay.began) > 5*time.Minute
		})
		results := relay.seen("result")
		if relay.connected != 1 || len(results) != 1 {
			t.Fatalf("%d connections and %d results, want one of each", relay.connected, len(results))
		}
		if text, _ := results[0].message["error"].(string); !strings.HasPrefix(text, "RESULT_TOO_LARGE_FOR_CONNECTION: ") {
			t.Errorf("the answer: %.200s", text)
		}
	})
}

// Nobody waits for a result that is hopeless on this line until its time is up.
func TestAHopelessResultIsAnsweredSoon(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		relay := &askingRelay{calls: 1, allowed: 45 * time.Second}
		relay.over(t, &slowLine{speed: 60 << 10, delay: 50 * time.Millisecond}, 20*megabyte, false, func() bool {
			return len(relay.seen("result")) > 0
		})
		if got := relay.seen("result")[0]; got.after > 15*time.Second || relay.connected != 1 {
			t.Fatalf("told after %s, on connection %d", got.after, relay.connected)
		}
	})
}

// Whatever can still arrive in time is sent. At first the Agent measures its own
// caution and the distance, not the line, and work often ends shortly before its
// time is up.
func TestAResultThatCanArriveInTimeIsSent(t *testing.T) {
	const ms = time.Millisecond
	var tried atomic.Int32
	// Side by side, as there are many. Each has its own time.
	t.Run("all", func(t *testing.T) {
		for _, size := range []int{megabyte / 2, megabyte, 2 * megabyte, 6 * megabyte} {
			for _, away := range []time.Duration{5 * ms, 25 * ms, 50 * ms, 100 * ms, 250 * ms} {
				for _, speed := range []int64{megabyte, 3 * megabyte, 12 * megabyte} {
					t.Run(fmt.Sprintf("%d KB, %s away, %d MB a second", size/1024, away, speed/megabyte), func(t *testing.T) {
						t.Parallel()
						result := map[string]any{"type": "result", "id": "a", "result": strings.Repeat("x", size)}
						for _, left := range []time.Duration{1500 * ms, 3 * time.Second, 6 * time.Second, 7 * time.Second} {
							// Three round trips for the Agent's caution, which a real line,
							// starting slowly, needs anyway, and a little for the frames.
							if needs := time.Duration(size) * time.Second / time.Duration(speed); needs*102/100+3*away > left {
								continue
							}
							tried.Add(1)
							synctest.Test(t, func(t *testing.T) {
								writer, arrived := writerOver(t, &slowLine{speed: speed, delay: away})
								began := time.Now()
								if err := writer.sendResult("a", result, began.Add(left)); err != nil {
									t.Errorf("%s left: %v after %s", left, err, time.Since(began))
									return
								}
								if <-arrived; time.Since(began) > left {
									t.Errorf("%s left: came after %s", left, time.Since(began))
								}
							})
						}
					})
				}
			}
		}
	})
	if tried.Load() < 190 {
		t.Fatalf("only %d of these can arrive in time", tried.Load())
	}
}

// Pictures of the screen can keep the line busy for a long time, and say little
// about how fast it is.
func TestALargeResultAfterManySmallMessagesIsAsFast(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		writer, arrived := writerOver(t, &slowLine{speed: 12 * megabyte, delay: 300 * time.Millisecond})
		for range 400 {
			if err := writer.send(strings.Repeat("x", writeStep)); err != nil {
				t.Fatal(err)
			}
			time.Sleep(250 * time.Millisecond)
		}
		began := time.Now()
		if err := writer.send(strings.Repeat("x", 6*megabyte)); err != nil {
			t.Fatal(err)
		}
		for <-arrived < megabyte {
		}
		// The line needs 800 milliseconds.
		if took := time.Since(began); took > 1100*time.Millisecond {
			t.Errorf("6 MB took %s", took)
		}
	})
}

// A message that is cut short must still be text, or something on the way may
// end the connection for it.
func TestAResultIsNeverCutInsideACharacter(t *testing.T) {
	var short, garbled int32
	for _, before := range []string{"", "a", "ab"} {
		synctest.Test(t, func(t *testing.T) {
			relay := &askingRelay{calls: 1, allowed: 45 * time.Second}
			relay.began = time.Now()
			live(t, relay, wordyBackground{words: before + strings.Repeat("字", 2*megabyte)}, func() bool { return len(relay.seen("result")) > 0 }, func(a *Agent) {
				a.dial = (&slowLine{speed: 60 << 10}).dial(a.dial)
			})
			synctest.Wait()
			short += relay.dropped.Load()
			garbled += relay.garbled.Load()
		})
	}
	if short != 3 || garbled != 0 {
		t.Errorf("%d messages were cut short, %d of them inside a character", short, garbled)
	}
}

// The Relay sees a message once it is whole, and doubts a computer it has heard
// nothing from for 75 seconds. A word before a large result starts that anew.
func TestTheRelayHearsAWordBeforeALargeResult(t *testing.T) {
	for size, want := range map[int]int{100 << 10: 0, megabyte: 1} {
		synctest.Test(t, func(t *testing.T) {
			relay := &askingRelay{calls: 1, allowed: 45 * time.Second}
			relay.over(t, &slowLine{speed: 60 << 10}, size, false, func() bool { return len(relay.seen("result")) > 0 })
			words, result := relay.seen("ping"), relay.seen("result")[0]
			if len(words) != want {
				t.Fatalf("%d words before a result of %d bytes, want %d", len(words), size, want)
			}
			if want == 1 && result.after-words[0].after < 15*time.Second {
				t.Fatalf("the word came %s after the start, and the result %s", words[0].after, result.after)
			}
		})
	}
}

// A line that is dead is noticed as soon as before, and the next connection
// says how it ended and under what.
func TestALineThatDiesUnderAResultIsNoticed(t *testing.T) {
	inBothRhythms(t, func(t *testing.T, restless bool) {
		silence := usualRhythm.silence
		if restless {
			silence = closeRhythm.silence
		}
		for _, c := range []struct {
			size, freezes int
			reason        string
			within        time.Duration
		}{
			{12 * megabyte, megabyte, "write_stalled", writeStall}, // more than the buffer holds
			{2 * megabyte, megabyte, "no_answer", silence},         // all of it is in the buffer
		} {
			// The line dies after a second.
			line := &slowLine{speed: int64(c.freezes), freezes: int64(c.freezes), delay: 50 * time.Millisecond}
			relay := &askingRelay{calls: 1}
			var again arrival
			relay.over(t, line, c.size, restless, func() bool {
				for _, hello := range relay.seen("hello") {
					if hello.connection == 2 {
						again = hello
						return true
					}
				}
				return false
			})
			end, _ := again.message["device"].(map[string]any)["previousConnection"].(map[string]any)
			if end["reason"] != c.reason {
				t.Errorf("%d MB: the reason is %v, want %s", c.size/megabyte, end["reason"], c.reason)
			}
			// The end of the connection and the wait before the next take a little more.
			t.Logf("%d MB, %s: connected again %s after it died: %v", c.size/megabyte, c.reason, again.after-time.Second, end)
			if noticed := again.after - time.Second; noticed > c.within+4*time.Second {
				t.Errorf("%d MB: connected again %s after the line died, want about %s", c.size/megabyte, noticed, c.within)
			}
			if got := end["unfinishedKB"]; got != float64(c.size/1024) {
				t.Errorf("%d MB: unfinishedKB is %v", c.size/megabyte, got)
			}
			sent, _ := end["sentKB"].(float64)
			if received, _ := end["receivedKB"].(float64); int(sent) < c.freezes/1024 || int(sent) > (c.freezes+lineBuffer)/1024+64 || received > 10 {
				t.Errorf("%d MB: %v KB sent, %v KB received", c.size/megabyte, sent, received)
			}
		}
	})
}

// Something on the way may hold back the answers until a message is complete.
// The first large result waits a little for them, and the others do not.
func TestAnswersHeldBackDuringAMessageHoldNothingUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		relay := &askingRelay{calls: 4, allowed: 45 * time.Second, holdPongs: true}
		relay.over(t, &slowLine{speed: 10 * megabyte, delay: 50 * time.Millisecond}, 5*megabyte, false, func() bool {
			return len(relay.seen("result")) == 4 || time.Since(relay.began) > time.Minute
		})
		results := relay.seen("result")
		if len(results) != 4 || relay.connected != 1 {
			t.Fatalf("%d results on %d connections, want 4 on 1", len(results), relay.connected)
		}
		for n, result := range results {
			if result.size < 5*megabyte {
				t.Errorf("result %d: %.200s", n, result.message["error"])
			}
		}
		if took := results[3].after; took > 2*time.Second+writeStall/3+time.Second {
			t.Errorf("they took %s", took)
		}
	})
}

// Staying close to what has arrived costs a fast line nothing once its speed is
// known. Before that it may cost one round trip on this line, which starts
// at full speed; a real one starts slowly and needs it anyway.
func TestALargeResultOnAFastLineIsAsFastAsTheLine(t *testing.T) {
	for _, away := range []time.Duration{0, 25 * time.Millisecond, 100 * time.Millisecond, 300 * time.Millisecond} {
		synctest.Test(t, func(t *testing.T) {
			const speed = 12 * megabyte // 100 Mbit a second
			relay := &askingRelay{calls: 2, allowed: 45 * time.Second}
			relay.over(t, &slowLine{speed: speed, delay: away}, 6*megabyte, false, func() bool { return len(relay.seen("result")) == 2 })
			hello, results := relay.seen("hello")[0], relay.seen("result")
			const best = 6 * time.Second / 12
			first, second := results[0].after-hello.after-away, results[1].after-results[0].after
			t.Logf("%s away: %s, then %s", away, first, second)
			if first > best*105/100+2*away {
				t.Errorf("%s away: the first 6 MB took %s, and the line needs %s", away, first, best)
			}
			if second > best*105/100 {
				t.Errorf("%s away: the second 6 MB took %s, and the line needs %s", away, second, best)
			}
		})
	}
}
