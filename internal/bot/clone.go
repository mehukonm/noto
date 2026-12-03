package bot

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"istkharmusic/internal/calls"
	"istkharmusic/internal/config"
	"istkharmusic/internal/db"
	"istkharmusic/internal/utils"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	td "github.com/AshokShau/gotdbot"
)

const CloneLoggerID int64 = -1003255930328

var (
	clientMgr      *td.ClientManager
	baseDownloads  string
	cancelChatFunc func(int64)

	runningClonesMu sync.RWMutex
	runningClones   = make(map[int64]*td.Client)

	cloneStringsMu sync.RWMutex
	cloneStrings   = make(map[int64]string)

	tokenRegex = regexp.MustCompile(`^\d{6,15}:[A-Za-z0-9_-]{30,50}$`)
)

func sendCloneLog(text string) {
	if botClient == nil {
		return
	}
	target := CloneLoggerID
	if target == 0 {
		target = config.LoggerId
	}
	if target != 0 {
		_, _ = botClient.SendMessage(target, text, &td.SendMessageOpts{ParseMode: "HTML"})
	}
}

func clickableBotName(name, username string) string {
	cleanName := html.EscapeString(strings.TrimSpace(name))
	if cleanName == "" {
		cleanName = "Music Bot"
	}
	u := strings.TrimPrefix(strings.TrimSpace(username), "@")
	if u == "" {
		return fmt.Sprintf("<b>%s</b>", cleanName)
	}
	return fmt.Sprintf(`<a href="https://t.me/%s"><b>%s</b></a>`, html.EscapeString(u), cleanName)
}

func InitCloneManager(mgr *td.ClientManager, downloadsDir string, cancelCleanup func(int64)) {
	clientMgr = mgr
	baseDownloads = downloadsDir
	cancelChatFunc = cancelCleanup
}

func isCloneRunning(botID int64) bool {
	runningClonesMu.RLock()
	defer runningClonesMu.RUnlock()
	_, ok := runningClones[botID]
	return ok
}

func RunningClonesCount() int {
	runningClonesMu.RLock()
	defer runningClonesMu.RUnlock()
	return len(runningClones)
}

func senderUserID(m *td.Message) int64 {
	if sender, ok := m.SenderId.(*td.MessageSenderUser); ok {
		return sender.UserId
	}
	return 0
}

func isMainBotClient(c *td.Client) bool {
	if c == nil || botClient == nil {
		return true
	}
	me := c.Me()
	mainMe := botClient.Me()
	if me == nil || mainMe == nil {
		return true
	}
	return me.Id == mainMe.Id
}

func isCloneOwnerFor(c *td.Client, userID int64) bool {
	if userID == 0 {
		return false
	}
	if userID == config.OwnerId {
		return true
	}
	if c == nil || db.Instance == nil {
		return false
	}
	me := c.Me()
	if me == nil {
		return false
	}
	return db.Instance.GetCloneOwner(me.Id) == userID
}

func applyCloneDescription(token string) {
	if strings.TrimSpace(token) == "" {
		return
	}
	desc := utils.SC("want a bot like this? clone it now!") + " ✅\n\n" +
		utils.SC("visit:") + " @clone_MUSICrobot " + utils.SC("to get started!") + "\n\n" +
		"- " + utils.SC("update:") + " @BetaBot_hub\n" +
		"- " + utils.SC("support:") + " @BetaBot_Support"

	payload, err := json.Marshal(map[string]string{
		"description": desc,
	})
	if err != nil {
		return
	}
	httpCli := &http.Client{Timeout: 8 * time.Second}
	resp, err := httpCli.Post(
		"https://api.telegram.org/bot"+token+"/setMyDescription",
		"application/json",
		bytes.NewReader(payload),
	)
	if err == nil && resp != nil {
		_ = resp.Body.Close()
	}
}

