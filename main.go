package main

/*
#cgo linux LDFLAGS: -L . -lntgcalls -lm -lz -lresolv
#cgo darwin LDFLAGS: -L . -lntgcalls -lc++ -lz -lbz2 -liconv -framework AVFoundation -framework AudioToolbox -framework CoreAudio -framework QuartzCore -framework CoreMedia -framework VideoToolbox -framework AppKit -framework Metal -framework MetalKit -framework OpenGL -framework IOSurface -framework ScreenCaptureKit

#cgo windows LDFLAGS: -L. -lntgcalls
#include "ntgcalls/ntgcalls.h"
#include "glibc_compatibility.h"
*/
import "C"
import (
	"context"
	"fmt"
	"istkharmusic/internal/bot"
	"istkharmusic/internal/calls"
	"istkharmusic/internal/cleanup"
	"istkharmusic/internal/config"
	"istkharmusic/internal/db"
	"istkharmusic/internal/disk"
	"istkharmusic/internal/downloader"
	"istkharmusic/internal/thumb"
	"istkharmusic/internal/web"
	"istkharmusic/ntgcalls"
	_ "net/http/pprof"
	"os"
	"path/filepath"
	"time"

	"github.com/AshokShau/gotdbot"
)

//go:generate go run github.com/AshokShau/gotdbot/scripts/tools

func main() {
	thumb.Init()
	web.Start(config.Port)
	if err := config.LoadEnv(); err != nil {
		panic(err)
	}

	downloadsDir, err := filepath.Abs(config.DownloadsDir)
	if err != nil {
		panic(err)
	}
	diskContext, stopDisk := context.WithCancel(context.Background())
	defer stopDisk()
	disk.Start(diskContext, downloadsDir)

	if err := db.InitDatabase(); err != nil {
		panic("failed to connect database: " + err.Error())
	}

	tdDir := "td"
	_ = os.RemoveAll(tdDir)
	manager := gotdbot.NewClientManager("")
	clientConfig := gotdbot.DefaultClientConfig()
	clientConfig.AutoRetry = &gotdbot.AutoRetry{
		ChatNotFound: true,
		MaxFloodWait: 5 * time.Second,
	}

	clientConfig.DatabaseDirectory = tdDir
	clientConfig.ParseMode = gotdbot.ParseModeHTML
	clientConfig.FilesDirectory = filepath.Join(downloadsDir, "main")
	client, err := manager.RegisterClient(config.ApiId, config.ApiHash, config.Token, clientConfig)
	if err != nil {
		panic("failed to register client: " + err.Error())
	}

	if config.DlBotToken != "" {
		dlClientConfig := gotdbot.DefaultClientConfig()
		dlClientConfig.AutoRetry = &gotdbot.AutoRetry{
			ChatNotFound: true,
		}

		dlClientConfig.DatabaseDirectory = tdDir + "_dl"
		dlClientConfig.FilesDirectory = filepath.Join(downloadsDir, "dl")
		_ = os.RemoveAll(dlClientConfig.DatabaseDirectory)

		dlClient, err := manager.RegisterClient(config.ApiId, config.ApiHash, config.DlBotToken, dlClientConfig)
		if err != nil {
			client.Logger.Warnf("failed to register dl client: %s", err.Error())
			downloader.DlBot = client
		} else {
			downloader.DlBot = dlClient
			dlClient.Logger.Infof("dl client registered")
		}
	}

	calls.SetLogger(client.Logger)

	for i, session := range config.SessionStrings {
		err = calls.Calls.StartClient(config.ApiId, config.ApiHash, session, fmt.Sprintf("_%d", i))
		if err != nil {
			panic("failed to start client: " + err.Error())
		}
	}

	calls.MainBot = client
	calls.Calls.RegisterHandlers(client)
	cleanupScheduler, stopCleanup := cleanup.Start(client)
	defer stopCleanup()
	bot.LoadModules(client, cleanupScheduler.CancelChat)

	// Start MAHI Multi-Clone Manager
	bot.InitCloneManager(manager, downloadsDir, cleanupScheduler.CancelChat)
	go bot.StartAllClones()

	bot.StartPromoScheduler(client)
	msg := fmt.Sprintf("Bot started\nNtgCalls %s", ntgcalls.Version())
	client.Logger.Info(msg)
	if config.LoggerId == 0 {
		client.Logger.Warn("LOGGER_ID is not set, logger group messages are disabled")
	} else if _, err := client.SendMessage(config.LoggerId, msg, nil); err != nil {
		client.Logger.Error("cannot send to LOGGER_ID, check the id and that the bot is a member/admin of the logger group", "logger_id", config.LoggerId, "error", err)
	}
	manager.Idle()
	client.Logger.Info("The bot is shutting down...")
	calls.Calls.StopAllClients()
	_ = os.RemoveAll(config.DownloadsDir)
}
