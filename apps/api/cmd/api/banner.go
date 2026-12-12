// Package main provides the Vyzorix API server entry point.
package main

import (
	"fmt"
	"os"
	"strings"
)

// ANSI color codes for terminal output.
const (
	cyan    = "\033[36m"
	magenta = "\033[35m"
	yellow  = "\033[33m"
	red     = "\033[31m"
	green   = "\033[32m"
	bold    = "\033[1m"
	dim     = "\033[2m"
	reset   = "\033[0m"
)

const bannerWidth = 61

// Version is the build stamp, overridden via -ldflags "-X main.Version".
var Version = "v0.1.1"

// asciiBanner is the VYZORIX API banner.
var asciiBanner = []string{
	"+" + repeatChar("-", bannerWidth) + "+",
	"|" + padCenter("") + "|",
	"|" + padCenter("V   V Y   Y ZZZZZ  OOO  RRRR   III  X   X") + "|",
	"|" + padCenter("V   V  Y Y     Z  O   O R   R   I    X X ") + "|",
	"|" + padCenter("V   V   Y     Z   O   O RRRR    I     X  ") + "|",
	"|" + padCenter(" V V    Y    Z    O   O R  R    I    X X ") + "|",
	"|" + padCenter("  V     Y   ZZZZZ  OOO  R   R  III  X   X") + "|",
	"|" + padCenter("") + "|",
	"|" + padCenter("VYZORIX API") + "|",
	"|" + padCenter("v"+strings.TrimPrefix(Version, "v")) + "|",
	"+" + repeatChar("-", bannerWidth) + "+",
}

func repeatChar(char string, count int) string {
	result := ""
	for i := 0; i < count; i++ {
		result += char
	}
	return result
}

func padCenter(s string) string {
	width := bannerWidth
	if len(s) >= width {
		return s
	}
	padding := width - len(s)
	leftPad := padding / 2
	rightPad := padding - leftPad
	return repeatChar(" ", leftPad) + s + repeatChar(" ", rightPad)
}

// PrintBanner displays the VYZORIX ASCII art banner.
func PrintBanner(mode string) {
	for _, line := range asciiBanner {
		fmt.Println(magenta + bold + line + reset)
	}

	modeColor := yellow
	if mode == "production" {
		modeColor = red
	}
	fmt.Printf("  %sMode:%s %s%s[%s]%s\n", dim, reset, modeColor, bold, mode, reset)
	fmt.Printf("  %s%s\n", dim, repeatChar("=", 59))
}

// PrintSection prints a section header.
func PrintSection(label string) {
	fmt.Printf("\n%s[%s]%s\n", cyan, label, reset)
}

// PrintStatus prints a status line with color coding.
func PrintStatus(label, value string) {
	fmt.Printf("  %s%s %s: %s%s%s\n", green, reset, label, green, value, reset)
}

// PrintWarning prints a warning message.
func PrintWarning(label, value string) {
	fmt.Printf("  %s%s %s: %s%s%s\n", yellow, reset, label, yellow, value, reset)
}

func getEnv() string {
	if os.Getenv("NODE_ENV") == "production" || os.Getenv("GIN_MODE") == "release" {
		return "production"
	}
	return "development"
}
