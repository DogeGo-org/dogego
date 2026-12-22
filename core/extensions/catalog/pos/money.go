// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package pos

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

const koinuPerDOGE int64 = 100_000_000

// ParseDOGE reads a DOGE amount into koinu. It accepts digits and one decimal
// point, with at most 8 decimal places. A sign or an exponent is rejected.
func ParseDOGE(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.HasPrefix(s, "+") || strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("amount must be a number of DOGE")
	}
	if strings.ContainsAny(s, "eE") {
		return 0, fmt.Errorf("amount must be a number of DOGE")
	}
	wholePart, fracPart, err := splitDOGE(s)
	if err != nil {
		return 0, err
	}
	whole, err := strconv.ParseInt(wholePart, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("amount is too large")
	}
	var frac int64
	if fracPart != "" {
		padded := (fracPart + "00000000")[:8]
		frac, err = strconv.ParseInt(padded, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("amount must be a number of DOGE")
		}
	}
	if whole > (math.MaxInt64-frac)/koinuPerDOGE {
		return 0, fmt.Errorf("amount is too large")
	}
	return whole*koinuPerDOGE + frac, nil
}

func splitDOGE(s string) (whole, frac string, err error) {
	parts := strings.Split(s, ".")
	if len(parts) > 2 {
		return "", "", fmt.Errorf("amount must be a number of DOGE")
	}
	whole = parts[0]
	if whole == "" {
		whole = "0"
	}
	if !digitsOnly(whole) {
		return "", "", fmt.Errorf("amount must be a number of DOGE")
	}
	if len(parts) == 2 {
		frac = parts[1]
		if frac != "" && !digitsOnly(frac) {
			return "", "", fmt.Errorf("amount must be a number of DOGE")
		}
		if len(frac) > 8 {
			return "", "", fmt.Errorf("amount has more than 8 decimal places")
		}
	}
	return whole, frac, nil
}

func digitsOnly(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// FormatDOGE renders koinu as a DOGE decimal without trailing zeros.
func FormatDOGE(koinu int64) string {
	sign := ""
	if koinu < 0 {
		sign = "-"
		koinu = -koinu
	}
	whole := koinu / koinuPerDOGE
	frac := koinu % koinuPerDOGE
	if frac == 0 {
		return sign + strconv.FormatInt(whole, 10)
	}
	fs := fmt.Sprintf("%08d", frac)
	fs = strings.TrimRight(fs, "0")
	return sign + strconv.FormatInt(whole, 10) + "." + fs
}

// AmountText reads a form value that arrived as a string or a JSON number.
func AmountText(v interface{}) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case json.Number:
		return t.String()
	default:
		return ""
	}
}
