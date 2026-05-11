package main

import (
	"encoding/json"
	"net/http"
)

type downloadRequest struct {
	ID     string `json:"id"`
	Source string `json:"source"`
	OutDir string `json:"out_dir"`
	Name   string `json:"name"`
	Artist string `json:"artist"`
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

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"query": query,
		"songs": songs,
	})
}

func handlePlay(w http.ResponseWriter, r *http.Request) {
	songID, err := requireQuery(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	source, err := requireQuery(r, "source")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	name := r.URL.Query().Get("name")
	artist := r.URL.Query().Get("artist")

	result, err := getPlayback(songID, source, name, artist)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"play": result,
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
	if req.ID == "" || req.Source == "" {
		writeError(w, http.StatusBadRequest, "id and source are required")
		return
	}

	result, err := downloadSong(req.ID, req.Source, req.Name, req.Artist, req.OutDir)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"download": result,
	})
}
