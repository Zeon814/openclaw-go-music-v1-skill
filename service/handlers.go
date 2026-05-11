package main

import (
	"encoding/json"
	"fmt"
	"net/http"
)

type downloadRequest struct {
	ID     string `json:"id"`
	Source string `json:"source"`
	OutDir string `json:"out_dir"`
	Name   string `json:"name"`
	Artist string `json:"artist"`
	Index  int    `json:"index"`
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"service": "openclaw-go-music-v1",
	})
}

func handleSearch(w http.ResponseWriter, r *http.Request) {
	query, err := requireQuery(r, "q")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	songs, err := searchSongs(query)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	rememberSearch(query, songs)

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"query": query,
		"songs": songs,
	})
}

func handlePlay(w http.ResponseWriter, r *http.Request) {
	index := parseIndex(r.URL.Query().Get("index"))
	resolved, err := resolveSong(index, r.URL.Query().Get("id"), r.URL.Query().Get("source"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	result, err := getPlayback(resolved.ID, resolved.Source, resolved.Name, resolved.Artist)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"selected": resolved,
		"play":     result,
	})
}

func handleDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "use POST")
		return
	}

	var req downloadRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}

	resolved, err := resolveSong(req.Index, req.ID, req.Source)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	name := req.Name
	if name == "" {
		name = resolved.Name
	}
	artist := req.Artist
	if artist == "" {
		artist = resolved.Artist
	}

	result, err := downloadSong(resolved.ID, resolved.Source, name, artist, req.OutDir)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"selected": resolved,
		"download": result,
	})
}

func handleLyrics(w http.ResponseWriter, r *http.Request) {
	index := parseIndex(r.URL.Query().Get("index"))
	resolved, err := resolveSong(index, r.URL.Query().Get("id"), r.URL.Query().Get("source"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	result, err := getLyrics(resolved.ID, resolved.Source)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"selected": resolved,
		"lyrics":   result,
	})
}

func parseIndex(raw string) int {
	var index int
	if raw == "" {
		return 0
	}
	_, _ = fmt.Sscanf(raw, "%d", &index)
	return index
}
