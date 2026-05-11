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
	ID             string `json:"id"`
	Name           string `json:"name"`
	Artist         string `json:"artist"`
	Album          string `json:"album"`
	Source         string `json:"source"`
	Duration       int    `json:"duration"`
	Link           string `json:"link"`
	Score          int    `json:"score,omitempty"`
	Playable       bool   `json:"playable,omitempty"`
	DirectURLValid bool   `json:"direct_url_valid,omitempty"`
	Switched       bool   `json:"switched,omitempty"`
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
	ID       string `json:"id"`
	Name     string `json:"name"`
	Artist   string `json:"artist"`
	Album    string `json:"album"`
	Duration int    `json:"duration"`
	Source   string `json:"source"`
	Link     string `json:"link"`
	Cover    string `json:"cover"`
	Score    any    `json:"score"`
	Data     struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Artist   string `json:"artist"`
		Album    string `json:"album"`
		Duration int    `json:"duration"`
		Source   string `json:"source"`
		Link     string `json:"link"`
	} `json:"data"`
}

type playbackCandidate struct {
	ID             string
	Source         string
	StreamURL      string
	DirectURL      string
	DirectURLValid bool
	Size           string
	Bitrate        string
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

	results = filterStrongMatches(results)
	results = enrichSearchResults(results)
	if len(results) > 5 {
		results = results[:5]
	}
	return results, nil
}

func filterStrongMatches(results []song) []song {
	if len(results) == 0 {
		return results
	}

	filtered := make([]song, 0, len(results))
	for _, item := range results {
		if item.Score >= 60 {
			filtered = append(filtered, item)
		}
	}
	if len(filtered) == 0 {
		return results
	}
	return filtered
}

func enrichSearchResults(results []song) []song {
	if len(results) == 0 {
		return results
	}

	limit := len(results)
	if limit > 8 {
		limit = 8
	}

	enriched := make([]song, 0, limit)
	fallback := make([]song, 0, limit)
	for i := 0; i < limit; i++ {
		item := results[i]
		resolved, playback, err := resolvePlayableSong(item)
		if err == nil {
			item.Playable = playback.DirectURLValid
			item.DirectURLValid = playback.DirectURLValid
			item.Switched = resolved.Switched || resolved.ID != item.ID || resolved.Source != item.Source
			enriched = append(enriched, item)
			continue
		}
		item.Playable = false
		item.DirectURLValid = false
		fallback = append(fallback, item)
	}

	if len(enriched) == 0 {
		return dedupeSongs(fallback)
	}
	return dedupeSongs(append(enriched, fallback...))
}

func resolvePlayableSong(item song) (song, playbackCandidate, error) {
	candidate, err := fetchPlaybackCandidate(item.ID, item.Source)
	if err == nil && candidate.DirectURLValid {
		item.Playable = true
		item.DirectURLValid = true
		return item, candidate, nil
	}

	switched, switchedCandidate, switchErr := trySwitchSong(item)
	if switchErr == nil && switchedCandidate.DirectURLValid {
		switched.Playable = true
		switched.DirectURLValid = true
		switched.Switched = true
		return switched, switchedCandidate, nil
	}

	if err == nil {
		item.Playable = false
		item.DirectURLValid = candidate.DirectURLValid
		return item, candidate, fmt.Errorf("song is not directly playable")
	}

	if switchErr != nil {
		return item, playbackCandidate{}, err
	}
	return item, switchedCandidate, switchErr
}

func getPlayback(songID, source, name, artist string) (map[string]any, error) {
	resolved := song{ID: songID, Source: source, Name: name, Artist: artist}
	if resolved.Name == "" || resolved.Artist == "" {
		if _, items := getLastSearchResults(); len(items) > 0 {
			for _, item := range items {
				if item.ID == songID && item.Source == source {
					resolved = item
					break
				}
			}
		}
	}

	finalSong, candidate, err := resolvePlayableSong(resolved)
	if err != nil && !candidate.DirectURLValid {
		return nil, err
	}

	return map[string]any{
		"id":               finalSong.ID,
		"source":           finalSong.Source,
		"stream_url":       candidate.StreamURL,
		"direct_url":       candidate.DirectURL,
		"direct_url_valid": candidate.DirectURLValid,
		"size":             candidate.Size,
		"bitrate":          candidate.Bitrate,
		"playable":         candidate.DirectURLValid,
		"switched":         finalSong.Switched,
		"requested_id":     songID,
		"requested_source": source,
	}, nil
}

func fetchPlaybackCandidate(songID, source string) (playbackCandidate, error) {
	urlURL := fmt.Sprintf("%s/api/v1/music/url?id=%s&source=%s", backendBaseURL(), url.QueryEscape(songID), url.QueryEscape(source))
	inspectURL := fmt.Sprintf("%s/api/v1/music/inspect?id=%s&source=%s", backendBaseURL(), url.QueryEscape(songID), url.QueryEscape(source))
	streamURL := fmt.Sprintf("%s/api/v1/music/stream?id=%s&source=%s", backendBaseURL(), url.QueryEscape(songID), url.QueryEscape(source))

	var urlResp apiURLResponse
	if err := getJSON(urlURL, &urlResp); err != nil {
		return playbackCandidate{}, err
	}

	var inspectResp apiInspectResponse
	if err := getJSON(inspectURL, &inspectResp); err != nil {
		return playbackCandidate{}, err
	}

	return playbackCandidate{
		ID:             songID,
		Source:         source,
		StreamURL:      streamURL,
		DirectURL:      urlResp.Data.URL,
		DirectURLValid: inspectResp.Valid,
		Size:           inspectResp.Size,
		Bitrate:        inspectResp.Bitrate,
	}, nil
}

