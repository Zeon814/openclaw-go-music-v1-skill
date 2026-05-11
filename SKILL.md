---
name: go-music-v1
description: Use this whenever the user wants to search for a song, play a song, or download a song through the OpenClaw-first Go Music V1 service. Prefer this skill for music lookup and playback tasks instead of generic web search.
---

# Go Music V1

This is the V1 OpenClaw music skill.

Current V1 responsibilities:

1. Search songs.
2. Return a stable playback URL.
3. Download songs.
4. Fetch lyrics for the selected song.

This skill bundles its own `scripts/` and `service/` directories, so it does not depend on the project root after installation.
On first use, `scripts/ensure-service.ps1` will also ensure the backend `go-music-api` service is available locally.

## Scripts

Before using any action, ensure the local service is running:

```powershell
powershell -ExecutionPolicy Bypass -File scripts/ensure-service.ps1
```

Search:

```powershell
powershell -ExecutionPolicy Bypass -File scripts/search-song.ps1 -Query "Jay Chou qingtian"
```

Play:

```powershell
powershell -ExecutionPolicy Bypass -File scripts/get-play-url.ps1 -Id "228908" -Source "kuwo" -Name "qingtian" -Artist "Jay Chou"
```

Play the first result from the latest search:

```powershell
powershell -ExecutionPolicy Bypass -File scripts/get-play-url.ps1 -Index 1
```

Download:

```powershell
powershell -ExecutionPolicy Bypass -File scripts/download-song.ps1 -Id "228908" -Source "kuwo" -Name "qingtian" -Artist "Jay Chou"
```

Download the first result from the latest search:

```powershell
powershell -ExecutionPolicy Bypass -File scripts/download-song.ps1 -Index 1
```

Lyrics for the first result from the latest search:

```powershell
powershell -ExecutionPolicy Bypass -File scripts/get-lyrics.ps1 -Index 1
```

## Behavior

1. Use search when the user names a song.
2. Prefer the local `stream_url` from the play response.
3. Use the selected search result for follow-up play and download actions.
4. For downloads, pass `Name` and `Artist` so the service can retry with source switching if needed.
5. Keep results compact and show the best few matches as `name | artist | source | id | album`.
6. After a search, support follow-up actions like "play the first result" or "download this one" by using the remembered latest search results.
7. Support follow-up lyric requests such as "show the lyrics for the first result" by using the remembered latest search results.
