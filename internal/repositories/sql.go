package repositories

import (
	"regexp"
	"strconv"
)

var parameter = regexp.MustCompile(`\?([0-9]*)`)

func flagValue(value bool) int {
	if value {
		return 1
	}
	return 0
}

// bindSQL numbers placeholders after composing a query from fixed SQL fragments.
func bindSQL(query string) string {
	index := 0
	return parameter.ReplaceAllStringFunc(query, func(match string) string {
		if len(match) > 1 {
			return "$" + match[1:]
		}
		index++
		return "$" + strconv.Itoa(index)
	})
}
