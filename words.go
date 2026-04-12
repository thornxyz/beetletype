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
	picked := make([]string, n)
	for i := range picked {
		useHard := false
		if isHardMode {
			// 80% chance for a hard word in hard mode
			useHard = rand.Float64() < 0.80
		} else {
			// 20% chance for a hard word in normal mode
			useHard = rand.Float64() < 0.20
		}

		if useHard && len(hardPool) > 0 {
			picked[i] = hardPool[rand.Intn(len(hardPool))]
		} else if len(easyPool) > 0 {
			picked[i] = easyPool[rand.Intn(len(easyPool))]
		}
	}
	return picked
}
