package main

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Hand-drawn half blocks and quadrants keep the cursor eyes open at both sizes.
var largeMark = []string{
	"▄▄▄▄    ▄▄▄▄",
	"████ ▄▄ ████",
	"████████████",
	"████ ██ ████",
	"▀██████████▀",
	"  ▀▀▀▀▀▀▀▀  ",
}
var compactMark = []string{
	"██▗▖██",
	"█▛▜▛▜█",
	"▝████▘",
}

// Grow only into spare rows. Never displace list entries or wrap the title.
func brandHeader(width, spare int, lines ...string) string {
	rows := compactMark
	widest := 0
	for _, line := range lines {
		widest = max(widest, lipgloss.Width(line))
	}
	if width >= 80 && width >= widest+14 && spare >= 3 {
		rows = largeMark
	}
	ink := lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#dc4554", Dark: "#ff8c99"})
	var b strings.Builder
	offset := (len(rows) - len(lines)) / 2
	for i, row := range rows {
		b.WriteString(ink.Render(row))
		if j := i - offset; j >= 0 && j < len(lines) && lines[j] != "" {
			b.WriteString("  " + lines[j])
		}
		b.WriteByte('\n')
	}
	return b.String()
}