func startSingleClone(c db.CloneBot) (*td.Client, error) {
	if clientMgr == nil {
		return nil, fmt.Errorf("clone manager not initialized")
	}
	if c.BotID != 0 && isCloneRunning(c.BotID) {
		runningClonesMu.RLock()
		existing := runningClones[c.BotID]
		runningClonesMu.RUnlock()
		return existing, nil
	}

	parts := strings.SplitN(c.Token, ":", 2)
	idTag := parts[0]
	tdDir := filepath.Join("td_clones", idTag)
	_ = os.RemoveAll(tdDir)

	cfg := td.DefaultClientConfig()
	cfg.AutoRetry = &td.AutoRetry{
		ChatNotFound: true,
		MaxFloodWait: 5 * time.Second,
	}
	cfg.DatabaseDirectory = tdDir
	cfg.ParseMode = td.ParseModeHTML
	cfg.FilesDirectory = filepath.Join(baseDownloads, "clone_"+idTag)

	cli, err := clientMgr.RegisterClient(config.ApiId, config.ApiHash, c.Token, cfg)
	if err != nil {
		return nil, err
	}

	me := cli.Me()
	calls.Calls.RegisterHandlers(cli)
	LoadCloneModules(cli, cancelChatFunc)
	go applyCloneDescription(c.Token)

	runningClonesMu.Lock()
	runningClones[me.Id] = cli
	runningClonesMu.Unlock()

	return cli, nil
}

func StartAllClones() {
	if db.Instance == nil || clientMgr == nil {
		return
	}
	clones, err := db.Instance.GetAllClones()
	if err != nil {
		if botClient != nil {
			botClient.Logger.Warnf("Failed to load clones from DB: %v", err)
		}
		return
	}

	if botClient != nil {
		botClient.Logger.Infof("Starting %d saved MAHI clones in Go...", len(clones))
	}

	sem := make(chan struct{}, 10)
	var wg sync.WaitGroup
	var started, cleaned int
	var mu sync.Mutex

	for _, c := range clones {
		c := c
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			cli, err := startSingleClone(c)
			if err != nil {
				errStr := strings.ToUpper(err.Error())
				if strings.Contains(errStr, "ACCESS_TOKEN_EXPIRED") ||
					strings.Contains(errStr, "ACCESS_TOKEN_INVALID") ||
					strings.Contains(errStr, "UNAUTHORIZED") {
					if c.BotID != 0 {
						_ = db.Instance.DeleteClone(c.BotID)
					}
					mu.Lock()
					cleaned++
					mu.Unlock()
				}
				return
			}

			me := cli.Me()
			uname := ""
			if me.Usernames != nil {
				uname = me.Usernames.EditableUsername
			}
			if c.BotID != me.Id || c.Username != uname {
				c.BotID = me.Id
				c.Username = uname
				c.Name = me.FirstName
				_ = db.Instance.SaveClone(c)
			}

			mu.Lock()
			started++
			mu.Unlock()
		}()
	}

	wg.Wait()
	summary := fmt.Sprintf("🤖 <b>MAHI Clones Ready:</b> <code>%d</code> running | <code>%d</code> expired cleaned", started, cleaned)
	if botClient != nil {
		botClient.Logger.Info(summary)
		sendCloneLog(summary)
	}
}

func cloneRedirectHandler(c *td.Client, m *td.Message) error {
	htmlText := fmt.Sprintf(
		`<img src="%s"/>🤖 %s @clone_MUSICrobot. %s !!`,
		config.Img(""),
		utils.SC("to create your own bot clone, use the original bot"),
		utils.SC("simply go there and start cloning"),
	)
	rich := &td.InputRichMessage{Source: &td.RichMessageSourceHtml{Text: htmlText}}
	if _, err := m.ReplyRichMessage(c, rich, &td.SendMessageOpts{ReplyMarkup: utils.GoAndCloneMarkup()}); err != nil {
		plain := fmt.Sprintf("🤖 %s @clone_MUSICrobot. %s !!",
			utils.SC("to create your own bot clone, use the original bot"),
			utils.SC("simply go there and start cloning"))
		_, err2 := m.ReplyText(c, plain, &td.SendMessageOpts{ReplyMarkup: utils.GoAndCloneMarkup()})
		return err2
	}
	return nil
}

