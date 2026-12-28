package config_test

import (
	"net/netip"
	"slices"
	"strings"
	"testing"

	"area/server/internal/config"
)

func TestLoadAPIReadsTheTrustedProxies(t *testing.T) {
	for _, tt := range []struct {
		name, value string
		want        []netip.Prefix
	}{
		{"unset", "", nil},
		{"one network", "172.16.0.0/12", []netip.Prefix{netip.MustParsePrefix("172.16.0.0/12")}},
		{"several networks", "10.0.0.0/8, fd00::/8", []netip.Prefix{
			netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("fd00::/8"),
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := config.LoadAPI(env(withConnectorsClient(map[string]string{"TRUSTED_PROXIES": tt.value})))

			if err != nil || !slices.Equal(got.TrustedProxies, tt.want) {
				t.Fatalf("LoadAPI().TrustedProxies = %v, %v, want %v", got.TrustedProxies, err, tt.want)
			}
		})
	}
}

func TestLoadAPIRefusesInvalidTrustedProxies(t *testing.T) {
	for _, value := range []string{"nginx", "172.16.0.0", "172.16.0.0/33", "10.0.0.0/8,", "10.0.0.0/8 192.168.0.0/16"} {
		t.Run(value, func(t *testing.T) {
			_, err := config.LoadAPI(env(withConnectorsClient(map[string]string{"TRUSTED_PROXIES": value})))

			if err == nil || !strings.Contains(err.Error(), "TRUSTED_PROXIES") {
				t.Fatalf("LoadAPI() error = %v, want it to mention TRUSTED_PROXIES", err)
			}
		})
	}
}
