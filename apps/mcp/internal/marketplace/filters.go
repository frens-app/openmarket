package marketplace

import (
	"strings"
	"unicode"
)

func matchesPrice(price *float64, input SearchInput) bool {
	if input.MinPrice == nil && input.MaxPrice == nil {
		return true
	}
	return price != nil && (input.MinPrice == nil || *price >= *input.MinPrice) &&
		(input.MaxPrice == nil || *price <= *input.MaxPrice)
}

// Missing or unfamiliar delivery options are inconclusive.
func shippingOnly(types []string) bool {
	for _, mode := range types {
		switch strings.ToUpper(mode) {
		case "SHIPPING", "SHIPPING_ONSITE":
		default:
			return false
		}
	}
	return len(types) != 0
}

type keywords map[string]bool

// Reject obvious mismatches locally. Keep partial matches, common synonyms
// and short model names. Don't assume whitespace tokenization for all scripts.
func productTerms(s string) keywords {
	words := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
	terms := make(keywords)
	for _, w := range words {
		switch w {
		case "a", "an", "the", "and", "with", "for", "of", "in", "new", "used":
			continue
		}
		if strings.HasSuffix(w, "ches") || strings.HasSuffix(w, "xes") || strings.HasSuffix(w, "sses") {
			w = strings.TrimSuffix(w, "es")
		} else if len(w) > 3 && !strings.HasSuffix(w, "ss") {
			w = strings.TrimSuffix(w, "s")
		}
		switch w {
		case "bicycle":
			w = "bike"
		case "couch":
			w = "sofa"
		case "tv":
			w = "television"
		}
		terms[w] = true
	}
	return terms
}

func (terms keywords) match(l Listing) bool {
	if len(terms) == 0 {
		return true
	}
	content := l.Title + " " + l.Description
	for term := range terms {
		if strings.ContainsFunc(term, func(r rune) bool {
			return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai)
		}) && strings.Contains(content, term) {
			return true
		}
	}
	for w := range productTerms(content) {
		if terms[w] {
			return true
		}
	}
	return false
}
