package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"dv/internal/discord"
	"dv/internal/store"
)

type boardDiscordAPI interface {
	Guilds(context.Context) ([]discord.Choice, error)
	Channels(context.Context, string) ([]discord.Choice, error)
	Send(context.Context, string, string, string, string) error
}

func (s *Server) handleDiscordChoices(w http.ResponseWriter, r *http.Request) {
	if !s.drivesBoard() {
		writeErr(w, http.StatusForbidden, errNotDriver)
		return
	}
	var items []discord.Choice
	var err error
	if guild := r.PathValue("guild"); guild != "" {
		items, err = s.discord.Channels(r.Context(), guild)
	} else {
		items, err = s.discord.Guilds(r.Context())
	}
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleTicketDiscord(w http.ResponseWriter, r *http.Request) {
	if !s.drivesBoard() {
		writeErr(w, http.StatusForbidden, errNotDriver)
		return
	}
	var req struct {
		GuildID   string  `json:"guildId"`
		ChannelID *string `json:"channelId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil || req.ChannelID == nil {
		writeErr(w, http.StatusBadRequest, errors.New("Choose a Discord channel or turn broadcasts off"))
		return
	}
	id := r.PathValue("id")
	if _, err := s.board.Get(id); err != nil {
		writeErr(w, ticketStatus(err), err)
		return
	}
	var dest *store.DiscordChannel
	if *req.ChannelID != "" {
		channels, err := s.discord.Channels(r.Context(), req.GuildID)
		if err != nil {
			writeErr(w, http.StatusBadGateway, err)
			return
		}
		for _, ch := range channels {
			if ch.ID == *req.ChannelID {
				dest = &store.DiscordChannel{ID: ch.ID, Name: ch.Name, GuildID: req.GuildID}
				break
			}
		}
		if dest == nil {
			writeErr(w, http.StatusBadRequest, errors.New("Choose a channel where the bot can post"))
			return
		}
	}
	// Once a channel change is acknowledged, no in-flight request can post
	// to the old destination. Ticket transitions never wait on Discord HTTP.
	s.discordMu.Lock()
	t, err := s.board.Update(id, func(t *store.Ticket) error {
		if dest != nil && t.Discord != nil && dest.ID == t.Discord.ID {
			dest.Error = t.Discord.Error
		}
		t.Discord = dest
		return nil
	})
	s.discordMu.Unlock()
	if err != nil {
		writeErr(w, ticketStatus(err), err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) watchDiscord(ctx context.Context) {
	tick := time.NewTimer(2 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			tick.Reset(s.deliverDiscord(ctx))
		}
	}
}

func (s *Server) deliverDiscord(ctx context.Context) time.Duration {
	s.discordMu.Lock()
	defer s.discordMu.Unlock()
	job, ok, err := s.board.NextDiscord(time.Now())
	if err != nil || !ok {
		return 2 * time.Second
	}
	sendErr := s.discord.Send(ctx, job.Channel.GuildID, job.Channel.ID, job.Event.Nonce, job.Event.Text)
	if sendErr != nil && ctx.Err() != nil {
		return time.Second
	}
	var problem string
	var retry time.Time
	delay := 250 * time.Millisecond
	if sendErr != nil {
		problem = sendErr.Error()
		backoff := min(time.Minute*15, time.Second*5<<min(job.Event.Attempts, 8))
		var apiErr *discord.APIError
		if errors.As(sendErr, &apiErr) && apiErr.Status == 429 {
			delay = max(delay, apiErr.RetryAfter)
			backoff = max(backoff, delay)
		}
		retry = time.Now().Add(backoff)
	}
	if err := s.board.FinishDiscord(job, problem, retry); err != nil {
		return max(delay, 5*time.Second)
	}
	return delay
}
