package domain

import "strings"

func normName(s string) string { return strings.Join(strings.Fields(strings.ToLower(s)), " ") }

// NamesMatch compares the name on the government record with the name the
// customer registered with. Case and extra spaces are ignored, middle names
// aren't compared, and a first/last swap is accepted because records vary in
// order.
func NamesMatch(recordFirst, recordLast, first, last string) (firstOK, lastOK bool) {
	rf, rl, f, l := normName(recordFirst), normName(recordLast), normName(first), normName(last)
	if rf == l && rl == f && f != "" && l != "" {
		return true, true // swapped
	}
	return rf != "" && rf == f, rl != "" && rl == l
}
