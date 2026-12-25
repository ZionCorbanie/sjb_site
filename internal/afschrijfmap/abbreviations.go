package afschrijfmap

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

type abbreviationItem struct {
	index      int
	normalized string
	words      []string
	candidates []string
}

func splitNameWords(name string) []string {
	var words []string
	var current []rune
	flush := func() {
		if len(current) > 0 {
			words = append(words, strings.ToUpper(string(current)))
			current = nil
		}
	}
	var previous rune
	for _, r := range strings.TrimSpace(name) {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			flush()
			previous = 0
			continue
		}
		if len(current) > 0 && ((unicode.IsUpper(r) && (unicode.IsLower(previous) || unicode.IsDigit(previous))) ||
			(unicode.IsDigit(r) != unicode.IsDigit(previous))) {
			flush()
		}
		current = append(current, r)
		previous = r
	}
	flush()
	return words
}

func runePrefix(value string, count int) string {
	runes := []rune(value)
	if len(runes) <= count {
		return value
	}
	return string(runes[:count])
}

func appendCandidate(candidates *[]string, seen map[string]bool, value string) {
	value = strings.ToUpper(strings.TrimSpace(value))
	if value == "" {
		return
	}
	value = runePrefix(value, 3)
	if seen[value] {
		return
	}
	seen[value] = true
	*candidates = append(*candidates, value)
}

// AbbreviateNames returns short, unique, human-readable labels (2-3 letters
// where possible) for resource names. Colliding abbreviations are resolved
// deterministically so similar names such as Achterzaal and Achterzaaltap stay
// distinguishable in the collapsed calendar column.
func AbbreviateNames(names []string) []string {
	items := make([]abbreviationItem, 0, len(names))
	normalizedNames := make([]string, len(names))
	for index, name := range names {
		words := splitNameWords(name)
		normalized := strings.Join(words, "")
		if normalized == "" {
			normalized = fmt.Sprintf("X%d", index+1)
			words = []string{normalized}
		}
		normalizedNames[index] = normalized
		items = append(items, abbreviationItem{index: index, normalized: normalized, words: words})
	}
	for i := range items {
		item := &items[i]
		runes := []rune(item.normalized)
		seen := map[string]bool{}

		if len(item.words) >= 2 {
			initials := ""
			for _, word := range item.words {
				initials += runePrefix(word, 1)
				if len([]rune(initials)) >= 3 {
					break
				}
			}
			appendCandidate(&item.candidates, seen, initials)
			if len(item.words[0]) > 0 && len([]rune(item.words[len(item.words)-1])) >= 2 {
				last := []rune(item.words[len(item.words)-1])
				appendCandidate(&item.candidates, seen, runePrefix(item.words[0], 1)+string(last[:2]))
			}
		}
		appendCandidate(&item.candidates, seen, runePrefix(item.normalized, 3))

		for _, other := range normalizedNames {
			if len(other) < 2 || other == item.normalized {
				continue
			}
			if strings.HasPrefix(item.normalized, other) && len(item.normalized) > len(other) {
				otherRunes := []rune(other)
				remainder := []rune(strings.TrimPrefix(item.normalized, other))
				if len(otherRunes) >= 2 && len(remainder) > 0 {
					appendCandidate(&item.candidates, seen, string(otherRunes[:2])+string(remainder[0]))
				}
			}
		}
		if len(runes) >= 3 {
			appendCandidate(&item.candidates, seen, string(runes[:2])+string(runes[len(runes)-1]))
			appendCandidate(&item.candidates, seen, string(runes[0])+string(runes[len(runes)-2:]))
		}
		appendCandidate(&item.candidates, seen, runePrefix(item.normalized, 2))
		if len(runes) >= 2 {
			appendCandidate(&item.candidates, seen, string(runes[0])+string(runes[len(runes)-1]))
		}
	}

	sort.SliceStable(items, func(i, j int) bool {
		if items[i].normalized != items[j].normalized {
			return items[i].normalized < items[j].normalized
		}
		return items[i].index < items[j].index
	})

	result := make([]string, len(names))
	used := map[string]bool{}
	for _, item := range items {
		chosen := ""
		for _, candidate := range item.candidates {
			if !used[candidate] {
				chosen = candidate
				break
			}
		}
		if chosen == "" {
			base := runePrefix(item.normalized, 2)
			if len([]rune(base)) < 2 {
				base = (base + "X")[:2]
			}
			for counter := 2; ; counter++ {
				suffix := strconv.Itoa(counter)
				candidate := runePrefix(base, 3-len(suffix)) + suffix
				if !used[candidate] {
					chosen = candidate
					break
				}
			}
		}
		used[chosen] = true
		result[item.index] = chosen
	}
	return result
}