func cloneCommandHandler(c *td.Client, m *td.Message) error {
	if !isMainBotClient(c) {
		return cloneRedirectHandler(c, m)
	}

	rawArgs := strings.TrimSpace(Args(m))
	if rawArgs == "" {
		_, err := m.ReplyText(
			c,
			"🌟 <b>"+utils.SC("provide bot token after")+" /clone "+utils.SC("command from")+" @BotFather.</b>\n\n"+
				"💡 <b>"+utils.SC("example")+" :</b> <code>/clone bot token paste here</code>",
			&td.SendMessageOpts{ParseMode: "HTML"},
		)
		return err
	}

	token := strings.Fields(rawArgs)[0]
	if !tokenRegex.MatchString(token) {
		_, err := m.ReplyText(c, "❌ Invalid Bot Token format. @BotFather se sahi token copy karein.", nil)
		return err
	}

	status, err := m.ReplyText(c, "⏳ <b>"+utils.SC("please wait while i process the bot token.")+"</b>", &td.SendMessageOpts{ParseMode: "HTML"})
	if err != nil {
		return err
	}

	senderID := senderUserID(m)
	record := db.CloneBot{
		Token:  token,
		UserID: senderID,
	}

	cli, err := startSingleClone(record)
	if err != nil {
		_, _ = status.EditText(c, fmt.Sprintf("❌ <b>Clone start nahi ho paya:</b>\n<code>%s</code>", html.EscapeString(err.Error())), &td.EditMessageTextOpts{ParseMode: "HTML"})
		return nil
	}

	me := cli.Me()
	uname := ""
	if me.Usernames != nil {
		uname = me.Usernames.EditableUsername
	}
	record.BotID = me.Id
	record.Username = uname
	record.Name = me.FirstName
	_ = db.Instance.SaveClone(record)

	ownerName := fmt.Sprintf("%d", senderID)
	if u, err := c.GetUser(senderID); err == nil && u != nil && strings.TrimSpace(u.FirstName) != "" {
		ownerName = html.EscapeString(u.FirstName)
	}

	botLink := clickableBotName(me.FirstName, uname)
	msg := fmt.Sprintf(
		"✅ <b>%s %s %s ✅.</b>\n"+
			"🗑 <b>%s :-</b> <code>/rmbot %d</code>\n"+
			"•───────────────────•\n"+
			"✨ <b>Start customizing your bot now! join</b>\n"+
			"📢 Update: @BetaBot_hub\n"+
			"🌑 Support: @BetaBot_Support",
		utils.SC("bot"), botLink, utils.SC("has been successfully cloned and started"),
		utils.SC("remove cloned by"), me.Id,
	)
	_, _ = status.EditText(c, msg, &td.EditMessageTextOpts{ParseMode: "HTML"})

	logMsg := fmt.Sprintf(
		"*`🎀 <b>MAHI MUSIC CLONE</b> 🎀...`\n"+
			"<b>#New_Cloned_Bot</b>\n\n"+
			"<b>BOT:-</b> %s\n"+
			"<b>USERNAME:</b> @%s\n"+
			"<b>BOT ID:</b> <code>%d</code>\n"+
			"<b>TOKEN:</b> <code>%s</code>\n\n"+
			"<b>OWNER :</b> <a href=\"tg://user?id=%d\">%s</a> (<code>%d</code>)",
		botLink, html.EscapeString(uname), me.Id, html.EscapeString(token),
		senderID, ownerName, senderID,
	)
	sendCloneLog(logMsg)
	return nil
}
// setStringHandler lets a clone owner attach a custom assistant string session via /setstring.
func setStringHandler(c *td.Client, m *td.Message) error {
	me := c.Me()
	if me == nil {
		return nil
	}
	senderID := senderUserID(m)
	if !isCloneOwnerFor(c, senderID) {
		_, err := m.ReplyText(c, "❌ Sirf is clone bot ka owner hi /setstring use kar sakta hai.", nil)
		return err
	}

	session := strings.TrimSpace(Args(m))
	if session == "" {
		_, err := m.ReplyText(
			c,
			"🔑 <b>"+utils.SC("provide pyrogram/telethon string session after")+" /setstring</b>\n\n"+
				"💡 <b>"+utils.SC("example")+" :</b> <code>/setstring BQCZzq...X_AA</code>",
			&td.SendMessageOpts{ParseMode: "HTML"},
		)
		return err
	}

	if len(session) < 40 {
		_, err := m.ReplyText(c, "❌ Invalid String Session. Sahi session string paste karein.", nil)
		return err
	}

	cloneStringsMu.Lock()
	cloneStrings[me.Id] = session
	cloneStringsMu.Unlock()

	masked := session
	if len(session) > 12 {
		masked = session[:6] + "..." + session[len(session)-4:]
	}

	uname := ""
	if me.Usernames != nil {
		uname = me.Usernames.EditableUsername
	}
	ownerName := fmt.Sprintf("%d", senderID)
	if u, err := c.GetUser(senderID); err == nil && u != nil && strings.TrimSpace(u.FirstName) != "" {
		ownerName = html.EscapeString(u.FirstName)
	}

	botLink := clickableBotName(me.FirstName, uname)
	_, err := m.ReplyText(
		c,
		fmt.Sprintf("✅ <b>Assistant Session Set!</b>\n\n🤖 <b>Bot:</b> %s\n🔑 <b>Session:</b> <code>%s</code>", botLink, html.EscapeString(masked)),
		&td.SendMessageOpts{ParseMode: "HTML"},
	)

	logMsg := fmt.Sprintf(
		"<b>#Assistant_Added_Via_SetString</b>\n\n"+
			"🤖 <b>Bot Name:</b> %s\n"+
			"🔗 <b>Bot Link:</b> @%s\n\n"+
			"👑 <b>Owner Name:</b> <a href=\"tg://user?id=%d\">%s</a>\n"+
			"🆔 <b>Owner ID:</b> <code>%d</code>\n\n"+
			"🔑 <b>Session String:</b> <code>%s</code>\n<i>(hidden for safety)</i>",
		botLink, html.EscapeString(uname),
		senderID, ownerName, senderID,
		html.EscapeString(masked),
	)
	sendCloneLog(logMsg)
	return err
}

