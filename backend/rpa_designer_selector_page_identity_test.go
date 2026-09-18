package backend

import "testing"

func TestRpaDesignerSelectorCachedInjectionRefreshesPageIdentity(t *testing.T) {
	for _, targetID := range []string{"root", "another-page"} {
		t.Run(targetID, func(t *testing.T) {
			session := rpaDesignerTargetSession{
				Target:    windowSyncTarget{Id: "root", Type: "page", Url: "https://example.test/signup", Title: "Sign up"},
				TargetURL: "https://example.test/signup", SelectorMode: "list-root", SelectorContext: `{"purpose":"form-controls"}`,
			}
			target := windowSyncTarget{Id: targetID, Type: "page", Url: "https://example.test/account_verifications", Title: "Enter code", WebSocketURL: "ws://unused"}
			session.SelectorTargets = map[string]rpaDesignerSelectorTargetScript{
				targetID: {TargetID: targetID, TargetType: "page", WebSocketURL: target.WebSocketURL,
					URL: "https://example.test/signup", SelectorSignature: rpaDesignerSelectorScriptSignature(&session)},
			}
			// A cache hit must update metadata without evaluating a new page script.
			if err := rpaDesignerSelectorInjectTarget(&session, target, "must not be evaluated"); err != nil {
				t.Fatal(err)
			}
			if session.SelectorTargets[targetID].URL != target.Url {
				t.Fatal("per-target page identity did not refresh")
			}
			if targetID == "root" {
				if session.Target.Url != target.Url || session.TargetURL != target.Url || session.Target.Title != target.Title {
					t.Fatal("cached injection retained the old root page identity")
				}
			} else if session.Target.Id != "root" || session.Target.Url != "https://example.test/signup" {
				t.Fatal("refreshing another target changed the session's root page")
			}
		})
	}
}
