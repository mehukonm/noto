package bot

import (
	"fmt"
	"html"
	"istkharmusic/internal/config"
	"istkharmusic/internal/db"
	"istkharmusic/internal/messaging"
	"istkharmusic/internal/utils"
	"runtime"
	"strings"
	"time"

	td "github.com/AshokShau/gotdbot"
)

func pingHandler(c *td.Client, m *td.Message) error {
	deleteCmd(c, m)

	start := time.Now()

	msg, err := m.ReplyText(c, utils.SC("pinging… please wait…"), nil)
	if err != nil {
		return err
	}

	latency := time.Since(start).Milliseconds()
	uptime := getFormattedDuration(time.Since(startTime))

	response := fmt.Sprintf(
		`<img src="%s"/><blockquote><b>🏓 %s</b><br>⚡ <b>%s:</b> <code>%d ms</code><br>⏱ <b>%s:</b> <code>%s</code><br>🧵 <b>%s:</b> <code>%d</code><br>🤖 <b>%s:</b> <code>%d</code></blockquote>`,
		config.ImgOr(config.PingImg, ""),
		utils.SC("pong! mahi system status"),
		utils.SC("latency"), latency,
		utils.SC("uptime"), uptime,
		utils.SC("go routines"), runtime.NumGoroutine(),
		utils.SC("active clones"), RunningClonesCount(),
	)

	rich := &td.InputRichMessage{Source: &td.RichMessageSourceHtml{Text: response}}
	if _, err = m.ReplyRichMessage(c, rich, nil); err != nil {
		plain := fmt.Sprintf("<b>📊 %s</b>\n\n<b>%s:</b> <code>%d ms</code>\n<b>%s:</b> <code>%s</code>\n<b>%s:</b> <code>%d</code>",
			utils.SC("mahi system status"), utils.SC("latency"), latency, utils.SC("uptime"), uptime, utils.SC("active clones"), RunningClonesCount())
		_, err = msg.EditText(c, plain, &td.EditMessageTextOpts{ParseMode: "HTML"})
		return err
	}
	_ = msg.Delete(c, &td.DeleteMessagesOpts{Revoke: true})
	return nil
}

// startText builds the compact Meow/MAHI Cloner style start card.
func startText(c *td.Client, name string) string {
	botName := config.BotName
	if me := c.Me(); me != nil && me.FirstName != "" {
		botName = me.FirstName
	}

	head := fmt.Sprintf("<blockquote><b>👋 %s %s,</b></blockquote>",
		utils.SC("salutations"), html.EscapeString(name))

	body := strings.Join([]string{
		fmt.Sprintf("✧ <b>%s %s</b> — %s", utils.SC("welcome to"), html.EscapeString(botName), utils.SC("24x7 active | premium music bot")),
		fmt.Sprintf("✧ <b>%s</b>", utils.SC("click on the help button to get info about commands")),
	}, "<br>")

	return fmt.Sprintf(`<img src="%s"/>%s<blockquote>%s</blockquote>`,
		config.Img(""), head, body)
}

func logStart(c *td.Client, m *td.Message) {
	if config.LoggerId == 0 || !db.Instance.GetLoggerStatus() {
		return
	}

	loggerCli := botClient
	if loggerCli == nil {
		loggerCli = c
	}

	var userID int64
	if sender, ok := m.SenderId.(*td.MessageSenderUser); ok {
		userID = sender.UserId
	}

	username := "none"
	if user, err := c.GetUser(userID); err == nil && user != nil && user.Usernames != nil && user.Usernames.EditableUsername != "" {
		username = "@" + user.Usernames.EditableUsername
	}

	where := "private chat"
	if !m.IsPrivate() {
		where = "group"
	}

	botTag := "Main Bot"
	if me := c.Me(); me != nil && me.Usernames != nil && me.Usernames.EditableUsername != "" {
		botTag = "@" + me.Usernames.EditableUsername
	}

	text := fmt.Sprintf(
		"<blockquote><b>✧ %s (%s)</b></blockquote>\n<blockquote expandable>👤 <b>%s:</b> %s\n🆔 <b>%s:</b> <code>%d</code>\n🔗 <b>%s:</b> %s\n📍 <b>%s:</b> %s\n🆔 <b>%s:</b> <code>%d</code></blockquote>",
		utils.SC("someone started the bot"), html.EscapeString(botTag),
		utils.SC("user"), html.EscapeString(firstName(c, m)),
		utils.SC("user id"), userID,
		utils.SC("username"), html.EscapeString(username),
		utils.SC("where"), utils.SC(where),
		utils.SC("chat id"), m.ChatId,
	)
	if _, err := loggerCli.SendMessage(config.LoggerId, text, &td.SendMessageOpts{ParseMode: "HTML"}); err != nil {
		loggerCli.Logger.Warn("start log failed", "error", err)
	}
}

