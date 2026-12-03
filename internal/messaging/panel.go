package messaging

import (
	"fmt"
	"html"
	"strings"
	"sync"
	"time"

	"istkharmusic/internal/cache"
	"istkharmusic/internal/config"
	"istkharmusic/internal/db"
	"istkharmusic/internal/thumb"
	"istkharmusic/internal/utils"

	td "github.com/AshokShau/gotdbot"
)

var (
	livePanelMu     sync.Mutex
	livePanelCancel = make(map[int64]chan struct{})
)

func stopLivePanel(chatID int64) {
	livePanelMu.Lock()
	defer livePanelMu.Unlock()
	if ch, ok := livePanelCancel[chatID]; ok {
		close(ch)
		delete(livePanelCancel, chatID)
	}
}

func startLivePanelUpdater(c *td.Client, chatID, msgID int64, song *utils.PlayerCache) {
	if song == nil || song.Duration <= 0 {
		return
	}
	stopLivePanel(chatID)

	stopCh := make(chan struct{})
	livePanelMu.Lock()
	livePanelCancel[chatID] = stopCh
	livePanelMu.Unlock()

	go func() {
		ticker := time.NewTicker(4 * time.Second)
		defer ticker.Stop()

		elapsed := int32(0)
		for {
			select {
			case <-stopCh:
				return
			case <-ticker.C:
				current := cache.ChatCache.GetPlayingTrack(chatID)
				if current == nil || current.TrackID != song.TrackID {
					stopLivePanel(chatID)
					return
				}

				elapsed += 4
				if elapsed >= song.Duration {
					elapsed = song.Duration
				}

				markup := utils.PanelButtonsFor(chatID, elapsed, song.Duration, cache.ChatCache.GetAutoplay(chatID))
				_, err := c.EditMessageReplyMarkup(chatID, msgID, &td.EditMessageReplyMarkupOpts{
					ReplyMarkup: markup,
				})
				if err != nil {
					return
				}

				if elapsed >= song.Duration {
					stopLivePanel(chatID)
					return
				}
			}
		}
	}()
}

// SendRich sends a rich (image + text + buttons) message to a chat.
func SendRich(c *td.Client, chatID int64, htmlText string, markup *td.ReplyMarkupInlineKeyboard) (*td.Message, error) {
	ph, err := c.SendMessage(chatID, "✨", nil)
	if err != nil {
		return nil, err
	}
	rich := &td.InputRichMessage{Source: &td.RichMessageSourceHtml{Text: htmlText}}
	if _, err = c.EditRichMessage(chatID, ph.Id, rich, &td.EditRichMessageOpts{ReplyMarkup: markup}); err == nil {
		return ph, nil
	}
	msg, err2 := ph.ReplyRichMessage(c, rich, &td.SendMessageOpts{ReplyMarkup: markup})
	_ = ph.Delete(c, &td.DeleteMessagesOpts{Revoke: true})
	if err2 != nil {
		return nil, err2
	}
	return msg, nil
}

func resolveCloneThumb(c *td.Client) (string, bool) {
	if c == nil || db.Instance == nil {
		return "", false
	}
	me := c.Me()
	if me == nil || me.Id == 0 {
		return "", false
	}
	if cl, ok := db.Instance.GetCloneByID(me.Id); ok {
		return strings.TrimSpace(cl.CustomThumb), cl.NoThumb
	}
	return "", false
}

func formatRequesterHTML(u string) string {
	u = strings.TrimSpace(u)
	if strings.Contains(u, "<a ") && strings.Contains(u, "</a>") {
		return u
	}
	return html.EscapeString(u)
}

// ensureThumb renders the neon player card for a track (once) and remembers its url.
func ensureThumb(c *td.Client, song *utils.PlayerCache) {
	if song == nil || song.TrackID == "" || config.BaseURL == "" || utils.ThumbURL(song.TrackID) != "" {
		return
	}
	botName := ""
	if me := c.Me(); me != nil {
		botName = me.FirstName
	}
	views := song.Views
	if views == "" {
		views = song.Platform
	}
	name, err := thumb.Generate(song.TrackID, song.Name, song.Channel, views, utils.SecToMin(song.Duration), song.Thumbnail, botName)
	if err != nil {
		c.Logger.Warn("thumbnail generation failed, using default image", "error", err)
		return
	}
	utils.SetThumbURL(song.TrackID, config.BaseURL+"/thumb/"+name)
}

// SendPanel replaces the progress message with the premium now-playing panel.
func SendPanel(c *td.Client, anchor *td.Message, song *utils.PlayerCache, explicitSilent bool) (*td.Message, error) {
	if anchor == nil || anchor.Id == 0 {
		return nil, nil
	}
	if Silent(anchor.ChatId, explicitSilent) {
		_ = anchor.Delete(c, &td.DeleteMessagesOpts{Revoke: true})
		return nil, nil
	}

	status := utils.SC("playback activated. | enjoy the music |")
	utils.SetMorePanel(anchor.ChatId, false)
	markup := utils.PanelButtonsFor(anchor.ChatId, 0, song.Duration, cache.ChatCache.GetAutoplay(anchor.ChatId))
	customThumb, noThumb := resolveCloneThumb(c)
	if noThumb {
		customThumb = ""
	} else if customThumb == "" {
		ensureThumb(c, song)
	}

	if !noThumb {
		rich := &td.InputRichMessage{Source: &td.RichMessageSourceHtml{Text: utils.NowPlayingHTMLWithThumb(song, status, "", customThumb)}}
		msg, err := anchor.ReplyRichMessage(c, rich, &td.SendMessageOpts{ReplyMarkup: markup})
		if err == nil {
			_ = anchor.Delete(c, &td.DeleteMessagesOpts{Revoke: true})
			startLivePanelUpdater(c, anchor.ChatId, msg.Id, song)
			return msg, nil
		}

		if customThumb != "" {
			photoMsg, photoErr := c.SendPhoto(anchor.ChatId, td.InputFileRemote{Id: customThumb}, &td.SendPhotoOpts{
				Caption: fmt.Sprintf("<b>%s</b>\n\n<b>%s:</b> <a href='%s'>%s</a>\n<b>%s:</b> %s\n<b>%s:</b> %s",
					status, utils.SC("melody"), html.EscapeString(song.URL), html.EscapeString(song.Name),
					utils.SC("length"), utils.SecToMin(song.Duration), utils.SC("requested by"), formatRequesterHTML(song.User)),
				ParseMode:   "HTML",
				ReplyMarkup: markup,
			})
			if photoErr == nil && photoMsg != nil {
				_ = anchor.Delete(c, &td.DeleteMessagesOpts{Revoke: true})
				startLivePanelUpdater(c, anchor.ChatId, photoMsg.Id, song)
				return photoMsg, nil
			}
		}
	}

	plain := fmt.Sprintf("<b>%s</b>\n\n<b>%s:</b> <a href='%s'>%s</a>\n<b>%s:</b> %s\n<b>%s:</b> %s",
		status, utils.SC("melody"), html.EscapeString(song.URL), html.EscapeString(song.Name),
		utils.SC("length"), utils.SecToMin(song.Duration), utils.SC("requested by"), formatRequesterHTML(song.User))
	edited, err := anchor.EditText(c, plain, &td.EditMessageTextOpts{
		ParseMode:             "HTML",
		ReplyMarkup:           markup,
		DisableWebPagePreview: true,
	})
	if err == nil && edited != nil {
		startLivePanelUpdater(c, anchor.ChatId, edited.Id, song)
	}
	return edited, err
}
