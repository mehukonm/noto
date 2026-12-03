package calls

import (
	"context"
	"istkharmusic/internal/cache"
	"istkharmusic/internal/config"
	"istkharmusic/internal/downloader"
	"istkharmusic/internal/utils"
	"math/rand"
	"slices"
	"strings"
	"time"

	td "github.com/AshokShau/gotdbot"
)

var badAutoplayKeywords = []string{
	"jukebox", "mashup", "nonstop", "non-stop", "non stop", "medley",
	"slowed", "reverb", "lofi", "lo-fi", "8d audio", "bass boosted",
	"status", "whatsapp status", "ringtone", "shorts", "#shorts",
	"reaction", "review", "interview", "podcast", "trailer", "teaser",
	"making of", "behind the scenes", "episode", "full movie", "full album",
	"karaoke", "instrumental only", "sped up", "nightcore", "chipmunk",
}

func isQualityTrack(track utils.GetUrlTrack) bool {
	// Skip shorts/ringtones (< 60s) and long compilations/jukeboxes (> 10 mins)
	if track.Duration > 0 && (track.Duration < 60 || track.Duration > 600) {
		return false
	}

	titleLower := strings.ToLower(track.Title)
	for _, kw := range badAutoplayKeywords {
		if strings.Contains(titleLower, kw) {
			return false
		}
	}
	return true
}

func (c *TelegramCalls) handleAutoplay(bot *td.Client, chatID int64, lastTrack string, quiet bool) error {
	history := cache.ChatCache.GetAutoplayHistory(chatID)
	if len(history) >= int(config.AutoPlayLimit) {
		cache.ChatCache.ClearAutoplayHistory(chatID)
		return c.handleNoSong(bot, chatID, quiet)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tracks, err := downloader.GetRecommendations(ctx, lastTrack, int(config.AutoPlayLimit)+10)
	if err != nil {
		_, _ = bot.SendMessage(chatID, "Unable to load recommended tracks. Try /play to add another song.", nil)
		return c.handleNoSong(bot, chatID, true)
	}
	if len(tracks) == 0 {
		return c.handleNoSong(bot, chatID, quiet)
	}

	var qualityCandidates []utils.GetUrlTrack
	var fallbackCandidates []utils.GetUrlTrack

	for _, track := range tracks {
		if track.Id == "" || track.Title == "" ||
			track.Id == lastTrack || track.Url == lastTrack ||
			slices.Contains(history, track.Id) || slices.Contains(history, track.Url) ||
			(config.SongDurationLimit > 0 && track.Duration > config.SongDurationLimit) {
			continue
		}

		fallbackCandidates = append(fallbackCandidates, track)
		if isQualityTrack(track) {
			qualityCandidates = append(qualityCandidates, track)
		}
	}

	candidates := qualityCandidates
	if len(candidates) == 0 {
		candidates = fallbackCandidates
	}
	if len(candidates) == 0 {
		return c.handleNoSong(bot, chatID, quiet)
	}

	// Pick randomly only from the top 4 most relevant tracks instead of shuffling the whole list
	topN := min(4, len(candidates))
	nextTrack := candidates[rand.Intn(topN)]

	trackKey := nextTrack.Url
	if trackKey == "" {
		trackKey = nextTrack.Id
	}
	cache.ChatCache.AddAutoplayHistory(chatID, lastTrack, trackKey)
	platform := nextTrack.Platform
	if platform == "" {
		platform = utils.YouTube
	}

	saveCache := &utils.PlayerCache{
		URL:       nextTrack.Url,
		Name:      nextTrack.Title,
		User:      utils.AutoPlay,
		Thumbnail: nextTrack.Thumbnail,
		TrackID:   nextTrack.Id,
		Duration:  nextTrack.Duration,
		Channel:   nextTrack.Channel,
		Views:     nextTrack.Views,
		Platform:  platform,
		Silent:    quiet,
	}

	cache.ChatCache.AddSong(chatID, saveCache)
	return c.playTrack(bot, chatID, saveCache)
}
