package markdown

import (
	"fmt"
	"strings"
	"time"

	jira "github.com/andygrunwald/go-jira"
)

func parseJiraTime(s string) string {
	t, err := time.Parse("2006-01-02T15:04:05.000-0700", s)
	if err != nil {
		return s
	}
	return t.Format("2006-01-02")
}

func Render(issue *jira.Issue) string {
	var sb strings.Builder
	f := issue.Fields

	fmt.Fprintf(&sb, "# [%s] %s\n\n", issue.Key, f.Summary)

	sb.WriteString("| Field | Value |\n")
	sb.WriteString("|-------|-------|\n")
	fmt.Fprintf(&sb, "| Type | %s |\n", f.Type.Name)
	fmt.Fprintf(&sb, "| Status | %s |\n", f.Status.Name)
	if f.Priority != nil {
		fmt.Fprintf(&sb, "| Priority | %s |\n", f.Priority.Name)
	}
	if f.Assignee != nil {
		fmt.Fprintf(&sb, "| Assignee | %s |\n", f.Assignee.DisplayName)
	} else {
		sb.WriteString("| Assignee | Unassigned |\n")
	}
	if f.Reporter != nil {
		fmt.Fprintf(&sb, "| Reporter | %s |\n", f.Reporter.DisplayName)
	}
	fmt.Fprintf(&sb, "| Created | %s |\n", time.Time(f.Created).Format("2006-01-02"))
	fmt.Fprintf(&sb, "| Updated | %s |\n\n", time.Time(f.Updated).Format("2006-01-02"))

	if f.Description != "" {
		sb.WriteString("## Description\n\n")
		sb.WriteString(f.Description)
		sb.WriteString("\n\n")
	}

	if f.Comments != nil && len(f.Comments.Comments) > 0 {
		sb.WriteString("## Comments\n\n")
		for _, c := range f.Comments.Comments {
			created := parseJiraTime(c.Created)
			fmt.Fprintf(&sb, "### %s — %s\n\n", c.Author.DisplayName, created)
			sb.WriteString(c.Body)
			sb.WriteString("\n\n")
		}
	}

	return sb.String()
}
