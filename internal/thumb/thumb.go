// Package thumb renders the neon "glass" now-playing card by calling
// thumb/render.py (Python + Pillow). Main bot and every clone use it.
package thumb

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"time"
)

// Dir is where generated cards are stored (served by the web server at /thumb/).
const Dir = "thumbs"

// Footer is the text printed at the bottom of every card.
const Footer = "Made By @NotyAlexx"

var (
	safeRe = regexp.MustCompile(`[^a-zA-Z0-9_-]`)
	sem    = make(chan struct{}, 2) // at most 2 renders at the same time
)

func scriptPath() string {
	if p := os.Getenv("THUMB_SCRIPT"); p != "" {
		return p
	}
	return filepath.Join("thumb", "render.py")
}

// Init creates the thumbs directory and removes old cards in the background.
func Init() {
	_ = os.MkdirAll(Dir, 0o755)
	go func() {
		for {
			cutoff := time.Now().Add(-24 * time.Hour)
			entries, _ := os.ReadDir(Dir)
			for _, e := range entries {
				if e.IsDir() || e.Name() == ".last_theme" {
					continue
				}
				if info, err := e.Info(); err == nil && info.ModTime().Before(cutoff) {
					_ = os.Remove(filepath.Join(Dir, e.Name()))
				}
			}
			time.Sleep(30 * time.Minute)
		}
	}()
}

func download(url, dest string) error {
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("cover download status %d", resp.StatusCode)
	}
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, io.LimitReader(resp.Body, 10<<20))
	return err
}

// Generate renders a card and returns its file name inside Dir.
func Generate(trackID, title, channel, views, duration, coverURL, botName string) (string, error) {
	id := safeRe.ReplaceAllString(trackID, "_")
	if id == "" {
		return "", errors.New("empty track id")
	}
	if len(id) > 80 {
		id = id[:80]
	}
	name := id + ".png"
	out := filepath.Join(Dir, name)
	if _, err := os.Stat(out); err == nil {
		return name, nil
	}
	if err := os.MkdirAll(Dir, 0o755); err != nil {
		return "", err
	}

	sem <- struct{}{}
	defer func() { <-sem }()

	cover := ""
	if coverURL != "" {
		cover = filepath.Join(Dir, id+"_cover.jpg")
		if err := download(coverURL, cover); err != nil {
			cover = ""
		} else {
			defer os.Remove(cover)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	args := []string{scriptPath(),
		"--title", title,
		"--channel", channel,
		"--views", views,
		"--duration", duration,
		"--bot-name", botName,
		"--footer", Footer,
		"--out", out,
	}
	if cover != "" {
		args = append(args, "--cover", cover)
	}
	cmd := exec.CommandContext(ctx, "python3", args...)
	if outb, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("thumbnail render failed: %v: %s", err, string(outb))
	}
	return name, nil
}
