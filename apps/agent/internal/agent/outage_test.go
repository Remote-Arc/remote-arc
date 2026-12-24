package agent

import (
	"testing"
	"testing/synctest"
	"time"
)

// A network that is gone for 40 seconds and comes back must cost nothing: the
// end of a connection stops the commands it asked for, and their results are
// lost. The Agent sees a longer silence than the outage. The last answer can be
// one ping old when the network goes, and the systems at both ends send again
// what was lost only a while after it is back, ten seconds here. On a real
// network a limit of 60 seconds gave up in three of four such outages, 75 in
// none. The network goes at every second between two pings.
func TestAnOutageThatPassesKeepsTheConnection(t *testing.T) {
	const outage = (40 + 10) * time.Second
	for goes := time.Minute; goes < time.Minute+usualRhythm.ping; goes += time.Second {
		t.Run(goes.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				path := &dyingPath{onlyPings: true, works: func(int) time.Duration { return 24 * time.Hour }}
				path.late = func(age time.Duration) time.Duration {
					if age < goes {
						return 0
					}
					return max(0, goes+outage-age)
				}
				began := time.Now()
				live(t, path, fakeBackground{}, func() bool {
					return len(path.connections()) > 1 || time.Since(began) > 5*time.Minute
				})
				if seen := path.connections(); len(seen) != 1 {
					t.Errorf("the connection was given up after %s", seen[1].began.Sub(seen[0].began))
				}
			})
		})
	}
}
