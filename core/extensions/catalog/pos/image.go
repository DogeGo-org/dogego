// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package pos

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const maxImageBytes = 1536 * 1024

// imageChange is a picture upload on add or edit. mode is keep, clear, or set.
type imageChange struct {
	mode string
	data []byte
	ext  string
}

func decodeImageChange(fields map[string]interface{}) (imageChange, error) {
	if truthy(fields["clear_image"]) {
		return imageChange{mode: "clear"}, nil
	}
	raw := strings.TrimSpace(AmountText(fields["image"]))
	if raw == "" {
		return imageChange{mode: "keep"}, nil
	}
	if i := strings.Index(raw, ","); i >= 0 && strings.Contains(strings.ToLower(raw[:i]), "base64") {
		raw = raw[i+1:]
	}
	raw = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, raw)
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return imageChange{}, fmt.Errorf("picture could not be read")
	}
	if len(data) == 0 {
		return imageChange{mode: "keep"}, nil
	}
	if len(data) > maxImageBytes {
		return imageChange{}, fmt.Errorf("picture must be 1.5 MiB or smaller")
	}
	ext, err := sniffImageExt(data)
	if err != nil {
		return imageChange{}, err
	}
	return imageChange{mode: "set", data: data, ext: ext}, nil
}

func sniffImageExt(data []byte) (string, error) {
	if len(data) >= 8 && data[0] == 0x89 && data[1] == 'P' && data[2] == 'N' && data[3] == 'G' {
		return ".png", nil
	}
	if len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff {
		return ".jpg", nil
	}
	if len(data) >= 6 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a") {
		return ".gif", nil
	}
	if len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return ".webp", nil
	}
	return "", fmt.Errorf("picture must be a PNG, JPEG, GIF, or WebP file")
}

func (s *Service) commitImage(id, current string, ch imageChange) (string, error) {
	switch ch.mode {
	case "clear":
		s.deleteImage(current)
		return "", nil
	case "set":
		return s.writeImage(id, ch.data, ch.ext)
	default:
		return current, nil
	}
}

func (s *Service) writeImage(id string, data []byte, ext string) (string, error) {
	if !safeImageID(id) {
		return "", fmt.Errorf("picture could not be saved")
	}
	dir := filepath.Join(s.dir, "images")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	for _, e := range []string{".png", ".jpg", ".gif", ".webp"} {
		_ = os.Remove(filepath.Join(dir, id+e))
	}
	name := id + ext
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
		return "", err
	}
	return "images/" + name, nil
}

func (s *Service) deleteImage(rel string) {
	base := filepath.Base(strings.TrimSpace(rel))
	if !safeImageFile(base) {
		return
	}
	_ = os.Remove(filepath.Join(s.dir, "images", base))
}

func safeImageID(id string) bool {
	if len(id) < 2 || len(id) > 16 {
		return false
	}
	if id[0] != 'P' && id[0] != 'C' {
		return false
	}
	for _, c := range id[1:] {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func safeImageFile(base string) bool {
	ext := strings.ToLower(filepath.Ext(base))
	switch ext {
	case ".png", ".jpg", ".gif", ".webp":
	default:
		return false
	}
	return safeImageID(strings.TrimSuffix(base, filepath.Ext(base)))
}

func imageMIME(base string) string {
	switch strings.ToLower(filepath.Ext(base)) {
	case ".jpg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	default:
		return "image/png"
	}
}
