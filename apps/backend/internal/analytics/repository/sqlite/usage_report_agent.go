package sqlite

import (
	"strconv"
	"strings"
)

const usageUnknownAgent = "unknown"

var usageAgentConnectionSuffixes = [...]string{"-app-server", "-acp"}

func canonicalUsageAgentID(agent string) string {
	for _, suffix := range usageAgentConnectionSuffixes {
		if strings.HasSuffix(agent, suffix) {
			return strings.TrimSuffix(agent, suffix)
		}
	}
	return agent
}

func usageCanonicalAgentSQL(column string) string {
	value := "COALESCE(" + column + ", '')"
	var cases strings.Builder
	cases.WriteString("CASE")
	for _, suffix := range usageAgentConnectionSuffixes {
		cases.WriteString(" WHEN substr(")
		cases.WriteString(value)
		cases.WriteString(",length(")
		cases.WriteString(value)
		cases.WriteString(")-")
		cases.WriteString(strconv.Itoa(len(suffix)))
		cases.WriteString("+1)='")
		cases.WriteString(suffix)
		cases.WriteString("' THEN substr(")
		cases.WriteString(value)
		cases.WriteString(",1,length(")
		cases.WriteString(value)
		cases.WriteString(")-")
		cases.WriteString(strconv.Itoa(len(suffix)))
		cases.WriteString(")")
	}
	cases.WriteString(" ELSE ")
	cases.WriteString(value)
	cases.WriteString(" END")
	return cases.String()
}

func usageAgentFilter(filter string) (string, []any) {
	return usageAgentFilterColumn(filter, "c.agent_client")
}

func usageAgentFilterColumn(filter, column string) (string, []any) {
	if filter == "" {
		return "", nil
	}
	if filter == usageUnknownAgent {
		return `COALESCE(` + column + `,'')=''`, nil
	}
	return usageCanonicalAgentSQL(column) + "=?", []any{canonicalUsageAgentID(filter)}
}
