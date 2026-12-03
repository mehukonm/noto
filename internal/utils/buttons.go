package utils

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"istkharmusic/internal/config"

	"github.com/AshokShau/gotdbot"
)

func cb(text, data string, style gotdbot.ButtonStyle) gotdbot.InlineKeyboardButton {
	return gotdbot.InlineKeyboardButton{
		Text: Fancy(text),
		Type: &gotdbot.InlineKeyboardButtonTypeCallback{
			Data: []byte(data),
		},
		Style: style,
	}
}

func url(text, link string, style gotdbot.ButtonStyle) gotdbot.InlineKeyboardButton {
	return gotdbot.InlineKeyboardButton{
		Text: Fancy(text),
		Type: &gotdbot.InlineKeyboardButtonTypeUrl{
			Url: link,
		},
		Style: style,
	}
}

func blueStyle() gotdbot.ButtonStyle {
	return gotdbot.ButtonStylePrimary{}
}

var CloseBtn = cb("✖ "+SC("close")+" ✖", "vcplay_close", gotdbot.ButtonStyleDanger{})
var HomeBtn = cb(SC("home"), "help_back", gotdbot.ButtonStylePrimary{})
var HelpBtn = cb(SC("help & commands"), "help_all", gotdbot.ButtonStylePrimary{})
var UserBtn = cb("Users", "help_user", gotdbot.ButtonStylePrimary{})
var AdminBtn = cb("Admins", "help_admin", gotdbot.ButtonStylePrimary{})
var OwnerBtn = cb("Owner", "help_owner", gotdbot.ButtonStylePrimary{})
var DevsBtn = cb("Devs", "help_devs", gotdbot.ButtonStylePrimary{})
var PlaylistBtn = cb("Playlist", "help_playlist", gotdbot.ButtonStylePrimary{})
var AutoplayBtn = cb("Autoplay", "help_autoplay", gotdbot.ButtonStylePrimary{})

var channelBtn = url(SC("updates"), config.SupportChannel, gotdbot.ButtonStylePrimary{})
var groupBtn = url(SC("support"), config.SupportGroup, gotdbot.ButtonStylePrimary{})

func SupportKeyboard() *gotdbot.ReplyMarkupInlineKeyboard {
	return &gotdbot.ReplyMarkupInlineKeyboard{
		Rows: [][]gotdbot.InlineKeyboardButton{
			{channelBtn, groupBtn},
			{CloseBtn},
		},
	}
}

func SupportBtn() *gotdbot.ReplyMarkupInlineKeyboard {
	return &gotdbot.ReplyMarkupInlineKeyboard{
		Rows: [][]gotdbot.InlineKeyboardButton{
			{channelBtn, groupBtn},
		},
	}
}

func GoAndCloneMarkup() *gotdbot.ReplyMarkupInlineKeyboard {
	return &gotdbot.ReplyMarkupInlineKeyboard{
		Rows: [][]gotdbot.InlineKeyboardButton{
			{url(SC("go and clone"), "https://t.me/clone_MUSICrobot", gotdbot.ButtonStylePrimary{})},
		},
	}
}

func StatsMainKeyboard() *gotdbot.ReplyMarkupInlineKeyboard {
	return &gotdbot.ReplyMarkupInlineKeyboard{
		Rows: [][]gotdbot.InlineKeyboardButton{
			{
				cb("📚 "+SC("general"), "stats_general", gotdbot.ButtonStylePrimary{}),
				cb("📊 "+SC("overall"), "stats_overall", gotdbot.ButtonStylePrimary{}),
			},
			{CloseBtn},
		},
	}
}

func StatsBackKeyboard() *gotdbot.ReplyMarkupInlineKeyboard {
	return &gotdbot.ReplyMarkupInlineKeyboard{
		Rows: [][]gotdbot.InlineKeyboardButton{
			{
				cb("🔙 "+SC("back")+" 🔙", "stats_main", gotdbot.ButtonStylePrimary{}),
				CloseBtn,
			},
		},
	}
}

