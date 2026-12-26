package learner

import "slices"

const (
	focusWindow    = 30
	focusThreshold = 3
)

// WHY: only the categories a tutor can give a natural reason to use; a situation cannot be steered
// towards a missing word or a wrong meaning. The others still take their place in the window.
var focusable = []Category{
	CategoryWordOrder, CategoryAgreement, CategoryVerbForm, CategoryNounForm, CategoryFunctionWord,
}

// WHY: the newest wrong attempts are read first, so that on a tie the category met most recently
// wins. Supported and pinned attempts count here: an error is an error to practise, whatever it
// says about the level.
func Focus(attempts []Attempt) Category {
	counts := map[Category]int{}
	var newestFirst []Category
	seen := 0
	for i := len(attempts) - 1; i >= 0 && seen < focusWindow; i-- {
		a := attempts[i]
		if a.Outcome != OutcomeWrong || !a.scored() {
			continue
		}
		seen++
		if !slices.Contains(focusable, a.Category) {
			continue
		}
		if counts[a.Category] == 0 {
			newestFirst = append(newestFirst, a.Category)
		}
		counts[a.Category]++
	}
	var focus Category
	most := focusThreshold - 1
	for _, c := range newestFirst {
		if counts[c] > most {
			focus, most = c, counts[c]
		}
	}
	return focus
}
