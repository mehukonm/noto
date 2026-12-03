/*
  * IstkharMusic - Telegram Music Bot (by TEAM-ISTKHAR)
 *  Copyright (c) 2025-2026 Ashok Shau
 *
 *  Licensed under GNU GPL v3
 *  See https://github.com/TEAM-ISTKHAR/IstkharMusic
 */

package bot

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"istkharmusic/internal/config"
	"istkharmusic/internal/db"
	"istkharmusic/internal/utils"

	td "github.com/AshokShau/gotdbot"
	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/mem"
	"github.com/shirou/gopsutil/v3/process"
)

type AppStats struct {
	Uptime     string
	Goroutines int
	GoVersion  string

	AppMemUsed string
	AppHeap    string
	GCCount    uint32
	GCPause    string

	MemLimit  string
	DiskUsed  string
	DiskTotal string

	SystemCPU string
	AppCPU    string

	SystemMemUsed  string
	SystemMemTotal string
	CPUCores       int
}

func humanBytes(bytes uint64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.2f %ciB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

func readContainerMemLimit() uint64 {
	if data, err := os.ReadFile("/sys/fs/cgroup/memory.max"); err == nil {
		val := strings.TrimSpace(string(data))
		if val != "max" {
			if v, err := strconv.ParseUint(val, 10, 64); err == nil {
				return v
			}
		}
	}

	if data, err := os.ReadFile("/sys/fs/cgroup/memory/memory.limit_in_bytes"); err == nil {
		if v, err := strconv.ParseUint(strings.TrimSpace(string(data)), 10, 64); err == nil && v < (1<<60) {
			return v
		}
	}
	return 0
}

func diskUsage(path string) (used, total string) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return "N/A", "N/A"
	}

	totalBytes := stat.Blocks * uint64(stat.Bsize)
	freeBytes := stat.Bfree * uint64(stat.Bsize)
	usedBytes := totalBytes - freeBytes

	return humanBytes(usedBytes), humanBytes(totalBytes)
}

func systemMemoryStats() (used, total string) {
	v, err := mem.VirtualMemory()
	if err != nil {
		return "N/A", "N/A"
	}
	return humanBytes(v.Used), humanBytes(v.Total)
}

func appMemoryStats() (used, heap string, gc uint32, pause string) {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)

	return humanBytes(ms.Alloc),
		humanBytes(ms.HeapAlloc),
		ms.NumGC,
		(time.Duration(ms.PauseTotalNs) * time.Nanosecond).String()
}

func systemCPUPercent() string {
	p, err := cpu.Percent(500*time.Millisecond, false)
	if err != nil || len(p) == 0 {
		return "N/A"
	}
	return fmt.Sprintf("%.2f%%", p[0])
}

func appCPUPercent() string {
	p, err := process.NewProcess(int32(os.Getpid()))
	if err != nil {
		return "N/A"
	}

	v, err := p.CPUPercent()
	if err != nil {
		return "N/A"
	}

	return fmt.Sprintf("%.2f%%", v)
}

func gatherAppStats() *AppStats {
	memUsed, heap, gcCount, gcPause := appMemoryStats()
	sysMemUsed, sysMemTotal := systemMemoryStats()

	root := "/"
	if runtime.GOOS == "windows" {
		root = "C:\\"
	}

	dUsed, dTotal := diskUsage(root)

	stats := &AppStats{
		Uptime:     time.Since(startTime).Round(time.Second).String(),
		Goroutines: runtime.NumGoroutine(),
		GoVersion:  runtime.Version(),

		AppMemUsed: memUsed,
		AppHeap:    heap,
		GCCount:    gcCount,
		GCPause:    gcPause,

		DiskUsed:  dUsed,
		DiskTotal: dTotal,

		SystemCPU:      systemCPUPercent(),
		AppCPU:         appCPUPercent(),
		SystemMemUsed:  sysMemUsed,
		SystemMemTotal: sysMemTotal,
		CPUCores:       runtime.NumCPU(),
	}

	if limit := readContainerMemLimit(); limit > 0 {
		stats.MemLimit = humanBytes(limit)
	}

	return stats
}

func botStatsLink(c *td.Client) string {
	me := c.Me()
	if me == nil {
		return "<b>Music Bot</b>"
	}
	uname := ""
	if me.Usernames != nil {
		uname = me.Usernames.EditableUsername
	}
	return clickableBotName(me.FirstName, uname)
}

func statsMainHTML(c *td.Client) string {
	return fmt.Sprintf(
		`<img src="%s"/>📸 <b>%s %s.</b>`,
		config.Img(""),
		utils.SC("click on the buttons below to check the stats of"),
		botStatsLink(c),
	)
}

