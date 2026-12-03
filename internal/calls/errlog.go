package calls

import (
	"fmt"
	"html"
	"sync"
	"time"

	"istkharmusic/internal/config"

	td "github.com/AshokShau/gotdbot"
)

var (
	errMu   sync.Mutex
	errSeen = make(map[string]time.Time)
)

// ReportError sends an error to the error-logger group (ERROR_LOGGER_ID).
// It always sends through the main bot, labels clone bots, and skips the same
// error repeated within one minute.
func ReportError(client *td.Client, where string, chatID int64, err error) {
	if err == nil || config.ErrorLoggerId == 0 {
		return
	}
	sender := MainBot
	if sender == nil {
		sender = client
	}
	if sender == nil {
		return
	}

	key := fmt.Sprintf("%s|%d|%v", where, chatID, err)
	errMu.Lock()
	if last, ok := errSeen[key]; ok && time.Since(last) < time.Minute {
		errMu.Unlock()
		return
	}
	if len(errSeen) > 500 {
		errSeen = make(map[string]time.Time)
	}
	errSeen[key] = time.Now()
	errMu.Unlock()

	_, botLabel := resolveLogSender(client)
	msg := err.Error()
	if len(msg) > 3000 {
		msg = msg[:3000] + "…"
	}
	text := fmt.Sprintf("⚠️ <b>ERROR</b> • <code>%s</code>\n%s🆔 <b>Chat:</b> <code>%d</code>\n🗓 %s\n\n<pre>%s</pre>",
		html.EscapeString(where), botLabel, chatID, istNow(), html.EscapeString(msg))

	go func() {
		if _, sendErr := sender.SendMessage(config.ErrorLoggerId, text, &td.SendMessageOpts{
			ParseMode:             "HTML",
			DisableWebPagePreview: true,
		}); sendErr != nil && logger != nil {
			logger.Warn("cannot send to ERROR_LOGGER_ID, add the main bot to that group", "error", sendErr)
		}
	}()
}