func trySwitchSong(item song) (song, playbackCandidate, error) {
	if item.Name == "" || item.Artist == "" {
		return item, playbackCandidate{}, fmt.Errorf("missing song name or artist for source switching")
	}

	switchURL := fmt.Sprintf(
		"%s/api/v1/music/switch?name=%s&artist=%s&source=%s",
		backendBaseURL(),
		url.QueryEscape(item.Name),
		url.QueryEscape(item.Artist),
		url.QueryEscape(item.Source),
	)
	if item.Duration > 0 {
		switchURL += fmt.Sprintf("&duration=%d", item.Duration)
	}

	var switchResp apiSwitchResponse
	if err := getJSON(switchURL, &switchResp); err != nil {
		return item, playbackCandidate{}, err
	}

	next := song{
		ID:       firstNonEmpty(switchResp.Data.ID, switchResp.ID),
		Name:     firstNonEmpty(switchResp.Data.Name, switchResp.Name, item.Name),
		Artist:   firstNonEmpty(switchResp.Data.Artist, switchResp.Artist, item.Artist),
		Album:    firstNonEmpty(switchResp.Data.Album, switchResp.Album, item.Album),
		Source:   firstNonEmpty(switchResp.Data.Source, switchResp.Source),
		Duration: firstNonZero(switchResp.Data.Duration, switchResp.Duration, item.Duration),
		Link:     firstNonEmpty(switchResp.Data.Link, switchResp.Link, item.Link),
		Score:    item.Score,
		Switched: true,
	}
	if next.ID == "" || next.Source == "" {
		return item, playbackCandidate{}, fmt.Errorf("switch source returned empty song identity")
	}
	if !isCompatibleSwitch(item, next) {
		return item, playbackCandidate{}, fmt.Errorf("switch source returned a mismatched song candidate")
	}

	candidate, err := fetchPlaybackCandidate(next.ID, next.Source)
	if err != nil {
		return next, playbackCandidate{}, err
	}
	return next, candidate, nil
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

	requested := song{ID: songID, Source: source, Name: name, Artist: artist}
	if requested.Name == "" || requested.Artist == "" {
		if _, items := getLastSearchResults(); len(items) > 0 {
			for _, item := range items {
				if item.ID == songID && item.Source == source {
					requested = item
					break
				}
			}
		}
	}

	resolved, candidate, err := resolvePlayableSong(requested)
	if err != nil && !candidate.DirectURLValid {
		return nil, err
	}

	fileName := fmt.Sprintf("%s-%s.mp3", resolved.Source, resolved.ID)
	outFile := filepath.Join(outDir, fileName)
	resp, err := streamRequest(candidate.StreamURL)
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
		"path":             outFile,
		"size":             size,
		"id":               resolved.ID,
		"source":           resolved.Source,
		"requested_id":     songID,
		"requested_source": source,
		"switched":         resolved.Switched,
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
	album := strings.ToLower(strings.TrimSpace(s.Album))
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

	for _, token := range queryTokens(q) {
		if !strings.Contains(name, token) && !strings.Contains(artist, token) && !strings.Contains(album, token) {
			score -= 35
		}
	}

	if artist == name && artist != "" {
		score -= 20
	}

	return score
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
}

func firstNonZero(values ...int) int {
	for _, value := range values {
		if value > 0 {
			return value
		}
	}
	return 0
}

func queryTokens(query string) []string {
	fields := strings.Fields(query)
	if len(fields) == 0 {
		return nil
	}

	seen := make(map[string]struct{}, len(fields))
	tokens := make([]string, 0, len(fields))
	for _, field := range fields {
		field = strings.TrimSpace(field)
		if field == "" {
			continue
		}
		if _, ok := seen[field]; ok {
			continue
		}
		seen[field] = struct{}{}
		tokens = append(tokens, field)
	}
	return tokens
}

func dedupeSongs(results []song) []song {
	if len(results) == 0 {
		return results
	}

	seen := make(map[string]struct{}, len(results))
	deduped := make([]song, 0, len(results))
	for _, item := range results {
		key := fmt.Sprintf("%s|%s|%s|%d", strings.ToLower(strings.TrimSpace(item.Name)), strings.ToLower(strings.TrimSpace(item.Artist)), strings.ToLower(strings.TrimSpace(item.Source)), item.Duration)
		if item.ID != "" {
			key = fmt.Sprintf("%s|%s", strings.ToLower(strings.TrimSpace(item.Source)), strings.TrimSpace(item.ID))
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		deduped = append(deduped, item)
	}
	return deduped
}

func isCompatibleSwitch(original, next song) bool {
	if !containsLoose(next.Name, original.Name) && !containsLoose(original.Name, next.Name) {
		return false
	}

	if strings.TrimSpace(original.Artist) != "" {
		if !containsLoose(next.Artist, original.Artist) && !containsLoose(original.Artist, next.Artist) {
			return false
		}
	}

	if original.Duration > 0 && next.Duration > 0 {
		diff := original.Duration - next.Duration
		if diff < 0 {
			diff = -diff
		}
		maxDiff := original.Duration / 6
		if maxDiff < 10 {
			maxDiff = 10
		}
		if diff > maxDiff {
			return false
		}
	}

	return true
}

func containsLoose(haystack, needle string) bool {
	haystack = strings.ToLower(strings.TrimSpace(haystack))
	needle = strings.ToLower(strings.TrimSpace(needle))
	if haystack == "" || needle == "" {
		return false
	}
	return strings.Contains(haystack, needle)
}
