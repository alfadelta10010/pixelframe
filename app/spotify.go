package main

import (
	"encoding/json"
	"fmt"
	"time"
)

// Playing is the part of the currently-playing reply the frame needs.
type Playing struct {
	ImageURL string
	Playing  bool
	Left     time.Duration // until the current track ends; 0 if unknown
}

type coverImage struct {
	URL   string `json:"url"`
	Width int    `json:"width"`
}

func parsePlaying(body []byte) (*Playing, error) {
	var r struct {
		IsPlaying bool  `json:"is_playing"`
		Progress  int64 `json:"progress_ms"`
		Item      *struct {
			Duration int64        `json:"duration_ms"`
			Images   []coverImage `json:"images"` // episodes
			Album    struct {
				Images []coverImage `json:"images"` // tracks
			} `json:"album"`
		} `json:"item"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("currently-playing: %w", err)
	}
	if r.Item == nil {
		return nil, nil
	}
	images := r.Item.Album.Images
	if len(images) == 0 {
		images = r.Item.Images
	}
	cover := pickCover(images)
	if cover == "" {
		return nil, nil
	}
	return &Playing{
		ImageURL: cover,
		Playing:  r.IsPlaying,
		Left:     time.Duration(max(0, r.Item.Duration-r.Progress)) * time.Millisecond,
	}, nil
}

// pickCover takes the smallest cover of at least twice the disc size (normally 300 px):
// enough detail to scale down well, and a quarter of the memory of the 640 px one.
func pickCover(images []coverImage) string {
	best := coverImage{}
	for _, im := range images {
		enough, bestEnough := im.Width >= 2*disc, best.Width >= 2*disc
		if best.URL == "" || enough && (!bestEnough || im.Width < best.Width) || !enough && !bestEnough && im.Width > best.Width {
			best = im
		}
	}
	return best.URL
}
