package diagnostics

import "unicode/utf8"

// Suggest returns the closest candidate for a possibly misspelled name.
//
// Candidates are ranked by Levenshtein edit distance measured in Unicode code
// points. Only close matches are suggested: names shorter than three runes
// never produce a suggestion, three-rune names allow distance one, and longer
// names allow distance two. Ties are broken by lexicographic order so the
// result does not depend on the order of candidates. The empty string and
// false result are returned when no candidate is close enough, so callers
// never invent a guess for an unrelated identifier.
func Suggest(name string, candidates []string) (string, bool) {
	threshold := suggestThreshold(name)
	if threshold == 0 {
		return "", false
	}
	nameRunes := []rune(name)
	best := ""
	bestDistance := threshold + 1
	for _, candidate := range candidates {
		if candidate == "" || candidate == name {
			continue
		}
		candidateRunes := []rune(candidate)
		if abs(len(candidateRunes)-len(nameRunes)) > threshold {
			continue
		}
		distance := editDistance(nameRunes, candidateRunes)
		if distance > threshold {
			continue
		}
		if best == "" || distance < bestDistance || (distance == bestDistance && candidate < best) {
			best = candidate
			bestDistance = distance
		}
	}
	return best, best != ""
}

func suggestThreshold(name string) int {
	n := utf8.RuneCountInString(name)
	switch {
	case n < 3:
		return 0
	case n == 3:
		return 1
	default:
		return 2
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// editDistance computes the Levenshtein distance between two rune slices.
func editDistance(a, b []rune) int {
	if len(a) == 0 {
		return len(b)
	}
	if len(b) == 0 {
		return len(a)
	}
	previous := make([]int, len(b)+1)
	current := make([]int, len(b)+1)
	for j := range previous {
		previous[j] = j
	}
	for i := 1; i <= len(a); i++ {
		current[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			deletion := previous[j] + 1
			insertion := current[j-1] + 1
			substitution := previous[j-1] + cost
			best := deletion
			if insertion < best {
				best = insertion
			}
			if substitution < best {
				best = substitution
			}
			current[j] = best
		}
		previous, current = current, previous
	}
	return previous[len(b)]
}
