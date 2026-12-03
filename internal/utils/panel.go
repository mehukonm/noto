package utils

import (
	"fmt"
	"html"
	"strings"
	"sync"

	"istkharmusic/internal/config"

	"github.com/AshokShau/gotdbot"
)

func URLButton(text, link string) gotdbot.InlineKeyboardButton {
	return url(text, link, gotdbot.ButtonStylePrimary{})
}

func CBButton(text, data string, style gotdbot.ButtonStyle) gotdbot.InlineKeyboardButton {
	return cb(text, data, style)
}

func ProgressBar(played, total int32) string {
	const slots = 11
	pos := 0
	if total > 0 && played > 0 {
		pos = int(int64(played) * slots / int64(total))
	}
	if pos < 0 {
		pos = 0
	}
	if pos > slots-1 {
		pos = slots - 1
	}
	var b strings.Builder
	for i := 0; i < slots; i++ {
		if i == pos {
			b.WriteString("●")
		} else {
			b.WriteString("─")
		}
	}
	return fmt.Sprintf("%s %s %s", SecToMin(played), b.String(), SecToMin(total))
}

var (
	thumbMu   sync.Mutex
	thumbURLs = make(map[string]string)
)

func SetThumbURL(trackID, link string) {
	thumbMu.Lock()
	defer thumbMu.Unlock()
	if len(thumbURLs) > 500 {
		thumbURLs = make(map[string]string)
	}
	thumbURLs[trackID] = link
}

func ThumbURL(trackID string) string {
	thumbMu.Lock()
	defer thumbMu.Unlock()
	return thumbURLs[trackID]
}

var morePanel sync.Map

func SetMorePanel(chatID int64, on bool) {
	if on {
		morePanel.Store(chatID, true)
		return
	}
	morePanel.Delete(chatID)
}

func IsMorePanel(chatID int64) bool {
	_, ok := morePanel.Load(chatID)
	return ok
}

func PanelButtonsFor(chatID int64, played, total int32, autoplay bool) *gotdbot.ReplyMarkupInlineKeyboard {
	if IsMorePanel(chatID) {
		return MorePanelButtons(played, total, autoplay)
	}
	return PanelButtons("play", played, total, autoplay)
}

func PanelButtons(_ string, played, total int32, _ bool) *gotdbot.ReplyMarkupInlineKeyboard {
	return &gotdbot.ReplyMarkupInlineKeyboard{
		Rows: [][]gotdbot.InlineKeyboardButton{
			{cb(ProgressBar(played, total), "play_progress", gotdbot.ButtonStyleSuccess{})},
			{
				cb("▷", "play_resume", nil),
				cb("II", "play_pause", nil),
				cb("↻", "play_replay", nil),
				cb("‣‣I", "play_skip", gotdbot.ButtonStylePrimary{}),
				cb("▢", "play_stop", nil),
			},
			{
				cb("-15ˢ", "play_seek_back", gotdbot.ButtonStylePrimary{}),
				cb(SC("more"), "play_more", gotdbot.ButtonStylePrimary{}),
				cb("15ˢ+", "play_seek_fwd", nil),
			},
			{cb(SC("close"), "vcplay_close", gotdbot.ButtonStylePrimary{})},
		},
	}
}

func MorePanelButtons(played, total int32, autoplay bool) *gotdbot.ReplyMarkupInlineKeyboard {
	apText := "♫ " + SC("autoplay: off") + " ❌"
	if autoplay {
		apText = "♫ " + SC("autoplay: on") + " ✅"
	}

	return &gotdbot.ReplyMarkupInlineKeyboard{
		Rows: [][]gotdbot.InlineKeyboardButton{
			{cb(ProgressBar(played, total), "play_progress", gotdbot.ButtonStyleSuccess{})},
			{
				cb("🔇", "play_mute", gotdbot.ButtonStylePrimary{}),
				cb("🔊", "play_unmute", gotdbot.ButtonStylePrimary{}),
				cb("➕", "play_add_to_list", gotdbot.ButtonStylePrimary{}),
			},
			{
				cb(apText, "play_autoplay", nil),
				cb("🖼 "+SC("thumbnail: on")+" ✅", "play_progress", nil),
			},
			{
				url(SC("clone"), "https://t.me/clone_MUSICrobot", nil),
				cb(SC("back")+" ⟲", "play_back", nil),
			},
		},
	}
}

func shorten(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func formatDurationWords(sec int32) string {
	if sec <= 0 {
		return "0s"
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	if h > 0 {
		return fmt.Sprintf("%dh %dm %ds", h, m, s)
	}
	if m > 0 {
		return fmt.Sprintf("%dm %ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}

func formatRequester(user string) string {
	u := strings.TrimSpace(user)
	if u == "" || strings.EqualFold(u, AutoPlay) || strings.EqualFold(u, "autoplay") {
		return "Autoplay"
	}
	if strings.Contains(u, "<a ") && strings.Contains(u, "</a>") {
		return u
	}
	return html.EscapeString(u)
}

func NowPlayingHTML(song *PlayerCache, status, extra string) string {
	return NowPlayingHTMLWithThumb(song, status, extra, "")
}

func NowPlayingHTMLWithThumb(song *PlayerCache, status, extra, customThumb string) string {
	title := html.EscapeString(shorten(song.Name, 36))
	if song.URL != "" {
		title = fmt.Sprintf("<a href='%s'>%s</a>", html.EscapeString(song.URL), title)
	}

	streamType := "🎵 " + SC("audio")
	if song.IsVideo {
		streamType = "🎬 " + SC("video")
	}

	header := status
	if strings.TrimSpace(header) == "" {
		header = SC("playback activated. | enjoy the music |")
	}

	imgURL := strings.TrimSpace(customThumb)
	if imgURL == "" {
		if u := ThumbURL(song.TrackID); u != "" {
			imgURL = u
		} else {
			imgURL = config.ImgOr("", config.PlayImg)
		}
	}

	var b strings.Builder
	if imgURL != "" {
		fmt.Fprintf(&b, `<img src="%s"/>`, html.EscapeString(imgURL))
	}
	fmt.Fprintf(&b, "<blockquote><b>%s</b></blockquote>\n\n", header)
	b.WriteString("<blockquote expandable>")
	fmt.Fprintf(&b, "▫️ <b>%s</b> : %s<br>", SC("melody"), title)
	fmt.Fprintf(&b, "▫️ <b>%s</b> : %s<br>", SC("length"), formatDurationWords(song.Duration))
	fmt.Fprintf(&b, "▫️ <b>%s</b> : %s<br>", SC("stream type"), streamType)
	fmt.Fprintf(&b, "▫️ <b>%s</b> : %s", SC("requested by"), formatRequester(song.User))
	if extra != "" {
		fmt.Fprintf(&b, "<br>✨ %s", html.EscapeString(extra))
	}
	b.WriteString("</blockquote>")
	return b.String()
}