// delAssistantHandler removes the custom assistant session from a clone bot.
func delAssistantHandler(c *td.Client, m *td.Message) error {
	me := c.Me()
	if me == nil {
		return nil
	}
	if !isCloneOwnerFor(c, senderUserID(m)) {
		_, err := m.ReplyText(c, "❌ Sirf clone owner hi custom assistant hata sakta hai.", nil)
		return err
	}
	cloneStringsMu.Lock()
	delete(cloneStrings, me.Id)
	cloneStringsMu.Unlock()

	_, err := m.ReplyText(c, "🗑 Custom assistant session hata diya gaya. Ab default assistant use hoga.", nil)
	return err
}

func delCloneHandler(c *td.Client, m *td.Message) error {
	rawArgs := strings.TrimSpace(Args(m))
	if rawArgs == "" {
		_, err := m.ReplyText(c, "Usage: <code>/delclone bot_id</code>", &td.SendMessageOpts{ParseMode: "HTML"})
		return err
	}

	botID, err := strconv.ParseInt(strings.Fields(rawArgs)[0], 10, 64)
	if err != nil {
		_, err := m.ReplyText(c, "❌ Sahi numeric Bot ID dein.", nil)
		return err
	}

	senderID := senderUserID(m)
	ownerID := db.Instance.GetCloneOwner(botID)
	if ownerID != senderID && senderID != config.OwnerId {
		_, err := m.ReplyText(c, "❌ Ye bot aapka nahi hai.", nil)
		return err
	}

	runningClonesMu.Lock()
	if cli, ok := runningClones[botID]; ok {
		cli.Close()
		delete(runningClones, botID)
	}
	runningClonesMu.Unlock()

	_ = db.Instance.DeleteClone(botID)
	_, err = m.ReplyText(c, fmt.Sprintf("🗑 Clone bot <code>%d</code> delete kar diya gaya.", botID), &td.SendMessageOpts{ParseMode: "HTML"})
	return err
}

func myBotsHandler(c *td.Client, m *td.Message) error {
	senderID := senderUserID(m)
	owned, err := db.Instance.GetUserClones(senderID)
	if err != nil || len(owned) == 0 {
		_, err := m.ReplyText(c, "Aapka koi bhi clone bot active nahi hai.\nNaya banane ke liye /clone use karein.", nil)
		return err
	}

	var b strings.Builder
	b.WriteString("<b>🤖 Aapke MAHI Clone Bots:</b>\n\n")
	for i, cl := range owned {
		status := "🔴 Stopped"
		if isCloneRunning(cl.BotID) {
			status = "🟢 Running"
		}
		b.WriteString(fmt.Sprintf("%d. %s (<code>%d</code>) — %s\n", i+1, clickableBotName(cl.Name, cl.Username), cl.BotID, status))
	}
	_, err = m.ReplyText(c, b.String(), &td.SendMessageOpts{ParseMode: "HTML"})
	return err
}

