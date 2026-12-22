// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package pos

import (
	"fmt"
	"math"
)

func normalizeScreenTheme(theme string) string {
	if theme == "dark" {
		return "dark"
	}
	return "light"
}

func normalizeHue(hue int) int {
	if hue < 0 {
		return 0
	}
	if hue > 360 {
		return 360
	}
	return hue
}

// shopTheme is the customer-screen palette. Hue uses the same saturation and
// lightness as the DogeGo accent bar.
func shopTheme(theme string, hue int) map[string]interface{} {
	dark := normalizeScreenTheme(theme) == "dark"
	hue = normalizeHue(hue)
	accent := hslHex(hue, 0.78, 0.52)
	deep := hslHex(hue, 0.72, 0.32)
	out := map[string]interface{}{
		"dark":   dark,
		"hue":    hue,
		"accent": accent,
		"deep":   deep,
	}
	if dark {
		out["bg"] = "#0E1420"
		out["card"] = "#1A2333"
		out["ink"] = "#ffffff"
		out["muted"] = "#B7C3D6"
		out["line"] = "#2C3A50"
		out["soft"] = "#243044"
	} else {
		out["bg"] = "#f4f7fb"
		out["card"] = "#ffffff"
		out["ink"] = "#142033"
		out["muted"] = "#5c6b82"
		out["line"] = "#e1e7f0"
		out["soft"] = "#e8eef8"
	}
	return out
}

func hslHex(hue int, sat, light float64) string {
	r, g, b := hslRGB(float64(hue), sat, light)
	return fmt.Sprintf("#%02x%02x%02x", r, g, b)
}

func hslRGB(h, s, l float64) (int, int, int) {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	if s == 0 {
		v := int(math.Round(l * 255))
		return v, v, v
	}
	q := l * (1 + s)
	if l >= 0.5 {
		q = l + s - l*s
	}
	p := 2*l - q
	hk := h / 360
	return hueByte(p, q, hk+1.0/3.0), hueByte(p, q, hk), hueByte(p, q, hk-1.0/3.0)
}

func hueByte(p, q, t float64) int {
	if t < 0 {
		t++
	}
	if t > 1 {
		t--
	}
	var v float64
	switch {
	case t < 1.0/6.0:
		v = p + (q-p)*6*t
	case t < 1.0/2.0:
		v = q
	case t < 2.0/3.0:
		v = p + (q-p)*(2.0/3.0-t)*6
	default:
		v = p
	}
	return int(math.Round(v * 255))
}
