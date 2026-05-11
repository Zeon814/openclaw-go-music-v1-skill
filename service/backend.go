package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type song struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Artist   string `json:"artist"`
	Album    string `json:"album"`
	Source   string `json:"source"`
	Duration int    `json:"duration"`
	Link     string `json:"link"`
	Score    int    `json:"score,omitempty"`
}

type apiSearchResponse struct {
	Data struct {
		Songs []song `json:"songs"`
	} `json:"data"`
}

type apiURLResponse struct {
	Data struct {
		URL string `json:"url"`
	} `json:"data"`
}

type apiInspectResponse struct {
	Bitrate string `json:"bitrate"`
	Size    string `json:"size"`
	URL     string `json:"url"`
	Valid   bool   `json:"valid"`
}

type apiSwitchResponse struct {
	Data struct {
		ID     string `json:"id"`
		Source string `json:"source"`
	} `json:"data"`
}

func backendBaseURL() string {
	return getenv("OPENCLAW_GO_MUSIC_BACKEND", "http://127.0.0.1:8080")
}

func searchSongs(query string) ([]song, error) {
	endpoint := fmt.Sprintf("%s/api/v1/music/search?q=%s&type=song", backendBaseURL(), url.QueryEscape(query))
	var resp apiSearchResponse
	if err := getJSON(endpoint, &resp); err != nil {
		return nil, err
	}

	results := resp.Data.Songs
	for i := range results {
		results[i].Score = scoreSong(results[i], query)
	}

	sort.SliceStable(results, func(i, j int) bool {
		return results[i].Score > results[j].Score
	})

	if len(results) > 5 {
		results = results[:5]
	}
	return results, nil
}

func getPlayback(songID, source, name, artist string) (map[string]any, error) {
	candidate, err := fetchPlaybackCandidate(songID, source)
	if err != nil {
		return nil, err
	}

	switched := false
	if !candidate["direct_url_valid"].(bool) && name != "" && artist != "" {
		switchURL := fmt.Sprintf(
			"%s/api/v1/music/switch?name=%s&artist=%s&source=%s",
			backendBaseURL(),
			url.QueryEscape(name),
			url.QueryEscape(artist),
			url.QueryEscape(source),
		)
		var switchResp apiSwitchResponse
		if err := getJSON(switchURL, &switchResp); err == nil && switchResp.Data.ID != "" && switchResp.Data.Source != "" {
			if next, err := fetchPlaybackCandidate(switchResp.Data.ID, switchResp.Data.Source); err == nil {
				candidate = next
				candidate["requested_id"] = songID
				candidate["requested_source"] = source
				switched = true
			}
		}
	}

	candidate["switched"] = switched
	candidate["playable"] = true
	return candidate, nil
}

func fetchPlaybackCandidate(songID, source string) (map[string]any, error) {
	urlURL := fmt.Sprintf("%s/api/v1/music/url?id=%s&source=%s", backendBaseURL(), url.QueryEscape(songID), url.QueryEscape(source))
	inspectURL := fmt.Sprintf("%s/api/v1/music/inspect?id=%s&source=%s", backendBaseURL(), url.QueryEscape(songID), url.QueryEscape(source))
	streamURL := fmt.Sprintf("%s/api/v1/music/stream?id=%s&source=%s", backendBaseURL(), url.QueryEscape(songID), url.QueryEscape(source))

	var urlResp apiURLResponse
	if err := getJSON(urlURL, &urlResp); err != nil {
		return nil, err
	}

	var inspectResp apiInspectResponse
	if err := getJSON(inspectURL, &inspectResp); err != nil {
		return nil, err
	}

	return map[string]any{
		"id":               songID,
		"source":           source,
		"stream_url":       streamURL,
		"direct_url":       urlResp.Data.URL,
		"direct_url_valid": inspectResp.Valid,
		"size":             inspectResp.Size,
		"bitrate":          inspectResp.Bitrate,
	}, nil
}

func downloadSong(songID, source, name, artist, outDir string) (map[string]any, error) {
	if outDir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		outDir = filepath.Join(cwd, "downloads")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}

	fileName := fmt.Sprintf("%s-%s.mp3", source, songID)
	outFile := filepath.Join(outDir, fileName)
	finalID := songID
	finalSource := source
	streamURL := fmt.Sprintf("%s/api/v1/music/stream?id=%s&source=%s", backendBaseURL(), url.QueryEscape(finalID), url.QueryEscape(finalSource))

	resp, err := streamRequest(streamURL)
	if err != nil && name != "" && artist != "" {
		switchURL := fmt.Sprintf(
			"%s/api/v1/music/switch?name=%s&artist=%s&source=%s",
			backendBaseURL(),
			url.QueryEscape(name),
			url.QueryEscape(artist),
			url.QueryEscape(source),
		)
		var switchResp apiSwitchResponse
		if switchErr := getJSON(switchURL, &switchResp); switchErr == nil && switchResp.Data.ID != "" && switchResp.Data.Source != "" {
			finalID = switchResp.Data.ID
			finalSource = switchResp.Data.Source
			streamURL = fmt.Sprintf("%s/api/v1/music/stream?id=%s&source=%s", backendBaseURL(), url.QueryEscape(finalID), url.QueryEscape(finalSource))
			resp, err = streamRequest(streamURL)
		}
	}
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	file, err := os.Create(outFile)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	size, err := io.Copy(file, resp.Body)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"path":   outFile,
		"size":   size,
		"source": finalSource,
		"id":     finalID,
	}, nil
}

func streamRequest(streamURL string) (*http.Response, error) {
	client := &http.Client{Timeout: 90 * time.Second}
	resp, err := client.Get(streamURL)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, fmt.Errorf("backend download failed: %s %s", resp.Status, string(body))
	}
	return resp, nil
}

func getJSON(endpoint string, target any) error {
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Get(endpoint)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("backend request failed: %s %s", resp.Status, string(body))
	}

	bytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	text := string(bytes)
	decoder := json.NewDecoder(strings.NewReader(text))
	return decoder.Decode(target)
}

func scoreSong(s song, query string) int {
	score := 0
	name := strings.ToLower(strings.TrimSpace(s.Name))
	artist := strings.ToLower(strings.TrimSpace(s.Artist))
	source := strings.ToLower(strings.TrimSpace(s.Source))
	q := strings.ToLower(strings.TrimSpace(query))

	if name == q || strings.Contains(q, name) {
		score += 50
	}
	if strings.Contains(q, artist) {
		score += 40
	}

	switch source {
	case "kuwo":
		score += 15
	case "qq":
		score += 12
	case "netease":
		score += 10
	case "kugou":
		score += 9
	case "soda", "fivesing":
		score -= 20
	}

	for _, bad := range []string{
		"live", "dj", "remix", "cover", "instrumental", "karaoke",
		"slowed", "reverbed", "伴奏", "纯音乐", "伤感版", "女生版", "男生版",
	} {
		if strings.Contains(name, bad) || strings.Contains(artist, bad) {
			score -= 25
		}
	}

	return score
}
