package provider

import (
	"cmp"
	"slices"
	"strings"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/settings"
)

// The providers the user reaches for first: their models are the ones a
// picker shows at the top, in full, and every other model follows them by
// its name (this fork's own user, 12-11: kaixuan and local's models first,
// so they are found without a hunt through the rest).

// PreferredProviders are the providers whose models the pickers show first,
// by their ids, in the order the user listed them.
func PreferredProviders() []string {
	return slices.Clone(heldSettings().PreferredProviders)
}

// SetPreferredProviders saves the providers whose models the pickers show
// first: their ids, in the order the user listed them. One listed twice is
// kept once.
func SetPreferredProviders(ids []string) error {
	keep := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || slices.ContainsFunc(keep, func(k string) bool { return strings.EqualFold(k, id) }) {
			continue
		}
		keep = append(keep, id)
	}
	s := settings.Load()
	if slices.Equal(s.PreferredProviders, keep) {
		return nil
	}
	s.PreferredProviders = keep
	if err := settings.Save(s); err != nil {
		return err
	}
	catalog.Touched()
	return nil
}

// PickerOrder is es as agent's pickers offer them: the preferred
// providers' models first, then the rest, each by the model's name
// (PreferredFirst), when the user has preferred providers; else each
// provider's models the newest release first, as they were (NewestFirst).
// An order the user dragged is theirs and kept as it is (PickOrder's rule).
func PickerOrder(agent string, es []Entry) []Entry {
	if len(ModelOrder(agent)) > 0 {
		return es
	}
	if len(PreferredProviders()) == 0 {
		return NewestFirst(es)
	}
	return PreferredFirst(es)
}

// PreferredFirst is es in the order the pickers show them: the preferred
// providers' models first, then the rest, each by the model's name, the
// digits in a name read as numbers ("GPT-5.6" before "GPT-10"). Two models
// of one name keep the order the user listed their providers in. The
// routing groups keep their place in front: a group is picked as a model
// of its own.
func PreferredFirst(es []Entry) []Entry {
	rank := preferredRanks()
	out := make([]Entry, 0, len(es))
	mine, rest := make([]Entry, 0, len(es)), make([]Entry, 0, len(es))
	for _, e := range es {
		if e.Group != "" {
			out = append(out, e)
			continue
		}
		if _, ok := rank[e.providerID()]; ok {
			mine = append(mine, e)
			continue
		}
		rest = append(rest, e)
	}
	slices.SortStableFunc(mine, func(a, b Entry) int { return byName(a, b, rank) })
	slices.SortStableFunc(rest, func(a, b Entry) int { return byName(a, b, rank) })
	return append(append(out, mine...), rest...)
}

// preferredRanks are the preferred providers by the place the user listed
// them in, 0 for the first.
func preferredRanks() map[string]int {
	out := map[string]int{}
	for i, id := range PreferredProviders() {
		if _, ok := out[strings.ToLower(id)]; !ok {
			out[strings.ToLower(id)] = i
		}
	}
	return out
}

// byName compares two entries by the names the list gives their models, the
// digits in a name read as numbers, and the providers' own order deciding
// between two models of one name.
func byName(a, b Entry, rank map[string]int) int {
	if c := naturalCompare(modelName(a), modelName(b)); c != 0 {
		return c
	}
	if c := rankOf(a.providerID(), rank) - rankOf(b.providerID(), rank); c != 0 {
		return c
	}
	return strings.Compare(a.ID, b.ID)
}

// rankOf is the place the user listed the provider of that id in, -1 for a
// provider they didn't.
func rankOf(id string, rank map[string]int) int {
	if r, ok := rank[id]; ok {
		return r
	}
	return -1
}

// modelName is the name the list gives the entry's model: the user's own
// for it, else the vendor's, else its id.
func modelName(e Entry) string {
	return cmp.Or(e.PlainName(), e.Model, e.ID)
}

// providerID is the entry's provider's id, "" for an entry without one.
func (e Entry) providerID() string {
	if e.Provider == nil {
		return ""
	}
	return strings.ToLower(e.Provider.ID)
}

// naturalCompare compares two names the way a reader reads them: the digits
// in them as numbers, so "GPT-5.6" comes before "GPT-10", and the letters
// as letters, the case apart.
func naturalCompare(a, b string) int {
	la, lb := strings.ToLower(a), strings.ToLower(b)
	i, j := 0, 0
	for i < len(la) && j < len(lb) {
		if isDigit(la[i]) && isDigit(lb[j]) {
			si, sj := i, j
			for i < len(la) && isDigit(la[i]) {
				i++
			}
			for j < len(lb) && isDigit(lb[j]) {
				j++
			}
			na, nb := strings.TrimLeft(la[si:i], "0"), strings.TrimLeft(lb[sj:j], "0")
			if len(na) != len(nb) {
				if len(na) < len(nb) {
					return -1
				}
				return 1
			}
			if c := strings.Compare(na, nb); c != 0 {
				return c
			}
			continue
		}
		if la[i] != lb[j] {
			if la[i] < lb[j] {
				return -1
			}
			return 1
		}
		i++
		j++
	}
	switch {
	case i < len(la):
		return 1
	case j < len(lb):
		return -1
	}
	return 0
}
