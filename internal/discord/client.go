// Package discord sends board milestones with Discord's bot REST API.
package discord

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Client struct {
	token, guild, base string
	configErr          error
	http               *http.Client
}

func FromEnv() *Client {
	c := &Client{
		token: os.Getenv("DISCORD_TOKEN"),
		guild: os.Getenv("DISCORD_GUILD_ID"),
		base:  "https://discord.com/api/v10",
		http: &http.Client{
			Timeout:       8 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
	if path := os.Getenv("DV_DISCORD_ENV_FILE"); path != "" {
		f, err := os.Open(path)
		if err != nil {
			c.configErr = errors.New("DV could not open DV_DISCORD_ENV_FILE")
			return c
		}
		defer f.Close()
		scan := bufio.NewScanner(f)
		for scan.Scan() {
			key, val, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(scan.Text()), "export "), "=")
			if !ok {
				continue
			}
			val = strings.TrimSpace(val)
			if len(val) >= 2 && (val[0] == '\'' || val[0] == '"') && val[len(val)-1] == val[0] {
				val = val[1 : len(val)-1]
			}
			switch strings.TrimSpace(key) {
			case "DISCORD_TOKEN":
				if c.token == "" {
					c.token = val
				}
			case "DISCORD_GUILD_ID":
				if c.guild == "" {
					c.guild = val
				}
			}
		}
		if scan.Err() != nil {
			c.configErr = errors.New("DV could not read DV_DISCORD_ENV_FILE")
		}
	}
	return c
}

var snowflake = regexp.MustCompile(`^[1-9][0-9]{0,19}$`)

func (c *Client) Ready() error {
	if c.configErr != nil {
		return c.configErr
	}
	if c.token == "" {
		return errors.New("Set DISCORD_TOKEN or DV_DISCORD_ENV_FILE and restart the hub")
	}
	if c.guild != "" && !snowflake.MatchString(c.guild) {
		return errors.New("DISCORD_GUILD_ID must be a Discord server ID")
	}
	return nil
}

type APIError struct {
	Status     int
	RetryAfter time.Duration
}

func (e *APIError) Error() string {
	switch e.Status {
	case 401:
		return "Discord rejected the bot token"
	case 403:
		return "The Discord bot lacks permission for this server or channel"
	case 404:
		return "Discord could not find this server or channel"
	case 429:
		return "Discord is rate limiting requests"
	}
	return fmt.Sprintf("Discord returned HTTP %d", e.Status)
}

func (c *Client) request(ctx context.Context, method, path string, body, out any) error {
	if err := c.Ready(); err != nil {
		return err
	}
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, r)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "DiscordBot (https://github.com/Pranshu-Tripathi/dvp, 1.0)")
	req.Header.Set("Authorization", "Bot "+c.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return errors.New("DV could not reach Discord")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		e := &APIError{Status: resp.StatusCode}
		if e.Status == 429 {
			var data struct {
				Retry float64 `json:"retry_after"`
			}
			json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&data)
			header, _ := strconv.ParseFloat(resp.Header.Get("Retry-After"), 64)
			e.RetryAfter = time.Duration(max(data.Retry, header) * float64(time.Second))
		}
		return e
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(out)
}

type Choice struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category,omitempty"`
}

func (c *Client) Guilds(ctx context.Context) ([]Choice, error) {
	if c.guild != "" {
		if err := c.Ready(); err != nil {
			return nil, err
		}
		var g Choice
		err := c.request(ctx, "GET", "/guilds/"+c.guild, nil, &g)
		return []Choice{g}, err
	}
	all := []Choice{}
	path := "/users/@me/guilds?limit=200"
	for {
		var page []Choice
		if err := c.request(ctx, "GET", path, nil, &page); err != nil {
			return nil, err
		}
		all = append(all, page...)
		if len(page) < 200 {
			break
		}
		last := page[len(page)-1].ID
		if !snowflake.MatchString(last) {
			return nil, errors.New("Invalid Discord server ID")
		}
		path = "/users/@me/guilds?limit=200&after=" + last
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Name < all[j].Name })
	return all, nil
}

type overwrite struct {
	ID    string
	Type  int
	Allow uint64 `json:"allow,string"`
	Deny  uint64 `json:"deny,string"`
}
type channel struct {
	Choice
	ParentID   string `json:"parent_id"`
	Type       int
	Overwrites []overwrite `json:"permission_overwrites"`
}

func writable(base uint64, guild, user string, roles []string, ch channel) bool {
	if ch.Type != 0 && ch.Type != 5 {
		return false
	}
	if base&8 != 0 {
		return true
	}
	var allow, deny [3]uint64
	for _, o := range ch.Overwrites {
		var group int
		switch {
		case o.Type == 0 && o.ID == guild:
			group = 0
		case o.Type == 0 && slices.Contains(roles, o.ID):
			group = 1
		case o.Type == 1 && o.ID == user:
			group = 2
		default:
			continue
		}
		allow[group] |= o.Allow
		deny[group] |= o.Deny
	}
	for i := range allow {
		base = base&^deny[i] | allow[i]
	}
	const required = 1<<10 | 1<<11 // VIEW_CHANNEL and SEND_MESSAGES
	return base&required == required
}

func (c *Client) Channels(ctx context.Context, guild string) ([]Choice, error) {
	if !snowflake.MatchString(guild) || (c.guild != "" && c.guild != guild) {
		return nil, errors.New("Choose an available Discord server")
	}
	var user Choice
	if err := c.request(ctx, "GET", "/users/@me", nil, &user); err != nil {
		return nil, err
	}
	var member struct{ Roles []string }
	path := "/guilds/" + guild
	if err := c.request(ctx, "GET", path+"/members/"+user.ID, nil, &member); err != nil {
		return nil, err
	}
	var roles []struct {
		ID          string
		Permissions uint64 `json:"permissions,string"`
	}
	if err := c.request(ctx, "GET", path+"/roles", nil, &roles); err != nil {
		return nil, err
	}
	var base uint64
	for _, role := range roles {
		if role.ID == guild || slices.Contains(member.Roles, role.ID) {
			base |= role.Permissions
		}
	}
	var channels []channel
	if err := c.request(ctx, "GET", path+"/channels", nil, &channels); err != nil {
		return nil, err
	}
	categories := map[string]string{}
	for _, ch := range channels {
		if ch.Type == 4 {
			categories[ch.ID] = ch.Name
		}
	}
	list := []Choice{}
	for _, ch := range channels {
		if writable(base, guild, user.ID, member.Roles, ch) {
			ch.Category = categories[ch.ParentID]
			list = append(list, ch.Choice)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list, nil
}

func (c *Client) Send(ctx context.Context, guild, id, nonce, content string) error {
	if !snowflake.MatchString(id) || !snowflake.MatchString(guild) || (c.guild != "" && guild != c.guild) {
		return errors.New("Channel is outside the configured Discord server")
	}
	return c.request(ctx, "POST", "/channels/"+id+"/messages", map[string]any{"content": content, "nonce": nonce, "enforce_nonce": true, "flags": 4, "allowed_mentions": map[string]any{"parse": []string{}}}, nil)
}
