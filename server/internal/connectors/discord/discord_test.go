package discord_test

import (
	"net/url"
	"strconv"
	"testing"

	"area/server/internal/connectors/discord"
)

// The permissions written in the consent page are the three bits of
// ADR 0019, and the install is on a server.
func TestAuthorizeURLAsksForThePermissionsOfTheBot(t *testing.T) {
	const (
		viewChannels       = 1 << 10
		sendMessages       = 1 << 11
		readMessageHistory = 1 << 16
	)
	address, err := url.Parse(discord.AuthorizeURL)
	if err != nil {
		t.Fatal(err)
	}
	query := address.Query()

	if want := strconv.Itoa(viewChannels | sendMessages | readMessageHistory); query.Get("permissions") != want {
		t.Fatalf("permissions = %q, want %s (View Channels, Send Messages, Read Message History)", query.Get("permissions"), want)
	}
	if query.Get("integration_type") != "0" {
		t.Fatalf("integration_type = %q, want 0: an install on a server", query.Get("integration_type"))
	}
}

// A Discord id is 17 to 20 digits, without a leading zero; anything else,
// such as a path written in its place, is refused.
func TestIsID(t *testing.T) {
	tests := map[string]bool{
		"1572660253781262407":   true,  // a real server, 19 digits
		"10000000000000000":     true,  // 17 digits
		"18446744073709551615":  true,  // 20 digits, the largest uint64
		"1000000000000000":      false, // 16 digits
		"100000000000000000000": false, // 21 digits
		"0572660253781262407":   false, // a leading zero
		"":                      false,
		"../../users/@me":       false,
		"1572660253781262407 ":  false,
		"-1572660253781262407":  false,
	}
	for id, want := range tests {
		if got := discord.IsID(id); got != want {
			t.Errorf("IsID(%q) = %v, want %v", id, got, want)
		}
	}
}