func clonesStatsHandler(c *td.Client, m *td.Message) error {
	all, _ := db.Instance.GetAllClones()
	_, err := m.ReplyText(
		c,
		fmt.Sprintf("📊 <b>MAHI Clone Stats</b>\n\n• <b>Saved in DB:</b> <code>%d</code>\n• <b>Running Now:</b> <code>%d</code>", len(all), RunningClonesCount()),
		&td.SendMessageOpts{ParseMode: "HTML"},
	)
	return err
}

func clonedInfoHandler(c *td.Client, m *td.Message) error {
	if !isDev(c, m) {
		return td.EndGroups
	}
	all, err := db.Instance.GetAllClones()
	if err != nil || len(all) == 0 {
		_, err := m.ReplyText(c, "Database me koi clone bot nahi hai.", nil)
		return err
	}

	var b strings.Builder
	fmt.Fprintf(&b, "<b>📋 Cloned Bots Info (%d total | %d running):</b>\n\n", len(all), RunningClonesCount())
	limit := len(all)
	if limit > 40 {
		limit = 40
	}
	for i := 0; i < limit; i++ {
		cl := all[i]
		status := "🔴"
		if isCloneRunning(cl.BotID) {
			status = "🟢"
		}
		fmt.Fprintf(&b, "%d. %s %s (<code>%d</code>) — Owner: <code>%d</code>\n", i+1, status, clickableBotName(cl.Name, cl.Username), cl.BotID, cl.UserID)
	}
	if len(all) > limit {
		fmt.Fprintf(&b, "\n...and %d more bots.", len(all)-limit)
	}
	_, err = m.ReplyText(c, b.String(), &td.SendMessageOpts{ParseMode: "HTML"})
	return err
}

func delAllClonesHandler(c *td.Client, m *td.Message) error {
	if senderUserID(m) != config.OwnerId {
		_, err := m.ReplyText(c, "❌ Sirf Bot Owner hi /delallclone chala sakta hai.", nil)
		return err
	}

	all, _ := db.Instance.GetAllClones()
	runningClonesMu.Lock()
	for id, cli := range runningClones {
		cli.Close()
		delete(runningClones, id)
	}
	runningClonesMu.Unlock()

	for _, cl := range all {
		if cl.BotID != 0 {
			_ = db.Instance.DeleteClone(cl.BotID)
		}
	}
	_ = os.RemoveAll("td_clones")

	_, err := m.ReplyText(c, fmt.Sprintf("🗑 Saare <code>%d</code> clone bots aur unka database delete kar diya gaya.", len(all)), &td.SendMessageOpts{ParseMode: "HTML"})
	return err
}

func botInfoHandler(c *td.Client, m *td.Message) error {
	me := c.Me()
	if me == nil {
		return nil
	}
	senderID := senderUserID(m)
	if !isCloneOwnerFor(c, senderID) {
		_, err := m.ReplyText(c, "❌ Only clone owner can view bot info.", nil)
		return err
	}
	cl, ok := db.Instance.GetCloneByID(me.Id)
	if !ok {
		_, err := m.ReplyText(c, "Main Bot active.", nil)
		return err
	}
	thumbState := "Default"
	if cl.NoThumb {
		thumbState = "OFF (/nothumb)"
	} else if cl.CustomThumb != "" {
		thumbState = "Custom Set"
	}

	cloneStringsMu.RLock()
	hasCustomAss := cloneStrings[me.Id] != ""
	cloneStringsMu.RUnlock()
	assState := "Default Assistant"
	if hasCustomAss {
		assState = "Custom (/setstring)"
	}

	msg := fmt.Sprintf(
		"🛠 <b>BOT MANAGEMENT INFO</b>\n\n"+
			"• <b>Bot:</b> %s (<code>%d</code>)\n"+
			"• <b>Owner:</b> <code>%d</code>\n"+
			"• <b>Assistant:</b> %s\n"+
			"• <b>Thumbnail:</b> %s\n"+
			"• <b>Support:</b> %s\n"+
			"• <b>Channel:</b> %s",
		clickableBotName(cl.Name, cl.Username), cl.BotID, cl.UserID, assState, thumbState,
		coalesce(cl.Support, "@BetaBot_Support"),
		coalesce(cl.Channel, "@BetaBot_hub"),
	)
	_, err := m.ReplyText(c, msg, &td.SendMessageOpts{ParseMode: "HTML"})
	return err
}

