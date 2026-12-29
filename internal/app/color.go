package app

import (
	"os"
	"strings"

	"github.com/jetzed/ipoke/internal/config"
)

const (
	ansiReset  = "\x1b[0m"
	ansiBold   = "\x1b[1m"
	ansiDim    = "\x1b[2m"
	ansiRed    = "\x1b[31m"
	ansiGreen  = "\x1b[32m"
	ansiYellow = "\x1b[33m"
	ansiCyan   = "\x1b[36m"
)

type palette struct {
	enabled bool
}

func newPalette(isTTY bool, lookup config.LookupFunc) palette {
	if !isTTY {
		return palette{enabled: false}
	}

	if lookup == nil {
		lookup = os.LookupEnv
	}

	if v, ok := lookup("NO_COLOR"); ok && strings.TrimSpace(v) != "" {
		return palette{enabled: false}
	}

	if term, ok := lookup("TERM"); ok && strings.EqualFold(strings.TrimSpace(term), "dumb") {
		return palette{enabled: false}
	}

	return palette{enabled: true}
}

func (p palette) wrap(codes, text string) string {
	if !p.enabled || text == "" {
		return text
	}

	return codes + text + ansiReset
}

func (p palette) bold(text string) string   { return p.wrap(ansiBold, text) }
func (p palette) dim(text string) string    { return p.wrap(ansiDim, text) }
func (p palette) red(text string) string    { return p.wrap(ansiBold+ansiRed, text) }
func (p palette) green(text string) string  { return p.wrap(ansiBold+ansiGreen, text) }
func (p palette) yellow(text string) string { return p.wrap(ansiBold+ansiYellow, text) }
func (p palette) cyan(text string) string   { return p.wrap(ansiCyan, text) }
