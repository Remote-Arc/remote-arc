package browserrunner

import (
	"context"
	"fmt"
)

// setup prepares a page the task works in: the events the Runner follows,
// scope on every document request, the page scripts, and frame attachment.
func (s *session) setup(ctx context.Context) error {
	calls := s.setupCalls()
	// The isolated world watches sign-in forms (see watch_logins) and reports
	// through a binding that exists only in that world. A browser too old
	// for it still runs; sign-ins are then just not saved.
	_ = s.startupStep("setup.Runtime.addBinding", func() error {
		return s.conn.Call(ctx, "Runtime.addBinding", map[string]any{"name": loginBinding, "executionContextName": worldName}, nil)
	})
	for _, c := range calls {
		if e := s.startupStep("setup."+c.method, func() error { return s.conn.Call(ctx, c.method, c.params, nil) }); e != nil {
			return fmt.Errorf("browser_runner setup failed (%s): %w", c.method, e)
		}
	}
	// Downloads are not part of the delegated surface. In the user's own
	// Chrome this setting would reach their whole profile, so it is left as
	// the user has it there.
	if s.cp.Browser != browserYourChrome {
		_ = s.startupStep("setup.Page.setDownloadBehavior", func() error {
			return s.conn.Call(ctx, "Page.setDownloadBehavior", map[string]any{"behavior": "deny"}, nil)
		})
	}
	var tree struct {
		FrameTree struct {
			Frame struct {
				ID  string `json:"id"`
				URL string `json:"url"`
			} `json:"frame"`
		} `json:"frameTree"`
	}
	if e := s.startupStep("setup.Page.getFrameTree", func() error { return s.conn.Call(ctx, "Page.getFrameTree", nil, &tree) }); e != nil {
		return e
	}
	s.ev.Lock()
	s.mainFrame, s.href = tree.FrameTree.Frame.ID, tree.FrameTree.Frame.URL
	s.ev.Unlock()
	_ = s.startupStep("setup.install", func() error { _, err := s.evaluateMain(ctx, s.installScript()); return err })
	_ = s.startupStep("setup.watch_logins", func() error { _, err := s.helper(ctx, "watch_logins", nil, true); return err })
	return nil
}

// setupCall is one step of a page's setup.
type setupCall struct {
	method string
	params any
}

// setupCalls are the steps that make a page the task's before it runs: a
// window the page opens gets them too (window_follow.go).
func (s *session) setupCalls() []setupCall {
	return s.setupCallsFor(s.followsWindows())
}

// setupCallsFor is setupCalls for a page where sign-in windows do or do not
// open (installScriptFor).
func (s *session) setupCallsFor(windows bool) []setupCall {
	return []setupCall{
		{"Page.enable", nil},
		{"Runtime.enable", nil},
		{"Fetch.enable", map[string]any{"patterns": []map[string]any{{"urlPattern": "*", "resourceType": "Document", "requestStage": "Request"}}}},
		{"Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": installScriptFor(windows)}},
		{"Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": worldJS, "worldName": worldName}},
		{"DOM.enable", nil},
		// Request start and end events (never bodies) tell when the page has
		// finished what an action started, instead of waiting a fixed time.
		{"Network.enable", nil},
		// Cross-site iframes run in their own process; attach to them so
		// embedded forms can be read and filled.
		{"Target.setAutoAttach", map[string]any{"autoAttach": true, "waitForDebuggerOnStart": true, "flatten": true}},
	}
}