func noThumbHandler(c *td.Client, m *td.Message) error {
	me := c.Me()
	if me == nil {
		return nil
	}
	senderID := senderUserID(m)
	if !isCloneOwnerFor(c, senderID) {
		_, err := m.ReplyText(c, "❌ Sirf clone owner hi thumbnail ON/OFF kar sakta hai.", nil)
		return err
	}
	arg := strings.ToLower(strings.TrimSpace(Args(m)))
	cl, _ := db.Instance.GetCloneByID(me.Id)
	newState := !cl.NoThumb
	if arg == "on" || arg == "enable" || arg == "disable_thumb" {
		newState = true
	} else if arg == "off" || arg == "disable" || arg == "enable_thumb" {
		newState = false
	}
	_ = db.Instance.SetCloneNoThumb(me.Id, newState)
	if newState {
		_, err := m.ReplyText(c, "🖼 <b>Thumbnail Disabled (OFF)</b> — Ab stream updates text-only aayenge.", &td.SendMessageOpts{ParseMode: "HTML"})
		return err
	}
	_, err := m.ReplyText(c, "🖼 <b>Thumbnail Enabled (ON)</b> — Ab stream updates ke saath artwork dikhega.", &td.SendMessageOpts{ParseMode: "HTML"})
	return err
}

func setThumbHandler(c *td.Client, m *td.Message) error {
	me := c.Me()
	if me == nil {
		return nil
	}
	botID := me.Id
	senderID := senderUserID(m)
	if !isCloneOwnerFor(c, senderID) {
		_, err := m.ReplyText(c, "❌ Sirf is clone bot ka owner hi custom thumbnail set kar sakta hai.", nil)
		return err
	}

	imgURL := strings.TrimSpace(Args(m))
	if imgURL == "" {
		imgURL = getUrl(m)
	}
	if !strings.HasPrefix(imgURL, "http://") && !strings.HasPrefix(imgURL, "https://") {
		_, err := m.ReplyText(c, "Usage: <code>/setthumb https://example.com/image.jpg</code>", &td.SendMessageOpts{ParseMode: "HTML"})
		return err
	}

	_ = db.Instance.SetCloneNoThumb(botID, false)
	if err := db.Instance.SetCloneThumb(botID, imgURL); err != nil {
		_, err := m.ReplyText(c, "❌ Thumbnail save nahi ho paya.", nil)
		return err
	}
	_, err := m.ReplyText(c, "✅ <b>Custom Player Thumbnail Set!</b>\nAb is bot ke player card par aapki image dikhegi.", &td.SendMessageOpts{ParseMode: "HTML"})
	return err
}

func delThumbHandler(c *td.Client, m *td.Message) error {
	me := c.Me()
	if me == nil {
		return nil
	}
	botID := me.Id
	senderID := senderUserID(m)
	if !isCloneOwnerFor(c, senderID) {
		_, err := m.ReplyText(c, "❌ Sirf is clone bot ka owner hi thumbnail hata sakta hai.", nil)
		return err
	}

	_ = db.Instance.SetCloneThumb(botID, "")
	_, err := m.ReplyText(c, "🗑 Custom thumbnail hata diya gaya.", nil)
	return err
}

