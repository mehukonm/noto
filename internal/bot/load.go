
package bot

import (
	"istkharmusic/internal/calls"
	"istkharmusic/internal/messaging"
	"time"

	td "github.com/AshokShau/gotdbot"
	"github.com/AshokShau/gotdbot/filters/callbackquery"
)

var startTime = time.Now()

var botClient *td.Client

func LoadModules(c *td.Client, cancelCleanup func(int64)) {
	botUser := c.Me().Usernames.EditableUsername
	on := func(name string, handler func(*td.Client, *td.Message) error) {
		c.OnCommand(name, handler)
		if botUser != "" {
			c.OnCommand(name+"@"+botUser, handler)
		}
	}
	register := func(name string, handler func(*td.Client, *td.Message) error) {
		on(name, handler)
		if messaging.SupportsSilence(name) {
			on("s"+name, handler)
		}
	}
	botClient = c
	calls.OnVcParticipant = func(chatID, userID int64, joined bool) { vcParticipantEvent(c, chatID, userID, joined) }

	on("bdata", bdataHandler)
	on("vc", vcStatusHandler)
	on("vcstatus", vcStatusHandler)
	on("ac", vcStatusHandler)
	on("selfpromo", selfPromoHandler)
	on("blacklist", blacklistHandler(true))
	on("blacklistchat", blacklistHandler(true))
	on("blockuser", blacklistHandler(true))
	on("unblacklist", blacklistHandler(false))
	on("unblockchat", blacklistHandler(false))
	on("unblockuser", blacklistHandler(false))
	on("linkremove", linkRemoveHandler)
	on("antilink", linkRemoveHandler)
	on("bioremove", bioRemoveHandler)
	on("antibio", bioRemoveHandler)
	on("vclogger", vcLoggerToggleHandler)
	on("approve", approveHandler)
	on("unapprove", unapproveHandler)
	on("approved", approvedListHandler)
	on("lang", settingsHandler)
	on("playmode", settingsHandler)
	on("cmddelete", settingsHandler)
	c.AddUpdateNewMessageHandlerGroup(restrictWatcher, nil, -3)
	c.AddUpdateNewMessageHandlerGroup(plainTriggerWatcher, nil, -4)
	on("reload", reloadAdminCacheHandler)
	on("join", joinHandler)
	on("link", joinHandler)
	on("authList", authListHandler)
	on("auths", authListHandler)
	on("auth", addAuthHandler)
	on("addAuth", addAuthHandler)
	on("removeAuth", removeAuthHandler)
	on("rmAuth", removeAuthHandler)
	on("unauth", removeAuthHandler)
	on("broadcast", broadcastHandler)
	on("gCast", broadcastHandler)
	on("stop_gcast", cancelBroadcastHandler)
	on("stop_broadcast", cancelBroadcastHandler)
	on("av", activeVcHandler)
	on("active_vc", activeVcHandler)
	on("activevoice", activeVcHandler)
	on("clearass", clearAssistantsHandler)
	on("clearAssistants", clearAssistantsHandler)
	on("leaveAll", leaveAllHandler)
	on("logger", loggerHandler)
	on("privacy", privacyHandler)
	on("autoplay", autoplayHandler)
	register("loop", loopHandler)
	register("pause", pauseHandler)
	register("resume", resumeHandler)
	on("cplist", createPlaylistHandler)
	on("createplaylist", createPlaylistHandler)
	on("deleteplaylist", deletePlaylistHandler)
	register("queue", queueHandler)
	register("seek", seekHandler)
	register("seekback", seekHandler)
	on("sh", shellCommand)
	register("skip", skipHandler)
	register("askip", skipHandler)
	register("stop", stopHandler)
	register("end", stopHandler)
	on("start", startHandler)
	on("help", helpCommandHandler)
	on("ping", pingHandler)
	register("mix", mixHandler)
	register("play", playHandler)
	register("p", playHandler)
	register("fplay", fPlayHandler)
	register("fp", fPlayHandler)
	register("vplay", vPlayHandler)
	register("v", vPlayHandler)
	register("fvplay", fVPlayHandler)
	register("fvp", fVPlayHandler)
	register("remove", removeHandler)
	register("mute", muteHandler)
	register("unmute", unmuteHandler)
	on("settings", settingsHandler)
	on("addtoplaylist", addToPlaylistHandler)
	on("addtoplist", addToPlaylistHandler)
	on("removefromplaylist", removeFromPlaylistHandler)
	on("rmplist", removeFromPlaylistHandler)
	on("plistinfo", playlistInfoHandler)
	on("playlistinfo", playlistInfoHandler)
	on("myplaylists", myPlaylistsHandler)
	on("myplist", myPlaylistsHandler)
	on("stats", statsHandler)

	// MAHI Clone Management, Assistant String, Aliases & Broadcast Commands
	on("clone", cloneCommandHandler)
	on("gitconfig", gitConfigHandler)
	on("gitupload", gitUploadHandler)
	on("gt", gitUploadHandler)
	on("setstring", setStringHandler)
	on("delassistant", delAssistantHandler)
	on("delclone", delCloneHandler)
	on("rmbot", delCloneHandler)
	on("mybots", myBotsHandler)
	on("mybot", myBotsHandler)
	on("myclone", myBotsHandler)
	on("clones", clonesStatsHandler)
	on("cloned", clonesStatsHandler)
	on("totalbots", clonesStatsHandler)
	on("botstats", clonesStatsHandler)
	on("clonedinfo", clonedInfoHandler)
	on("delallclone", delAllClonesHandler)
	on("clonecast", cloneBroadcastHandler)
	on("setthumb", setThumbHandler)
	on("delthumb", delThumbHandler)
	on("nothumb", noThumbHandler)
	on("setinfo", setInfoHandler)
	on("setchannel", setChannelHandler)
	on("setsupport", setSupportHandler)
	on("botinfo", botInfoHandler)

	c.OnUpdateNewCallbackQuery(helpCallbackHandler, callbackquery.Prefix("help_"))
	c.OnUpdateNewCallbackQuery(statsCallbackHandler, callbackquery.Prefix("stats_"))
	c.OnUpdateNewCallbackQuery(playCallbackHandler, callbackquery.Prefix("play_"))
	c.OnUpdateNewCallbackQuery(vcPlayHandler, callbackquery.Prefix("vcplay_"))
	c.OnUpdateNewCallbackQuery(func(client *td.Client, cb *td.UpdateNewCallbackQuery) error {
		return settingsCallbackHandler(client, cb, cancelCleanup)
	}, callbackquery.Prefix("settings_"))
	c.OnUpdateNewCallbackQuery(autoplayCallbackHandler, callbackquery.Equal("autoplay_toggle"))

	c.OnUpdateChatMember(handleParticipant, nil)
	c.OnUpdateNewChat(handleNewChat, nil)
	c.OnUpdateNewMessage(handleVoiceChatMessage, nil)

	_ = c.SetCommands([]td.BotCommand{
		{Command: "start", Description: "Start the bot"},
		{Command: "help", Description: "Open help & commands menu"},
		{Command: "clone", Description: "Clone your own music bot (/clone token)"},
		{Command: "setstring", Description: "Set custom assistant string session"},
		{Command: "delassistant", Description: "Remove custom assistant session"},
		{Command: "delclone", Description: "Delete your clone bot (/delclone bot_id)"},
		{Command: "myclone", Description: "List your cloned bots"},
		{Command: "setthumb", Description: "Set custom player thumbnail"},
		{Command: "delthumb", Description: "Remove custom player thumbnail"},
		{Command: "nothumb", Description: "Toggle player thumbnail ON/OFF"},
		{Command: "setinfo", Description: "Set custom support & channel links"},
		{Command: "play", Description: "Play audio in voice chat"},
		{Command: "vplay", Description: "Play video in voice chat"},
		{Command: "stats", Description: "View bot & database statistics"},
	}, nil)

	c.Logger.Debug("Handlers loaded successfully")
}

