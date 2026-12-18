package database

import (
	_ "embed"
	"encoding/json"
	"log"
)

var (
	//go:embed static/quotes/french.json
	frenchQuotes []byte

	//go:embed static/quotes/english.json
	englishQuotes []byte

	//go:embed static/quotes/arabic.json
	arabicQuotes []byte
)

// Language category
type Language int

const (
	French Language = iota
	English
	Arabic
)

// LoadEmbeddedQuotes loads data from json files
// according to the language (english, french, arabic)
func LoadEmbeddedQuotes(lang Language) TypingData {
	var quotes TypingData
	var quotesData []byte // from json

	switch lang {
	case French:
		quotesData = frenchQuotes
	case Arabic:
		quotesData = arabicQuotes
	default:
		quotesData = englishQuotes
	}

	err := json.Unmarshal(quotesData, &quotes)
	if err != nil {
		log.Fatal("Could not parse embedded JSON", err)
	}
	return quotes
}
