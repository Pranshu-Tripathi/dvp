package discord

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestDiscordUsesBridgeConfig(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(file, []byte("export DISCORD_TOKEN='from-file'\nDISCORD_GUILD_ID=11\nUNRELATED=ignore\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DV_DISCORD_ENV_FILE", file)
	t.Setenv("DISCORD_TOKEN", "")
	t.Setenv("DISCORD_GUILD_ID", "")
	c := FromEnv()
	if c.Ready() != nil || c.token != "from-file" || c.guild != "11" {
		t.Fatal("missing env file config")
	}
	t.Setenv("DISCORD_TOKEN", "override")
	if FromEnv().token != "override" {
		t.Fatal("environment should override file")
	}
}

func TestDiscordListsOnlyWritableChannelsAndSendsWithNonce(t *testing.T) {
	var sends int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bot example" {
			t.Error("missing bot authentication")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/users/@me/guilds":
			w.Write([]byte(`[{"id":"100","name":"Guild"}]`))
		case "/users/@me":
			w.Write([]byte(`{"id":"101"}`))
		case "/guilds/100/members/101":
			w.Write([]byte(`{"roles":["105"]}`))
		case "/guilds/100/roles":
			w.Write([]byte(`[{"id":"100","permissions":"1024"},{"id":"105","permissions":"2048"}]`))
		case "/guilds/100/channels":
			w.Write([]byte(`[
			{"id":"201","name":"news","type":5,"parent_id":"209"},{"id":"209","name":"Projects","type":4},
			{"id":"202","name":"denied","type":0,"permission_overwrites":[{"id":"101","type":1,"deny":"2048","allow":"0"}]},
			{"id":"203","name":"voice","type":2},
			{"id":"204","name":"allowed","type":0,"permission_overwrites":[{"id":"100","type":0,"deny":"1024","allow":"0"},{"id":"105","type":0,"allow":"1024","deny":"0"}]}
		]`))
		case "/channels/201/messages":
			sends++
			var m struct {
				Content, Nonce string
				Enforce        bool                     `json:"enforce_nonce"`
				Mentions       struct{ Parse []string } `json:"allowed_mentions"`
			}
			if err := json.NewDecoder(r.Body).Decode(&m); err != nil || r.Method != "POST" || m.Content != "@everyone" || m.Nonce != "event" || !m.Enforce || m.Mentions.Parse == nil || len(m.Mentions.Parse) != 0 {
				t.Error("unexpected message payload", err)
			}
			if sends == 1 {
				w.WriteHeader(429)
				w.Write([]byte(`{"retry_after":9.5}`))
			}
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := &Client{token: "example", base: srv.URL, http: srv.Client()}
	ctx := context.Background()
	if list, err := c.Guilds(ctx); err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
	list, err := c.Channels(ctx, "100")
	if err != nil || !slices.Equal(list, []Choice{{ID: "204", Name: "allowed"}, {ID: "201", Name: "news", Category: "Projects"}}) {
		t.Fatal(list, err)
	}
	c.guild = "100"
	if _, err := c.Channels(ctx, "200"); err == nil {
		t.Fatal("listed foreign server")
	}
	if err := c.Send(ctx, "200", "201", "event", "@everyone"); err == nil {
		t.Fatal("posted outside the configured server")
	}
	err = c.Send(ctx, "100", "201", "event", "@everyone")
	var limit *APIError
	if !errors.As(err, &limit) || limit.RetryAfter != 9500*time.Millisecond {
		t.Fatal(err)
	}
	if err = c.Send(ctx, "100", "201", "event", "@everyone"); err != nil {
		t.Fatal(err)
	}
}
