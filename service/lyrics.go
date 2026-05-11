package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

type apiLyricResponse struct {
	Data struct {
		Lyric string `json:"lyric"`
	} `json:"data"`
}

func getLyrics(songID, source string) (map[string]any, error) {
	endpoint := fmt.Sprintf("%s/api/v1/music/lyric?id=%s&source=%s", backendBaseURL(), url.QueryEscape(songID), url.QueryEscape(source))

	client := &http.Client{}
	resp, err := client.Get(endpoint)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("backend lyric request failed: %s %s", resp.Status, string(body))
	}

	bytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var lyricResp apiLyricResponse
	if err := json.Unmarshal(bytes, &lyricResp); err != nil {
		return nil, err
	}

	return map[string]any{
		"id":     songID,
		"source": source,
		"lyric":  lyricResp.Data.Lyric,
	}, nil
}