func SettingsKeyboard(playMode, adminMode string, cmdDelete bool, language string, autoplay bool) *gotdbot.ReplyMarkupInlineKeyboard {
	playText := "Everyone"
	if playMode == Admins {
		playText = "Admins"
	}

	deleteText := "False"
	if cmdDelete {
		deleteText = "True"
	}

	adminText := "Everyone"
	if adminMode == Admins {
		adminText = "Admins"
	}

	langText := "English"
	if language != "en" && language != "" {
		langText = language
	}

	autoplayText := "Disabled"
	if autoplay {
		autoplayText = "Enabled"
	}

	return &gotdbot.ReplyMarkupInlineKeyboard{
		Rows: [][]gotdbot.InlineKeyboardButton{
			{
				cb("Play Mode ➜", "settings_main", gotdbot.ButtonStylePrimary{}),
				cb(playText, "settings_play", gotdbot.ButtonStylePrimary{}),
			},
			{
				cb("Command Delete ➜", "settings_main", gotdbot.ButtonStylePrimary{}),
				cb(deleteText, "settings_delete", gotdbot.ButtonStylePrimary{}),
			},
			{
				cb("Admin Mode ➜", "settings_main", gotdbot.ButtonStylePrimary{}),
				cb(adminText, "settings_admin", gotdbot.ButtonStylePrimary{}),
			},
			{
				cb("Autoplay ➜", "settings_main", gotdbot.ButtonStylePrimary{}),
				cb(autoplayText, "settings_autoplay", gotdbot.ButtonStylePrimary{}),
			},
			{
				cb("Language ➜", "settings_main", gotdbot.ButtonStylePrimary{}),
				cb(langText, "settings_lang", gotdbot.ButtonStylePrimary{}),
			},
			{CloseBtn},
		},
	}
}

func hb(label, data string) gotdbot.InlineKeyboardButton {
	return cb(SC(label), data, blueStyle())
}

func HelpMenuKeyboardFor(isMainBot, isCloneOwner bool) *gotdbot.ReplyMarkupInlineKeyboard {
	rows := [][]gotdbot.InlineKeyboardButton{
		{hb("admin", "help_admin"), hb("auth", "help_auth"), hb("b-cast", "help_bcast")},
		{hb("play", "help_play"), hb("sudo", "help_sudoers"), hb("restrict", "help_restrictor")},
		{hb("thumbnail", "help_thumb"), hb("start", "help_ping"), hb("autoplay", "help_autoplay")},
		{hb("playlist", "help_playlist"), hb("vc-logs", "help_vclogger"), hb("inline", "help_inline")},
	}
	if isMainBot {
		rows = append(rows, []gotdbot.InlineKeyboardButton{
			cb(SC("clone feature"), "help_clone", gotdbot.ButtonStylePrimary{}),
			cb("←", "help_back", gotdbot.ButtonStylePrimary{}),
		})
	} else if isCloneOwner {
		rows = append(rows, []gotdbot.InlineKeyboardButton{
			cb(SC("clone settings"), "help_cset_main", gotdbot.ButtonStylePrimary{}),
			cb("←", "help_back", gotdbot.ButtonStylePrimary{}),
		})
	} else {
		rows = append(rows, []gotdbot.InlineKeyboardButton{
			cb("←", "help_back", gotdbot.ButtonStylePrimary{}),
		})
	}
	return &gotdbot.ReplyMarkupInlineKeyboard{Rows: rows}
}

func HelpMenuKeyboard() *gotdbot.ReplyMarkupInlineKeyboard {
	return HelpMenuKeyboardFor(true, false)
}

func CloneSettingsMenuKeyboard() *gotdbot.ReplyMarkupInlineKeyboard {
	return &gotdbot.ReplyMarkupInlineKeyboard{
		Rows: [][]gotdbot.InlineKeyboardButton{
			{cb(SC("manage"), "help_cset_manage", gotdbot.ButtonStylePrimary{})},
			{cb(SC("start"), "help_cset_start", gotdbot.ButtonStylePrimary{}), cb(SC("ping"), "help_cset_ping", gotdbot.ButtonStylePrimary{})},
			{cb(SC("play mode"), "help_cset_play", gotdbot.ButtonStylePrimary{}), cb(SC("logger"), "help_cset_logger", gotdbot.ButtonStylePrimary{})},
			{cb(SC("buttons & rename"), "help_cset_buttons", gotdbot.ButtonStylePrimary{})},
			{cb("🔙 "+SC("back")+" 🔙", "help_all", gotdbot.ButtonStylePrimary{})},
		},
	}
}

