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
	const slots = 7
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
	rem := total - played
	if rem < 0 {
		rem = 0
	}
	return fmt.Sprintf("%s %s -%s", SecToMin(played), b.String(), SecToMin(rem))
}

var (
	thumbMu   sync.Mutex
	thumbURLs = make(map[string]string)
)

// SetThumbURL remembers the generated card url of a track.
func SetThumbURL(trackID, link string) {
	thumbMu.Lock()
	defer thumbMu.Unlock()
	if len(thumbURLs) > 500 {
		thumbURLs = make(map[string]string)
	}
	thumbURLs[trackID] = link
}

// ThumbURL returns the generated card url of a track ("" if none).
func ThumbURL(trackID string) string {
	thumbMu.Lock()
	defer thumbMu.Unlock()
	return thumbURLs[trackID]
}

// morePanel remembers which chats currently show the "More" panel on the
// now-playing card, so the live progress refresher does not flip it back.
var morePanel sync.Map

// SetMorePanel opens (true) or closes (false) the "More" panel for a chat.
func SetMorePanel(chatID int64, on bool) {
	if on {
		morePanel.Store(chatID, true)
		return
	}
	morePanel.Delete(chatID)
}

// IsMorePanel reports whether the "More" panel is open for a chat.
func IsMorePanel(chatID int64) bool {
	_, ok := morePanel.Load(chatID)
	return ok
}

// PanelButtonsFor returns the main or the "More" keyboard depending on the chat state.
func PanelButtonsFor(chatID int64, played, total int32, autoplay bool) *gotdbot.ReplyMarkupInlineKeyboard {
	if IsMorePanel(chatID) {
		return MorePanelButtons(played, total, autoplay)
	}
	return PanelButtons("play", played, total, autoplay)
}

// PanelButtons is the main now-playing keyboard: progress bar, controls, seek + More,
// then Autoplay and Playlist right below More, and Close.
func PanelButtons(_ string, played, total int32, autoplay bool) *gotdbot.ReplyMarkupInlineKeyboard {
	apText := "♫ Autoplay: OFF ❌"
	apStyle := gotdbot.ButtonStyle(gotdbot.ButtonStyleDanger{})
	if autoplay {
		apText = "♫ Autoplay: ON ✅"
		apStyle = gotdbot.ButtonStyleSuccess{}
	}

	return &gotdbot.ReplyMarkupInlineKeyboard{
		Rows: [][]gotdbot.InlineKeyboardButton{
			{cb(ProgressBar(played, total), "play_progress", gotdbot.ButtonStylePrimary{})},
			{
				cb("▷", "play_resume", gotdbot.ButtonStylePrimary{}),
				cb("II", "play_pause", gotdbot.ButtonStylePrimary{}),
				cb("↻", "play_replay", gotdbot.ButtonStylePrimary{}),
				cb("‣‣I", "play_skip", gotdbot.ButtonStylePrimary{}),
				cb("▢", "play_stop", gotdbot.ButtonStyleDanger{}),
			},
			{
				cb("-15ˢ", "play_seek_back", gotdbot.ButtonStylePrimary{}),
				cb("More", "play_more", gotdbot.ButtonStyleSuccess{}),
				cb("15ˢ+", "play_seek_fwd", gotdbot.ButtonStylePrimary{}),
			},
			{cb(apText, "play_autoplay", apStyle)},
			{cb("➕ Playlist", "play_add_to_list", gotdbot.ButtonStylePrimary{})},
			{CloseBtn},
		},
	}
}

// MorePanelButtons is the "More" keyboard: mute / unmute, clone and back.
func MorePanelButtons(played, total int32, _ bool) *gotdbot.ReplyMarkupInlineKeyboard {
	return &gotdbot.ReplyMarkupInlineKeyboard{
		Rows: [][]gotdbot.InlineKeyboardButton{
			{cb(ProgressBar(played, total), "play_progress", gotdbot.ButtonStylePrimary{})},
			{
				cb("🔇", "play_mute", gotdbot.ButtonStylePrimary{}),
				cb("🔊", "play_unmute", gotdbot.ButtonStylePrimary{}),
			},
			{
				url("Clone", "https://t.me/clone_MUSICrobot", gotdbot.ButtonStyleDanger{}),
				cb("Back ⟲", "play_back", gotdbot.ButtonStyleDanger{}),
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

	imgURL := config.ImgOr(customThumb, config.PlayImg)
	if customThumb == "" {
		if u := ThumbURL(song.TrackID); u != "" {
			imgURL = u
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, `<img src="%s"/>`, imgURL)
	fmt.Fprintf(&b, "<blockquote><b>%s</b></blockquote>", header)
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
