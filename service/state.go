package main

import (
	"fmt"
	"sync"
)

var (
	searchStateMu     sync.RWMutex
	lastSearchQuery   string
	lastSearchResults []song
)

func rememberSearch(query string, results []song) {
	searchStateMu.Lock()
	defer searchStateMu.Unlock()
	lastSearchQuery = query
	lastSearchResults = append([]song(nil), results...)
}

func getLastSearchResults() (string, []song) {
	searchStateMu.RLock()
	defer searchStateMu.RUnlock()
	return lastSearchQuery, append([]song(nil), lastSearchResults...)
}

func resolveSong(index int, songID, source string) (song, error) {
	resultsQuery, results := getLastSearchResults()
	_ = resultsQuery

	if songID != "" && source != "" {
		for _, item := range results {
			if item.ID == songID && item.Source == source {
				return item, nil
			}
		}
		return song{
			ID:     songID,
			Source: source,
		}, nil
	}

	if index <= 0 {
		return song{}, fmt.Errorf("missing id/source or valid index")
	}
	if len(results) == 0 {
		return song{}, fmt.Errorf("no previous search results in memory")
	}
	if index > len(results) {
		return song{}, fmt.Errorf("index %d is out of range; only %d result(s) available", index, len(results))
	}
	return results[index-1], nil
}
