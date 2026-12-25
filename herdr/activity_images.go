package herdr

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"slices"
	"strings"
)

const (
	maxActivityImage      = 4 << 20
	maxActivityImageTotal = 8 << 20
)

type activityImage struct {
	id        string
	mediaType string
	data      []byte
}

func decodeActivityImage(value string) (activityImage, bool) {
	header, encoded, ok := strings.Cut(value, ",")
	if !ok || (header != "data:image/png;base64" && header != "data:image/jpeg;base64" && header != "data:image/gif;base64") ||
		len(encoded) > base64.StdEncoding.EncodedLen(maxActivityImage) {
		return activityImage{}, false
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(data) > maxActivityImage {
		return activityImage{}, false
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width < 1 || config.Height < 1 ||
		int64(config.Width)*int64(config.Height) > 25_000_000 {
		return activityImage{}, false
	}
	mediaType := "image/" + format
	if header != "data:"+mediaType+";base64" {
		return activityImage{}, false
	}
	return activityImage{id: fmt.Sprintf("%x", sha256.Sum256(data)), mediaType: mediaType, data: data}, true
}

func transcriptImages(raw json.RawMessage) []activityImage {
	var parts []struct {
		Type      string `json:"type"`
		ImageURL  string `json:"image_url"`
		Synthetic bool   `json:"synthetic"`
		Source    struct {
			Type      string `json:"type"`
			MediaType string `json:"media_type"`
			Data      string `json:"data"`
		} `json:"source"`
	}
	if json.Unmarshal(raw, &parts) != nil {
		return nil
	}
	var result []activityImage
	for _, part := range parts {
		if part.Synthetic || (part.Type != "input_image" && part.Type != "image" && part.Type != "output_image") {
			continue
		}
		url := part.ImageURL
		if url == "" && part.Source.Type == "base64" {
			url = "data:" + part.Source.MediaType + ";base64," + part.Source.Data
		}
		if item, ok := decodeActivityImage(url); ok {
			result = append(result, item)
		}
	}
	return result
}

// Image returns a raster image already admitted to a bounded activity snapshot.
func (reader *ActivityReader) Image(session, id string) (data []byte, mediaType string) {
	reader.mu.Lock()
	entry := reader.cache[session]
	reader.mu.Unlock()
	if entry.messages == nil || entry.imageSource.Value == "" {
		return nil, ""
	}
	allowed := false
	for _, message := range *entry.messages {
		if slices.Contains(message.Images, id) {
			allowed = true
			break
		}
	}
	if !allowed {
		return nil, ""
	}
	// Resolve from the agent's own history on demand. Never cache binary payloads.
	reader.imageMu.Lock()
	defer reader.imageMu.Unlock()
	messages, ok := readNativeActivity(entry.imageSource)
	if !ok {
		return nil, ""
	}
	image := indexActivityImages(limitActivity(messages))[id]
	return image.data, image.mediaType
}

func indexActivityImages(messages []ActivityMessage) map[string]activityImage {
	var indexed map[string]activityImage
	remaining := maxActivityImageTotal
	for index := len(messages) - 1; index >= 0; index-- {
		item := &messages[index]
		if len(item.attachments) == 0 {
			continue
		}
		seen := make(map[string]bool)
		for _, attachment := range item.attachments {
			if seen[attachment.id] {
				continue
			}
			seen[attachment.id] = true
			if _, exists := indexed[attachment.id]; exists {
				item.Images = append(item.Images, attachment.id)
				continue
			}
			if len(attachment.data) > remaining {
				continue
			}
			if indexed == nil {
				indexed = make(map[string]activityImage)
			}
			indexed[attachment.id] = attachment
			item.Images = append(item.Images, attachment.id)
			remaining -= len(attachment.data)
		}
		item.attachments = nil
	}
	return indexed
}
