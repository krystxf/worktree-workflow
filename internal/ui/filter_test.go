package ui

import (
	"reflect"
	"testing"

	"github.com/charmbracelet/bubbles/list"
)

func TestNormalizedSubstringFilterMatchesCaseInsensitiveSubstring(t *testing.T) {
	got := normalizedSubstringFilter("LOGIN TEST", []string{
		"feature/login-test",
		"bugfix/auth",
	})

	want := []int{8, 9, 10, 11, 12, 14, 15, 16, 17}

	if len(got) != 1 {
		t.Fatalf("expected 1 match, got %d", len(got))
	}

	if got[0].Index != 0 {
		t.Fatalf("expected match at index 0, got %d", got[0].Index)
	}

	if !reflect.DeepEqual(got[0].MatchedIndexes, want) {
		t.Fatalf("matched indexes = %v, want %v", got[0].MatchedIndexes, want)
	}
}

func TestNormalizedSubstringFilterIgnoresSeparatorVariants(t *testing.T) {
	got := normalizedSubstringFilter("feature login", []string{
		"feature-login",
		"feature_login",
		"feature.login",
		"feature/login",
		"feature login",
		"feature\tlogin",
		"feature—login",
	})

	want := []int{0, 1, 2, 3, 4, 5, 6}
	if !reflect.DeepEqual(rankIndexes(got), want) {
		t.Fatalf("matched indexes = %v, want %v", rankIndexes(got), want)
	}
}

func TestNormalizedSubstringFilterIsNotFuzzy(t *testing.T) {
	got := normalizedSubstringFilter("fn", []string{
		"feature-name",
		"feature/new",
	})

	if len(got) != 0 {
		t.Fatalf("expected no matches, got %v", rankIndexes(got))
	}
}

func TestNormalizedSubstringFilterTreatsSeparatorOnlyInputAsEmpty(t *testing.T) {
	got := normalizedSubstringFilter(" \t-_./— ", []string{
		"one",
		"two",
	})

	want := []int{0, 1}
	if !reflect.DeepEqual(rankIndexes(got), want) {
		t.Fatalf("matched indexes = %v, want %v", rankIndexes(got), want)
	}
}

func rankIndexes(ranks []list.Rank) []int {
	indexes := make([]int, len(ranks))
	for i, rank := range ranks {
		indexes[i] = rank.Index
	}
	return indexes
}
