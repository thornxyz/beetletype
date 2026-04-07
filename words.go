package main

import (
	"embed"
	"math/rand"
	"strings"
)

//go:embed words.txt
var wordsFile embed.FS

func loadWords() []string {
	data, _ := wordsFile.ReadFile("words.txt")
	raw := strings.Fields(string(data))
	// deduplicate
	seen := make(map[string]bool)
	var words []string
	for _, w := range raw {
		w = strings.ToLower(strings.TrimSpace(w))
		if w != "" && !seen[w] {
			seen[w] = true
			words = append(words, w)
		}
	}
	return words
}

func pickWords(pool []string, n int) []string {
	picked := make([]string, n)
	for i := range picked {
		picked[i] = pool[rand.Intn(len(pool))]
	}
	return picked
}
