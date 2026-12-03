package setup

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPortalPasswordEnrollment(t *testing.T) {
	const personal = "only-a-test-passphrase"
	old, err := Decode(payload())
	if err != nil || old.PortalPassword != "" {
		t.Fatal("legacy settings must remain readable")
	}
	for _, tc := range []struct {
		name, password string
		accepted       bool
	}{
		{"missing", "", false}, {"public default", DefaultPortalPassword, false},
		{"too short", "12345678901", false}, {"too long", strings.Repeat("a", 64), false},
		{"control", "twelve-letters\n", false}, {"non ASCII", "not-ascii-été-123", false},
		{"personal", personal, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := good()
			s.PortalPassword = tc.password
			body, err := json.Marshal(s)
			if err != nil {
				t.Fatal(err)
			}
			rtc := make([]byte, PendingSize)
			calls := 0
			portal := Portal{Token: "token", Page: Page, RequirePortalPassword: true, Save: func(b []byte) error { calls++; return Stage(rtc, b) }}
			reply, accepted := exchange(t, portal, post(string(body)))
			wantCode := "HTTP/1.1 422 "
			if tc.accepted {
				wantCode = "HTTP/1.1 202 "
			}
			if accepted != tc.accepted || !strings.HasPrefix(reply, wantCode) || (tc.password != "" && strings.Contains(reply, tc.password)) {
				t.Fatal("wrong admission or secret echoed")
			}
			pending, err := Take(rtc, true)
			if err != nil {
				t.Fatal(err)
			}
			if !tc.accepted {
				if calls != 0 || pending != nil {
					t.Fatal("rejected password reached the save path")
				}
				return
			}
			s, err = Decode(pending)
			if calls != 1 || err != nil || s.PortalPassword != personal {
				t.Fatal("password did not survive reboot handoff")
			}
		})
	}
}