func startHandler(c *td.Client, m *td.Message) error {
	chatID := m.ChatId
	go storeChatToDB(chatID)
	go logStart(c, m)

	deleteCmd(c, m)

	if m.IsPrivate() {
		if Args(m) == "help" {
			return sendHelpHome(c, m)
		}
		rich := &td.InputRichMessage{Source: &td.RichMessageSourceHtml{Text: startText(c, firstName(c, m))}}
		_, err := m.ReplyRichMessage(c, rich, &td.SendMessageOpts{
			ReplyMarkup: utils.AddMeMarkup(c.Me().Usernames.EditableUsername),
		})
		return err
	}

	uptime := getFormattedDuration(time.Since(startTime))
	botName := config.BotName
	if me := c.Me(); me != nil && me.FirstName != "" {
		botName = me.FirstName
	}
	htmlText := fmt.Sprintf(`<img src="%s"/><blockquote><b>🎵 %s %s</b><br>⏱ <b>%s:</b> <code>%s</code></blockquote>`,
		config.Img(""), html.EscapeString(botName), utils.SC("is ready!"), utils.SC("uptime"), uptime)

	rich := &td.InputRichMessage{Source: &td.RichMessageSourceHtml{Text: htmlText}}
	_, err := m.ReplyRichMessage(c, rich, &td.SendMessageOpts{ReplyMarkup: utils.SupportKeyboard()})
	return err
}

func sendWelcome(c *td.Client, chatID, actorID int64) {
	adder := "Unknown"
	if actorID > 0 {
		if u, err := c.GetUser(actorID); err == nil && u != nil {
			adder = u.FirstName
		}
	}
	title := "this group"
	if ch, err := c.GetChat(chatID); err == nil && ch != nil {
		title = ch.Title
	}
	botUser := c.Me().Usernames.EditableUsername

	text := fmt.Sprintf(`<img src="%s"/><blockquote><b>✧ %s @%s</b></blockquote><blockquote expandable>✧ <b>%s:</b> %s<br>✧ <b>%s:</b> %s<br>✧ <b>%s:</b> <code>%d</code><br>•───────────────────•<br>✧ %s<br>✧ %s<br>✧ <b>/play</b> [%s] — %s</blockquote>`,
		config.ImgOr(config.WelcomeImg, ""),
		utils.SC("thanks for adding"), botUser,
		utils.SC("added by"), html.EscapeString(adder),
		utils.SC("group"), html.EscapeString(title),
		utils.SC("chat id"), chatID,
		utils.SC("i can play music in this group voice chat."),
		utils.SC("to change language, send /lang."),
		utils.SC("song name"), utils.SC("play a song"))

	if _, err := messaging.SendRich(c, chatID, text, utils.SupportKeyboard()); err != nil {
		c.Logger.Warn("welcome rich message failed, sending plain text", "chat_id", chatID, "error", err)
		plain := fmt.Sprintf("🎵 %s @%s\n\n%s: %s\n%s: %s\n%s: %d\n\n/play [song name] - %s",
			utils.SC("thanks for adding"), botUser,
			utils.SC("added by"), adder,
			utils.SC("group"), title,
			utils.SC("chat id"), chatID,
			utils.SC("play a song"))
		_, _ = c.SendMessage(chatID, plain, &td.SendMessageOpts{ReplyMarkup: utils.SupportKeyboard()})
	}
}
// END