func statsGeneralHTML(c *td.Client) string {
	chats, _ := db.Instance.GetAllChats()
	users, _ := db.Instance.GetAllUsers()
	clones, _ := db.Instance.GetAllClones()

	return fmt.Sprintf(
		`<img src="%s"/>📊 <b>%s %s :</b><br><br>`+
			`🤖 <b>%s :</b> <code>1</code><br>`+
			`💬 <b>%s :</b> <code>%d</code><br>`+
			`👥 <b>%s :</b> <code>%d</code><br>`+
			`🧬 <b>%s :</b> <code>%d</code> (<code>%d</code> running)<br>`+
			`📦 <b>%s :</b> <code>41</code><br>`+
			`⏱ <b>%s :</b> <code>%s</code>`,
		config.Img(""),
		botStatsLink(c),
		utils.SC("stats and information"),
		utils.SC("assistants"),
		utils.SC("chats"), len(chats),
		utils.SC("users"), len(users),
		utils.SC("cloned bots"), len(clones), RunningClonesCount(),
		utils.SC("modules"),
		utils.SC("uptime"), time.Since(startTime).Round(time.Second).String(),
	)
}

func statsOverallHTML(c *td.Client) string {
	stats := gatherAppStats()
	chats, _ := db.Instance.GetAllChats()
	users, _ := db.Instance.GetAllUsers()

	appRam := stats.AppMemUsed
	if stats.MemLimit != "" {
		appRam = fmt.Sprintf("%s / %s", stats.AppMemUsed, stats.MemLimit)
	}

	return fmt.Sprintf(
		`<img src="%s"/>🖥 <b>%s %s :</b><br><br>`+
			`📦 <b>%s :</b> <code>41</code><br>`+
			`💻 <b>%s :</b> <code>%s</code><br>`+
			`💾 <b>%s :</b> <code>%s / %s</code><br>`+
			`⚙️ <b>%s :</b> <code>%d cores (%s)</code><br>`+
			`🐹 <b>%s :</b> <code>%s</code><br>`+
			`📊 <b>%s :</b> <code>%s</code><br>`+
			`💿 <b>%s :</b> <code>%s / %s</code><br><br>`+
			`💬 <b>%s :</b> <code>%d</code><br>`+
			`👥 <b>%s :</b> <code>%d</code><br>`+
			`🧵 <b>%s :</b> <code>%d</code>`,
		config.Img(""),
		botStatsLink(c),
		utils.SC("stats and information"),
		utils.SC("modules"),
		utils.SC("platform"), runtime.GOOS,
		utils.SC("system ram"), stats.SystemMemUsed, stats.SystemMemTotal,
		utils.SC("cpu"), stats.CPUCores, stats.SystemCPU,
		utils.SC("go version"), stats.GoVersion,
		utils.SC("bot ram"), appRam,
		utils.SC("storage"), stats.DiskUsed, stats.DiskTotal,
		utils.SC("served chats"), len(chats),
		utils.SC("served users"), len(users),
		utils.SC("goroutines"), stats.Goroutines,
	)
}

func statsHandler(c *td.Client, m *td.Message) error {
	deleteCmd(c, m)

	if !isDev(c, m) {
		return td.EndGroups
	}

	rich := &td.InputRichMessage{Source: &td.RichMessageSourceHtml{Text: statsMainHTML(c)}}
	if _, err := m.ReplyRichMessage(c, rich, &td.SendMessageOpts{ReplyMarkup: utils.StatsMainKeyboard()}); err != nil {
		_, err2 := m.ReplyText(c, statsGeneralHTML(c), &td.SendMessageOpts{ParseMode: "HTML", ReplyMarkup: utils.StatsBackKeyboard()})
		return err2
	}
	return nil
}

func statsCallbackHandler(c *td.Client, cb *td.UpdateNewCallbackQuery) error {
	data := cb.DataString()
	edit := func(text string, markup *td.ReplyMarkupInlineKeyboard) {
		rich := &td.InputRichMessage{Source: &td.RichMessageSourceHtml{Text: text}}
		_, _ = c.EditRichMessage(cb.ChatId, cb.MessageId, rich, &td.EditRichMessageOpts{ReplyMarkup: markup})
	}

	switch data {
	case "stats_main":
		_ = cb.Answer(c, "Stats Menu", nil)
		edit(statsMainHTML(c), utils.StatsMainKeyboard())
	case "stats_general":
		_ = cb.Answer(c, "General Stats", nil)
		edit(statsGeneralHTML(c), utils.StatsBackKeyboard())
	case "stats_overall":
		_ = cb.Answer(c, "Overall Stats", nil)
		edit(statsOverallHTML(c), utils.StatsBackKeyboard())
	}
	return nil
}