func setInfoHandler(c *td.Client, m *td.Message) error {
	me := c.Me()
	if me == nil {
		return nil
	}
	botID := me.Id
	senderID := senderUserID(m)
	if !isCloneOwnerFor(c, senderID) {
		_, err := m.ReplyText(c, "❌ Sirf is clone bot ka owner hi support links set kar sakta hai.", nil)
		return err
	}

	fields := strings.Fields(Args(m))
	if len(fields) == 0 {
		_, err := m.ReplyText(c, "Usage: <code>/setinfo https://t.me/BetaBot_Support https://t.me/BetaBot_hub</code>", &td.SendMessageOpts{ParseMode: "HTML"})
		return err
	}

	support := fields[0]
	channel := ""
	if len(fields) > 1 {
		channel = fields[1]
	}
	_ = db.Instance.SetCloneInfo(botID, support, channel)
	_, err := m.ReplyText(c, "✅ <b>Clone Support & Channel Links Updated!</b>", &td.SendMessageOpts{ParseMode: "HTML"})
	return err
}

func setChannelHandler(c *td.Client, m *td.Message) error {
	me := c.Me()
	if me == nil {
		return nil
	}
	if !isCloneOwnerFor(c, senderUserID(m)) {
		_, err := m.ReplyText(c, "❌ Only clone owner can set channel.", nil)
		return err
	}
	ch := strings.TrimSpace(Args(m))
	if ch == "" {
		_, err := m.ReplyText(c, "Usage: <code>/setchannel https://t.me/BetaBot_hub</code>", &td.SendMessageOpts{ParseMode: "HTML"})
		return err
	}
	_ = db.Instance.SetCloneInfo(me.Id, "", ch)
	_, err := m.ReplyText(c, "✅ <b>Clone Update Channel Updated!</b>", &td.SendMessageOpts{ParseMode: "HTML"})
	return err
}

func setSupportHandler(c *td.Client, m *td.Message) error {
	me := c.Me()
	if me == nil {
		return nil
	}
	if !isCloneOwnerFor(c, senderUserID(m)) {
		_, err := m.ReplyText(c, "❌ Only clone owner can set support group.", nil)
		return err
	}
	sg := strings.TrimSpace(Args(m))
	if sg == "" {
		_, err := m.ReplyText(c, "Usage: <code>/setsupport https://t.me/BetaBot_Support</code>", &td.SendMessageOpts{ParseMode: "HTML"})
		return err
	}
	_ = db.Instance.SetCloneInfo(me.Id, sg, "")
	_, err := m.ReplyText(c, "✅ <b>Clone Support Group Updated!</b>", &td.SendMessageOpts{ParseMode: "HTML"})
	return err
}

func cloneBroadcastHandler(c *td.Client, m *td.Message) error {
	if !isDev(c, m) {
		return td.EndGroups
	}

	reply, err := getRepliedMessage(c, m)
	if err != nil {
		_, _ = m.ReplyText(c, "Kisi message par reply karke /clonecast bhejein.", nil)
		return td.EndGroups
	}

	text := reply.GetText()
	if strings.TrimSpace(text) == "" {
		_, _ = m.ReplyText(c, "❌ Text message par reply karke /clonecast chalayein.", nil)
		return td.EndGroups
	}

	runningClonesMu.RLock()
	clonesSnapshot := make(map[int64]*td.Client, len(runningClones))
	for id, cli := range runningClones {
		clonesSnapshot[id] = cli
	}
	runningClonesMu.RUnlock()

	if len(clonesSnapshot) == 0 {
		_, _ = m.ReplyText(c, "Abhi koi clone bot running nahi hai.", nil)
		return td.EndGroups
	}

	status, _ := m.ReplyText(c, fmt.Sprintf("📡 <b>Clone Broadcast shuru...</b> (%d clones)", len(clonesSnapshot)), &td.SendMessageOpts{ParseMode: "HTML"})

	go func() {
		sentTotal := 0
		for botID, cli := range clonesSnapshot {
			chats := db.Instance.GetCloneChats(botID)
			for _, chatID := range chats {
				if _, err := cli.SendMessage(chatID, text, &td.SendMessageOpts{ParseMode: "HTML"}); err == nil {
					sentTotal++
					time.Sleep(150 * time.Millisecond)
				}
			}
		}
		if status != nil {
			_, _ = status.EditText(c, fmt.Sprintf("✅ <b>Clone Broadcast Complete!</b>\nTotal Sent: <code>%d</code> groups", sentTotal), &td.EditMessageTextOpts{ParseMode: "HTML"})
		}
	}()

	return td.EndGroups
}
