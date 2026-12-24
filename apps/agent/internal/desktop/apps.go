package desktop

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// The installed apps that open starts and quit looks up by name (launch.go):
// read from the platform, kept for a while, and matched to the name a person
// says.

// exactApp is the installed app named target, by its name or a translation.
func exactApp(apps []App, target string) *App {
	want := appKey(target)
	for i, app := range apps {
		for _, name := range append([]string{app.Name}, app.Aliases...) {
			if appKey(name) == want {
				return &apps[i]
			}
		}
	}
	return nil
}

// matchApp finds the installed app a person means: the same name, then a
// name that starts with it, then one that contains it, then one it holds as
// whole words, the shortest first.
// It returns nil and up to five close names when none matches.
func matchApp(apps []App, target string) (*App, []string) {
	want := appKey(target)
	best, bestRank := -1, 4
	for i, app := range apps {
		for _, name := range append([]string{app.Name}, app.Aliases...) {
			key, rank := appKey(name), 4
			switch {
			case key == want:
				rank = 0
			case len(want) < 3: // one letter names nothing
			case strings.HasPrefix(key, want):
				rank = 1
			case strings.Contains(key, want):
				rank = 2
			case len(key) > 3 && strings.Contains(" "+want+" ", " "+key+" "):
				rank = 3 // a sentence holding the name as words: "open microsoft word"
			}
			if rank < bestRank || (rank == bestRank && rank < 4 && len(app.Name) < len(apps[best].Name)) {
				best, bestRank = i, rank
			}
		}
	}
	if best >= 0 {
		return &apps[best], nil
	}
	return nil, closeNames(apps, want)
}

// closeNames are installed app names sharing the most leading letters with want.
func closeNames(apps []App, want string) []string {
	type scored struct {
		name  string
		score int
	}
	list := []scored{}
	for _, app := range apps {
		key, n := appKey(app.Name), 0
		for n < len(key) && n < len(want) && key[n] == want[n] {
			n++
		}
		if n > 0 {
			list = append(list, scored{app.Name, n})
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].score > list[j].score })
	names := []string{}
	for _, s := range list {
		if len(names) == 5 {
			break
		}
		names = append(names, s.name)
	}
	return names
}

// appCache keeps the installed apps, which can take a few seconds to list
// (Windows asks PowerShell). It is read once the AI starts using the
// desktop, and a list older than two minutes is used while a fresh one is
// read, so an app installed since shows up on the next open.
type appCache struct {
	mu         sync.Mutex
	list       []App
	read       time.Time
	refreshing bool
}

// installedApps is the platform's list from the cache.
func (m *Manager) installedApps(ctx context.Context, l appLauncher) ([]App, error) {
	c := &m.apps
	// While another read is under way, wait for it; if it fails, or takes more
	// than 20 seconds, read the list here.
	for i := 0; ; i++ {
		list, read := c.look()
		if list != nil {
			if m.now().Sub(read) >= 2*time.Minute && c.claim(read) {
				go m.loadApps(l)
			}
			return list, nil
		}
		if c.claim(read) || i >= 400 {
			break
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err := m.loadApps(l); err != nil {
		return nil, fmt.Errorf("could not list the installed apps: %v", err)
	}
	list, _ := c.look()
	return list, nil
}

// warmApps starts reading the installed apps if they have not been read.
func (m *Manager) warmApps() {
	l, ok := m.p.(appLauncher)
	if !ok {
		return
	}
	if list, read := m.apps.look(); list == nil && m.apps.claim(read) {
		go m.loadApps(l)
	}
}

// look returns the list and when it was read; both are zero before the first
// read has ended.
func (c *appCache) look() ([]App, time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.list, c.read
}

// claim marks a read as under way for a caller that saw the list as it was read
// at seen. It refuses while another read is under way, and when one has ended
// since the caller looked: the list is then new, and need not be read again.
func (c *appCache) claim(seen time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.refreshing || !c.read.Equal(seen) {
		return false
	}
	c.refreshing = true
	return true
}

// loadApps reads the list for a claim.
func (m *Manager) loadApps(l appLauncher) error {
	apps, err := l.InstalledApps()
	m.apps.mu.Lock()
	defer m.apps.mu.Unlock()
	m.apps.refreshing = false
	if err != nil {
		return err
	}
	m.apps.list, m.apps.read = apps, m.now()
	return nil
}
