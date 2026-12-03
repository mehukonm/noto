package downloader

import (
	"context"
	"errors"
	"fmt"
	"istkharmusic/internal/utils"
	"strings"
)

func GetRecommendations(ctx context.Context, targetURL string, limit int) ([]utils.GetUrlTrack, error) {
	if limit <= 0 {
		limit = 15
	}

	urlToUse := strings.TrimSpace(targetURL)
	if urlToUse == "" {
		return nil, errors.New("no track URL or query provided for recommendations")
	}

	if len(urlToUse) == 11 && !strings.ContainsAny(urlToUse, " /?:") {
		urlToUse = "https://www.youtube.com/watch?v=" + urlToUse
	}
	seedID := extractVideoID(urlToUse)
	seedTitle := ""

	if !strings.HasPrefix(strings.ToLower(urlToUse), "http://") && !strings.HasPrefix(strings.ToLower(urlToUse), "https://") {
		seedTitle = urlToUse
		matches, err := searchYouTube(urlToUse, 1, ctx)
		if err != nil {
			return nil, fmt.Errorf("find recommendation seed: %w", err)
		}
		if len(matches) == 0 {
			return nil, errors.New("no matching track found for recommendations")
		}
		urlToUse = matches[0].Url
		seedID = matches[0].Id
		seedTitle = matches[0].Title
	}

	wrapper := NewDlWrapper(urlToUse)
	recTracks, err := wrapper.GetRecommendations(ctx, urlToUse)

	var rawResults []utils.GetUrlTrack
	if err == nil && recTracks != nil && len(recTracks.Results) > 0 {
		rawResults = recTracks.Results
	} else if riteshReady() {
		if seedTitle == "" && seedID != "" {
			if title, oerr := getYouTubeTitleFromOEmbed(seedID); oerr == nil {
				seedTitle = title
			}
		}
		if seedTitle != "" {
			if apiTracks, aerr := riteshSearch(seedTitle+" song", limit+5); aerr == nil {
				rawResults = apiTracks
			}
		}
	}

	if len(rawResults) == 0 {
		if err != nil {
			return nil, err
		}
		return nil, errors.New("no recommendation tracks found")
	}

	seen := make(map[string]bool)
	var uniqueTracks []utils.GetUrlTrack
	for _, track := range rawResults {
		if track.Url == urlToUse || (seedID != "" && track.Id == seedID) {
			continue
		}
		key := track.Id
		if key == "" {
			key = track.Url
		}
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		uniqueTracks = append(uniqueTracks, track)
		if len(uniqueTracks) >= limit {
			break
		}
	}

	if len(uniqueTracks) == 0 {
		return nil, errors.New("no unique recommendation tracks found")
	}

	return uniqueTracks, nil
}
