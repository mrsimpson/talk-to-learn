package analysis

import (
	"strconv"
	"strings"
)

// WHY: the first S1 run misfiled benign surface differences as "other" — whisper wrote "gerne"
// where the corpus says "gern", and "21" where it says "einundzwanzig". Those are the same
// meaning, not errors, and a whole-sentence match read them as mismatches (it even hid B2's real
// correction behind "gerne"). Canonicalizing the benign variants before comparing is the fix;
// the map grows as a corpus reveals more.
var benignVariants = map[string]string{
	"gerne": "gern",
}

// WHY: German number words become digits so "einundzwanzig" and "21" compare equal. The unit
// map feeds the "XundY" compounds (einundzwanzig = 1 + 20); standalone conversion deliberately
// skips "ein"/"eine", which are articles, not numbers — converting those would corrupt every
// "ein Brot" in the corpus.
var numUnits = map[string]int{
	"ein": 1, "zwei": 2, "drei": 3, "vier": 4, "fünf": 5,
	"sechs": 6, "sieben": 7, "acht": 8, "neun": 9,
}

var numTeens = map[string]int{
	"zehn": 10, "elf": 11, "zwölf": 12, "dreizehn": 13, "vierzehn": 14,
	"fünfzehn": 15, "sechzehn": 16, "siebzehn": 17, "achtzehn": 18, "neunzehn": 19,
}

var numTens = map[string]int{
	"zwanzig": 20, "dreißig": 30, "vierzig": 40, "fünfzig": 50,
	"sechzig": 60, "siebzig": 70, "achtzig": 80, "neunzig": 90,
}

// numberWordValue converts one German number word to its value. Compounds ("einundzwanzig")
// split on "und"; teens, tens and "hundert" stand alone; standalone units convert EXCEPT "ein"
// (the article). Anything else — including words that merely contain "und" — is left alone.
func numberWordValue(tok string) (int, bool) {
	if i := strings.Index(tok, "und"); i > 0 {
		if u, ok := numUnits[tok[:i]]; ok {
			if t, ok := numTens[tok[i+3:]]; ok {
				return u + t, true
			}
		}
	}
	if v, ok := numTeens[tok]; ok {
		return v, true
	}
	if v, ok := numTens[tok]; ok {
		return v, true
	}
	if tok == "hundert" {
		return 100, true
	}
	if tok == "eins" {
		return 1, true
	}
	if v, ok := numUnits[tok]; ok && tok != "ein" {
		return v, true
	}
	return 0, false
}

// normalizeNumbers rewrites every number word in the text to its digit form; digit tokens pass
// through, so "21" and "einundzwanzig" both land on "21".
func normalizeNumbers(text string) string {
	tokens := strings.Fields(text)
	for i, tok := range tokens {
		if v, ok := numberWordValue(tok); ok {
			tokens[i] = strconv.Itoa(v)
		}
	}
	return strings.Join(tokens, " ")
}

func applyVariants(text string) string {
	tokens := strings.Fields(text)
	for i, tok := range tokens {
		if v, ok := benignVariants[tok]; ok {
			tokens[i] = v
		}
	}
	return strings.Join(tokens, " ")
}

// canonical is the comparison form: case and punctuation folded, number words to digits, benign
// variants unified. Two sentences that mean the same thing with benign surface differences
// canonicalize to the same string; a real error does not.
func canonical(s string) string {
	return applyVariants(normalizeNumbers(normalize(s)))
}
