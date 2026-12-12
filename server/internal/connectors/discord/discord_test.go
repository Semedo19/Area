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