func BackCloneSettingsKeyboard() *gotdbot.ReplyMarkupInlineKeyboard {
	return &gotdbot.ReplyMarkupInlineKeyboard{
		Rows: [][]gotdbot.InlineKeyboardButton{
			{cb("🔙 "+SC("back")+" 🔙", "help_cset_main", gotdbot.ButtonStylePrimary{})},
		},
	}
}

func BackHelpMenuKeyboard() *gotdbot.ReplyMarkupInlineKeyboard {
	return &gotdbot.ReplyMarkupInlineKeyboard{
		Rows: [][]gotdbot.InlineKeyboardButton{
			{cb("🔙 "+SC("back")+" 🔙", "help_all", gotdbot.ButtonStylePrimary{})},
		},
	}
}

func ControlButtons(mode string) *gotdbot.ReplyMarkupInlineKeyboard {
	skipBtn := cb("‣‣I", "play_skip", gotdbot.ButtonStylePrimary{})
	stopBtn := cb("▢", "play_stop", gotdbot.ButtonStyleDanger{})
	pauseBtn := cb("II", "play_pause", gotdbot.ButtonStylePrimary{})
	resumeBtn := cb("▷", "play_resume", gotdbot.ButtonStylePrimary{})
	muteBtn := cb("🔇", "play_mute", gotdbot.ButtonStylePrimary{})
	unmuteBtn := cb("🔊", "play_unmute", gotdbot.ButtonStylePrimary{})
	addToPlaylistBtn := cb("➕", "play_add_to_list", gotdbot.ButtonStylePrimary{})

	switch mode {
	case "play":
		return &gotdbot.ReplyMarkupInlineKeyboard{
			Rows: [][]gotdbot.InlineKeyboardButton{
				{skipBtn, stopBtn, pauseBtn},
				{addToPlaylistBtn, CloseBtn},
			},
		}
	case "pause":
		return &gotdbot.ReplyMarkupInlineKeyboard{
			Rows: [][]gotdbot.InlineKeyboardButton{
				{skipBtn, stopBtn, resumeBtn},
				{CloseBtn},
			},
		}
	case "resume":
		return &gotdbot.ReplyMarkupInlineKeyboard{
			Rows: [][]gotdbot.InlineKeyboardButton{
				{skipBtn, stopBtn, pauseBtn},
				{CloseBtn},
			},
		}
	case "mute":
		return &gotdbot.ReplyMarkupInlineKeyboard{
			Rows: [][]gotdbot.InlineKeyboardButton{
				{skipBtn, stopBtn, unmuteBtn},
				{CloseBtn},
			},
		}
	case "unmute":
		return &gotdbot.ReplyMarkupInlineKeyboard{
			Rows: [][]gotdbot.InlineKeyboardButton{
				{skipBtn, stopBtn, muteBtn},
				{CloseBtn},
			},
		}
	default:
		return &gotdbot.ReplyMarkupInlineKeyboard{
			Rows: [][]gotdbot.InlineKeyboardButton{
				{CloseBtn},
			},
		}
	}
}

func AddMeMarkup(username string) *gotdbot.ReplyMarkupInlineKeyboard {
	addMeBtn := url(
		"✚ "+SC("add me to your chat")+" ✚",
		fmt.Sprintf("https://t.me/%s?startgroup=true", username),
		gotdbot.ButtonStylePrimary{},
	)

	return &gotdbot.ReplyMarkupInlineKeyboard{
		Rows: [][]gotdbot.InlineKeyboardButton{
			{addMeBtn},
			{HelpBtn},
			{channelBtn, groupBtn},
		},
	}
}

func PlayNowButton(trackID string) gotdbot.InlineKeyboardButton {
	return cb(SC("play now"), PlayNowCallbackData(trackID), gotdbot.ButtonStylePrimary{})
}

func QueueMarkup(trackID string) *gotdbot.ReplyMarkupInlineKeyboard {
	return &gotdbot.ReplyMarkupInlineKeyboard{
		Rows: [][]gotdbot.InlineKeyboardButton{
			{PlayNowButton(trackID), CloseBtn},
		},
	}
}

func PlayNowCallbackData(trackID string) string {
	data := "play_now_" + trackID
	if len(data) <= 64 {
		return data
	}
	hash := sha256.Sum256([]byte(trackID))
	return "play_now_hash_" + base64.RawURLEncoding.EncodeToString(hash[:])
}
