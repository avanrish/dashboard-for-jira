package views

import "fmt"

// issueCount is in a .go file because templ copies the Go code of .templ files, with this directive,
// into generated files, where it would point at a label that is not there.
func issueCount(count int) string {
	// LINT.IfChange(issue_count)
	if count == 1 {
		return "1 issue"
	}
	return fmt.Sprintf("%d issues", count)
	// LINT.ThenChange(//internal/web/views/board.templ:issue_count)
}
