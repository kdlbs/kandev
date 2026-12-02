package api

import "strings"

func unescapeMountInfo(value string) string {
	return strings.NewReplacer(
		`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`,
	).Replace(value)
}
