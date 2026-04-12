package main

import (
	"embed"
	"math/rand"
	"strings"
)

//go:embed words.txt
var wordsFile embed.FS

func loadWords() (easyPool []string, hardPool []string) {
	data, _ := wordsFile.ReadFile("words.txt")
	raw := strings.Fields(string(data))
	// deduplicate
	seen := make(map[string]bool)
	for _, w := range raw {
		w = strings.ToLower(strings.TrimSpace(w))
		if w != "" && !seen[w] {
			seen[w] = true
			if len(w) <= 5 {
				easyPool = append(easyPool, w)
			} else {
				hardPool = append(hardPool, w)
			}
		}
	}
	return easyPool, hardPool
}

func pickWords(easyPool, hardPool []string, n int, isHardMode bool) []string {
	hardChance := 0.20
	if isHardMode {
		hardChance = 0.80
	}
	picked := make([]string, n)
	for i := range picked {
		if rand.Float64() < hardChance && len(hardPool) > 0 {
			picked[i] = hardPool[rand.Intn(len(hardPool))]
		} else if len(easyPool) > 0 {
			picked[i] = easyPool[rand.Intn(len(easyPool))]
		}
	}
	return picked
}
