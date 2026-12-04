// Package board models a Kanban board independently of where its data comes from.
package board

type Board struct {
	Name         string
	Columns      []string
	Epics        []Epic // one per epic, then one without a Key for issues that have no epic
	QuickFilters []QuickFilter
}

// QuickFilter is a filter set up on the board in Jira. While it is active, the board shows only the issues it matches.
type QuickFilter struct {
	ID          int
	Name        string
	Description string
	Active      bool
}

// Epic holds the issues of one epic, split by column.
type Epic struct {
	Key     string
	Summary string
	URL     string
	Color   string    // one of Jira's epic colours, such as "purple" or "dark-teal"; empty when unset
	Cells   [][]Group // indexed like Board.Columns
}

// Group is an entry in a cell: an issue followed by its subtasks in that cell, which the board keeps together.
// Subtasks whose parent is in another cell, or not on the board, form a Group without an Issue.
type Group struct {
	Issue    *Issue
	Subtasks []Issue
}

type Issue struct {
	Key            string
	Summary        string
	Type           string
	Status         string
	StatusCategory StatusCategory
	Priority       string
	Assignee       string // display name
	AssigneeAvatar string
	Team           string
	Flagged        bool
	URL            string
	Parent         Parent // a subtask's parent; empty for other issues
	SubtaskCount   int    // all of the issue's subtasks, including those not on the board
	SubtasksDone   int
}

// Parent is the issue a subtask belongs to.
type Parent struct {
	Key     string
	Summary string
	Type    string
	URL     string
}

// StatusCategory groups statuses by how far along an issue is.
type StatusCategory int

const (
	ToDo StatusCategory = iota
	InProgress
	Done
)

// GroupSubtasks keeps the subtasks of each parent together in a cell, in the order of issues:
// right below their parent when it is in the cell, and otherwise where the first of them is.
func GroupSubtasks(issues []Issue) []Group {
	inCell := make(map[string]bool)
	subtasksOf := make(map[string][]Issue)
	for _, issue := range issues {
		inCell[issue.Key] = true
		if issue.Parent.Key != "" {
			subtasksOf[issue.Parent.Key] = append(subtasksOf[issue.Parent.Key], issue)
		}
	}

	var groups []Group
	placed := make(map[string]bool)
	for _, issue := range issues {
		switch parent := issue.Parent.Key; {
		case parent == "":
			groups = append(groups, Group{Issue: &issue, Subtasks: subtasksOf[issue.Key]})
		case !inCell[parent] && !placed[parent]:
			groups = append(groups, Group{Subtasks: subtasksOf[parent]})
			placed[parent] = true
		}
	}
	return groups
}

func (e Epic) IssueCount() int {
	count := 0
	for _, groups := range e.Cells {
		count += issueCount(groups)
	}
	return count
}

func (b Board) ColumnIssueCount(column int) int {
	count := 0
	for _, epic := range b.Epics {
		count += issueCount(epic.Cells[column])
	}
	return count
}

func issueCount(groups []Group) int {
	count := 0
	for _, group := range groups {
		count += len(group.Subtasks)
		if group.Issue != nil {
			count++
		}
	}
	return count
}
