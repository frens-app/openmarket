package main

import (
	"strings"
	"testing"
)

func TestFacebookProxySelection(t *testing.T) {
	const standard = "http://user:private@standard.invalid:823"
	const premium = "https://user:private@premium.invalid:823"
	const broken = "http://user:private%xx@broken.invalid:823"
	for _, tc := range []struct {
		name, base, preferred, route, wantURL, invalidEnv string
	}{
		{"premium wins", standard, premium, "dataimpulse_premium", premium, ""},
		{"premium only", "", premium, "dataimpulse_premium", premium, ""},
		{"unused base", broken, premium, "dataimpulse_premium", premium, ""},
		{"rollback", standard, "", "default_proxy", standard, ""},
		{"no proxy configured", "", "", "direct", "", ""},
		{"invalid premium fails closed", standard, broken, "", "", premiumProxyEnv},
		{"invalid base fails closed", broken, "", "", "", "FACEBOOK_PROXY_URL"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("FACEBOOK_PROXY_URL", tc.base)
			t.Setenv(premiumProxyEnv, tc.preferred)
			proxy, route, err := facebookProxy()
			if tc.invalidEnv != "" {
				if err == nil || !strings.Contains(err.Error(), tc.invalidEnv) || strings.Contains(err.Error(), "private") || proxy != nil || route != "" {
					t.Fatal("expected redacted configuration error without a fallback")
				}
				return
			}
			if err != nil || route != tc.route || (proxy == nil) != (tc.wantURL == "") || proxy != nil && proxy.String() != tc.wantURL {
				t.Fatal("wrong proxy selection")
			}
		})
	}
}
