package calls

import (
	"fmt"
	"html"
	"sync"
	"time"

	"istkharmusic/internal/config"
	"istkharmusic/internal/db"
	"istkharmusic/internal/utils"

	td "github.com/AshokShau/gotdbot"
)

// MainBot holds the primary bot client so clone bots always route logs safely.
var MainBot *td.Client

type cachedTitle struct {
	title     string
	expiresAt time.Time
}

var (
	titleCacheMu sync.RWMutex
	titleCache   = make(map[int64]cachedTitle)
)

func istNow() string {
	loc := time.FixedZone("IST", 5*3600+30*60)
	return time.Now().In(loc).Format("02 Jan 2006 • 15:04")
}

func chatTitle(client *td.Client, chatID int64) string {
	titleCacheMu.RLock()
	if item, ok := titleCache[chatID]; ok && time.Now().Before(item.expiresAt) {
		titleCacheMu.RUnlock()
		return item.title
	}
	titleCacheMu.RUnlock()

	title := "Unknown Group"
	if ch, err := client.GetChat(chatID); err == nil && ch != nil && ch.Title != "" {
		title = html.EscapeString(ch.Title)
	}

	titleCacheMu.Lock()
	if len(titleCache) > 2000 {
		titleCache = make(map[int64]cachedTitle)
	}
	titleCache[chatID] = cachedTitle{title: title, expiresAt: time.Now().Add(1 * time.Hour)}
	titleCacheMu.Unlock()

	return title
}

func resolveLogSender(client *td.Client) (*td.Client, string) {
	sender := MainBot
	if sender == nil {
		sender = client
	}
	botLabel := ""
	if client != nil && MainBot != nil && client != MainBot {
		if me := client.Me(); me != nil && me.Usernames != nil && me.Usernames.EditableUsername != "" {
			botLabel = fmt.Sprintf("🤖 <b>CLONE BOT:</b> @%s\n", html.EscapeString(me.Usernames.EditableUsername))
		}
	}
	return sender, botLabel
}

func sendLogger(client *td.Client, chatID int64, song *utils.PlayerCache) {
	if chatID == 0 || song == nil || config.LoggerId == 0 || chatID == config.LoggerId {
		if logger != nil && config.LoggerId != 0 && song == nil {
			logger.Warn("play log skipped: no playing track in cache", "chat_id", chatID)
		}
		return
	}
	if !db.Instance.GetLoggerStatus() {
		if logger != nil {
			logger.Warn("play log skipped: logger is disabled in DB, send /logger on as owner")
		}
		return
	}

	sender, botLabel := resolveLogSender(client)
	title := html.EscapeString(song.Name)
	if song.URL != "" {
		title = fmt.Sprintf("<a href='%s'>%s</a>", html.EscapeString(song.URL), title)
	}

	text := fmt.Sprintf(
		"🎧 <b>%s • #PLAYBACK_STARTED</b>\n\n"+
			"<blockquote>%s🎵 <b>%s:</b> %s\n"+
			"⏱ <b>%s:</b> %s\n"+
			"📡 <b>%s:</b> %s\n"+
			"👥 <b>%s:</b> %s (<code>%d</code>)\n"+
			"👤 <b>%s:</b> %s\n"+
			"🗓 <b>%s:</b> %s</blockquote>",
		utils.SC("playback started"),
		botLabel,
		utils.SC("track"), title,
		utils.SC("duration"), utils.SecToMin(song.Duration),
		utils.SC("source"), html.EscapeString(song.Platform),
		utils.SC("group"), chatTitle(client, chatID), chatID,
		utils.SC("requested by"), html.EscapeString(song.User),
		utils.SC("time"), istNow(),
	)

	_, err := sender.SendMessage(config.LoggerId, text, &td.SendMessageOpts{
		DisableWebPagePreview: true,
		ParseMode:             "HTML",
	})
	if err != nil {
		logger.Warn("Failed to send playback start log", "error", err)
	}
}

// SendQueueLog logs #PLAYBACK_QUEUED when a song is added to queue.
func SendQueueLog(client *td.Client, chatID int64, song *utils.PlayerCache) {
	if chatID == 0 || song == nil || config.LoggerId == 0 || chatID == config.LoggerId {
		return
	}
	if !db.Instance.GetLoggerStatus() {
		return
	}

	sender, botLabel := resolveLogSender(client)
	title := html.EscapeString(song.Name)
	if song.URL != "" {
		title = fmt.Sprintf("<a href='%s'>%s</a>", html.EscapeString(song.URL), title)
	}

	text := fmt.Sprintf(
		"📥 <b>%s • #PLAYBACK_QUEUED</b>\n\n"+
			"<blockquote>%s🎵 <b>%s:</b> %s\n"+
			"👥 <b>%s:</b> %s (<code>%d</code>)\n"+
			"👤 <b>%s:</b> %s</blockquote>",
		utils.SC("playback queued"),
		botLabel,
		utils.SC("track"), title,
		utils.SC("group"), chatTitle(client, chatID), chatID,
		utils.SC("requested by"), html.EscapeString(song.User),
	)

	_, err := sender.SendMessage(config.LoggerId, text, &td.SendMessageOpts{
		DisableWebPagePreview: true,
		ParseMode:             "HTML",
	})
	if err != nil {
		logger.Warn("Failed to send queue log", "error", err)
	}
}

// OnVcParticipant is called when a user joins/leaves a voice chat the assistant is in.
var OnVcParticipant func(chatID, userID int64, joined bool)
