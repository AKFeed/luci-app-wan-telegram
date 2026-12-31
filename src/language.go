package main

import (
	"os"
	"strings"
)

const alertLanguageFile = configDir + "alert-language"
const languageFile = configDir + "language"

func knownLanguage(lang string) bool { return lang == "ru" || lang == "en" }

// Empty means the user has not selected a language yet.
func uiLanguage() string {
	return readLanguage(languageFile, "")
}
func readLanguage(file, fallback string) string {
	raw, _ := os.ReadFile(file)
	lang := strings.TrimSpace(string(raw))
	if knownLanguage(lang) {
		return lang
	}
	return fallback
}
