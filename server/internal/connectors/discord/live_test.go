//go:build live

package discord_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"area/server/internal/connectors/discord"
	"area/server/internal/node"
	"area/server/internal/outbound"
	"area/server/internal/secret"
)

// TestSendMessageLive posts a message in a real test channel, with the real
// bot. It is built only with the live tag, never in the CI, and needs these
// variables:
//
//	DISCORD_BOT_TOKEN     token of the bot
//	DISCORD_TEST_GUILD    id of the server where the bot was added
//	DISCORD_TEST_CHANNEL  id of a channel of that server
//
// From server/: go test -tags live -run Live -v ./internal/connectors/discord/
func TestSendMessageLive(t *testing.T) {
	token, guild, channel := os.Getenv("DISCORD_BOT_TOKEN"), os.Getenv("DISCORD_TEST_GUILD"), os.Getenv("DISCORD_TEST_CHANNEL")
	if token == "" || guild == "" || channel == "" {
		t.Fatal("set DISCORD_BOT_TOKEN, DISCORD_TEST_GUILD and DISCORD_TEST_CHANNEL to post in a real channel")
	}
	reg, err := node.NewRegistry(discord.NewService(discord.APIURL))
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	client := discord.BotClient(outbound.New(outbound.Timeouts{
		Connect: 5 * time.Second, Header: 10 * time.Second, Total: 15 * time.Second,
	}), discord.APIURL, secret.New(token))
	text := "discord.send_message test, " + time.Now().UTC().Format(time.RFC3339)

	out, err := reg.Execute(context.Background(), "discord.send_message",
		map[string]any{"channel": channel, "text": text}, node.Call{HTTP: client, Account: guild})

	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	url, _ := out["message_url"].(string)
	if !strings.HasPrefix(url, "https://discord.com/channels/"+guild+"/"+channel+"/") {
		t.Fatalf("message_url = %q", url)
	}
	t.Logf("posted: %s", url)
}