// LoadCloneModules registers music and group-management handlers on a clone bot client.
func LoadCloneModules(c *td.Client, cancelCleanup func(int64)) {
	botUser := ""
	if c.Me().Usernames != nil {
		botUser = c.Me().Usernames.EditableUsername
	}
	on := func(name string, handler func(*td.Client, *td.Message) error) {
		c.OnCommand(name, handler)
		if botUser != "" {
			c.OnCommand(name+"@"+botUser, handler)
		}
	}
	register := func(name string, handler func(*td.Client, *td.Message) error) {
		on(name, handler)
		if messaging.SupportsSilence(name) {
			on("s"+name, handler)
		}
	}

	on("vc", vcStatusHandler)
	on("vcstatus", vcStatusHandler)
	on("vclogger", vcLoggerToggleHandler)
	on("approve", approveHandler)
	on("unapprove", unapproveHandler)
	on("approved", approvedListHandler)
	on("lang", settingsHandler)
	on("playmode", settingsHandler)
	on("cmddelete", settingsHandler)
	c.AddUpdateNewMessageHandlerGroup(plainTriggerWatcher, nil, -4)
	on("reload", reloadAdminCacheHandler)
	on("join", joinHandler)
	on("link", joinHandler)
	on("authList", authListHandler)
	on("auths", authListHandler)
	on("auth", addAuthHandler)
	on("addAuth", addAuthHandler)
	on("removeAuth", removeAuthHandler)
	on("rmAuth", removeAuthHandler)
	on("unauth", removeAuthHandler)
	on("autoplay", autoplayHandler)
	register("loop", loopHandler)
	register("pause", pauseHandler)
	register("resume", resumeHandler)
	on("cplist", createPlaylistHandler)
	on("createplaylist", createPlaylistHandler)
	on("deleteplaylist", deletePlaylistHandler)
	register("queue", queueHandler)
	register("seek", seekHandler)
	register("seekback", seekHandler)
	register("skip", skipHandler)
	register("askip", skipHandler)
	register("stop", stopHandler)
	register("end", stopHandler)
	on("start", startHandler)
	on("help", helpCommandHandler)
	on("ping", pingHandler)
	register("mix", mixHandler)
	register("play", playHandler)
	register("p", playHandler)
	register("fplay", fPlayHandler)
	register("fp", fPlayHandler)
	register("vplay", vPlayHandler)
	register("v", vPlayHandler)
	register("fvplay", fVPlayHandler)
	register("fvp", fVPlayHandler)
	register("remove", removeHandler)
	register("mute", muteHandler)
	register("unmute", unmuteHandler)
	on("settings", settingsHandler)
	on("addtoplaylist", addToPlaylistHandler)
	on("addtoplist", addToPlaylistHandler)
	on("removefromplaylist", removeFromPlaylistHandler)
	on("rmplist", removeFromPlaylistHandler)
	on("plistinfo", playlistInfoHandler)
	on("playlistinfo", playlistInfoHandler)
	on("myplaylists", myPlaylistsHandler)
	on("myplist", myPlaylistsHandler)
	on("stats", statsHandler)

	// Clone Bot Redirect (/clone -> @clone_MUSICrobot) & Owner Settings Commands
	on("clone", cloneCommandHandler)
	on("setstring", setStringHandler)
	on("delassistant", delAssistantHandler)
	on("botinfo", botInfoHandler)
	on("setthumb", setThumbHandler)
	on("delthumb", delThumbHandler)
	on("nothumb", noThumbHandler)
	on("setinfo", setInfoHandler)
	on("setchannel", setChannelHandler)
	on("setsupport", setSupportHandler)

	c.OnUpdateNewCallbackQuery(helpCallbackHandler, callbackquery.Prefix("help_"))
	c.OnUpdateNewCallbackQuery(statsCallbackHandler, callbackquery.Prefix("stats_"))
	c.OnUpdateNewCallbackQuery(playCallbackHandler, callbackquery.Prefix("play_"))
	c.OnUpdateNewCallbackQuery(vcPlayHandler, callbackquery.Prefix("vcplay_"))
	c.OnUpdateNewCallbackQuery(func(client *td.Client, cb *td.UpdateNewCallbackQuery) error {
		return settingsCallbackHandler(client, cb, cancelCleanup)
	}, callbackquery.Prefix("settings_"))
	c.OnUpdateNewCallbackQuery(autoplayCallbackHandler, callbackquery.Equal("autoplay_toggle"))

	c.OnUpdateChatMember(handleParticipant, nil)
	c.OnUpdateNewChat(handleNewChat, nil)
	c.OnUpdateNewMessage(handleVoiceChatMessage, nil)

	_ = c.SetCommands([]td.BotCommand{
		{Command: "start", Description: "Start the music bot"},
		{Command: "help", Description: "Open help & commands menu"},
		{Command: "clone", Description: "Clone your own bot via @clone_MUSICrobot"},
		{Command: "setstring", Description: "Set custom assistant string session"},
		{Command: "delassistant", Description: "Remove custom assistant session"},
		{Command: "play", Description: "Play audio in voice chat"},
		{Command: "vplay", Description: "Play video in voice chat"},
		{Command: "skip", Description: "Skip current track"},
		{Command: "stop", Description: "Stop playback & clear queue"},
		{Command: "nothumb", Description: "Toggle player thumbnail ON/OFF"},
		{Command: "setthumb", Description: "Set custom player thumbnail"},
		{Command: "delthumb", Description: "Remove custom player thumbnail"},
		{Command: "setinfo", Description: "Set custom support & channel links"},
		{Command: "stats", Description: "View bot & database statistics"},
	}, nil)
}
