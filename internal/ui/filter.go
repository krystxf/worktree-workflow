package ui

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/bubbles/list"
)

type normalizedFilterValue struct {
	value       string
	runeIndexes []int
}

func normalizedSubstringFilter(term string, targets []string) []list.Rank {
	normalizedTerm := normalizeFilterText(term)
	if normalizedTerm == "" {
		ranks := make([]list.Rank, len(targets))
		for i := range targets {
			ranks[i] = list.Rank{Index: i}
		}
		return ranks
	}

	termLen := utf8.RuneCountInString(normalizedTerm)
	ranks := make([]list.Rank, 0, len(targets))

	for i, target := range targets {
		normalizedTarget := normalizeFilterTarget(target)
		matchByteIndex := strings.Index(normalizedTarget.value, normalizedTerm)
		if matchByteIndex == -1 {
			continue
		}

		matchRuneIndex := utf8.RuneCountInString(normalizedTarget.value[:matchByteIndex])
		matchedIndexes := append([]int(nil), normalizedTarget.runeIndexes[matchRuneIndex:matchRuneIndex+termLen]...)

		ranks = append(ranks, list.Rank{
			Index:          i,
			MatchedIndexes: matchedIndexes,
		})
	}

	return ranks
}

func normalizeFilterText(value string) string {
	return normalizeFilterTarget(value).value
}

func normalizeFilterTarget(value string) normalizedFilterValue {
	var normalized strings.Builder
	normalized.Grow(len(value))

	indexes := make([]int, 0, utf8.RuneCountInString(value))
	runeIndex := 0

	for _, r := range value {
		if isFilterSeparator(r) {
			runeIndex++
			continue
		}

		normalized.WriteRune(unicode.ToLower(r))
		indexes = append(indexes, runeIndex)
		runeIndex++
	}

	return normalizedFilterValue{
		value:       normalized.String(),
		runeIndexes: indexes,
	}
}

func isFilterSeparator(r rune) bool {
	if unicode.IsSpace(r) {
		return true
	}

	if unicode.Is(unicode.Pd, r) || unicode.Is(unicode.Pc, r) {
		return true
	}

	switch r {
	case '.', '/', '\\':
		return true
	default:
		return false
	}
}
