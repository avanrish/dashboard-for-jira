package jira

import (
	"cmp"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/avanrish/dashboard-for-jira/internal/board"
)

// epicLevel is the IssueType.HierarchyLevel of epics; standard issues are 0 and subtasks -1.
const epicLevel = 1

// epicColors lists Jira's epic colours in the order of their codes, ghx-label-1 to ghx-label-14.
var epicColors = []string{
	// LINT.IfChange(epic_colors)
	"dark-gray", "dark-yellow", "yellow", "dark-blue", "dark-teal", "green", "purple",
	"dark-purple", "orange", "blue", "teal", "gray", "dark-green", "dark-orange",
	// LINT.ThenChange(
	//     //internal/web/views/board.templ:epic_colors,
	//     //internal/web/tailwind.css:epic_colors,
	// )
}

// missingParents returns the IDs of subtasks' parents that are not among issues, such as stories in the backlog.
// epicsByIssue needs them to find the subtasks' epics.
func missingParents(issues []Issue) []string {
	keys := make(map[string]bool)
	for _, issue := range issues {
		keys[issue.Key] = true
	}
	ids := make(map[string]bool)
	for _, issue := range issues {
		if parent := issue.Fields.Parent; parent != nil && parent.Fields.IssueType.HierarchyLevel < epicLevel && !keys[parent.Key] {
			ids[parent.ID] = true
		}
	}
	return slices.Sorted(maps.Keys(ids))
}

// epicsByIssue maps issue keys to their epics. A subtask's parent is a standard issue, so a subtask takes that issue's epic.
// parents holds the parents that missingParents reports, with their parent field.
func epicsByIssue(issues, parents []Issue) map[string]*Parent {
	epics := make(map[string]*Parent)
	for _, issue := range slices.Concat(issues, parents) {
		if parent := issue.Fields.Parent; parent != nil && parent.Fields.IssueType.HierarchyLevel == epicLevel {
			epics[issue.Key] = parent
		}
	}
	for _, issue := range issues {
		if parent := issue.Fields.Parent; parent != nil && epics[issue.Key] == nil && epics[parent.Key] != nil {
			epics[issue.Key] = epics[parent.Key]
		}
	}
	return epics
}

// buildBoard puts each issue in its status's column under its epic.
// Only epics with issues are shown, ordered like rankedEpics, which also holds their colours.
func buildBoard(
	name string, columns []BoardColumn, issues []Issue, epics map[string]*Parent, rankedEpics []Issue,
	customFields CustomFields, issueURL func(key string) string,
) board.Board {
	result := board.Board{Name: name}
	columnOfStatus := make(map[string]int)
	for i, column := range columns {
		result.Columns = append(result.Columns, column.Name)
		for _, status := range column.Statuses {
			columnOfStatus[status.ID] = i
		}
	}

	positionOfEpic := make(map[string]int)
	colorOfEpic := make(map[string]string)
	for i, epic := range rankedEpics {
		positionOfEpic[epic.ID] = i
		colorOfEpic[epic.ID] = epicColor(epic.Fields.All[customFields.IssueColor])
	}

	boardEpics := make(map[string]*board.Epic)
	var epicIDs []string
	withoutEpic := &board.Epic{}
	cells := make(map[*board.Epic][][]board.Issue)
	for _, issue := range issues {
		column, onBoard := columnOfStatus[issue.Fields.Status.ID]
		if !onBoard || issue.Fields.IssueType.HierarchyLevel == epicLevel {
			continue
		}
		epic := withoutEpic
		if parent := epics[issue.Key]; parent != nil {
			epic = boardEpics[parent.ID]
			if epic == nil {
				epic = &board.Epic{
					Key: parent.Key, Summary: parent.Fields.Summary, URL: issueURL(parent.Key),
					Color: colorOfEpic[parent.ID],
				}
				boardEpics[parent.ID] = epic
				epicIDs = append(epicIDs, parent.ID)
			}
		}
		if cells[epic] == nil {
			cells[epic] = make([][]board.Issue, len(columns))
		}
		cells[epic][column] = append(cells[epic][column], cardOf(issue, customFields.Team, issueURL))
	}

	for epic, issues := range cells {
		epic.Cells = make([][]board.Group, len(columns))
		for column, cell := range issues {
			epic.Cells[column] = board.GroupSubtasks(cell)
		}
	}

	position := func(epicID string) int {
		if i, ok := positionOfEpic[epicID]; ok {
			return i
		}
		return len(rankedEpics)
	}
	slices.SortStableFunc(epicIDs, func(a, b string) int { return cmp.Compare(position(a), position(b)) })
	for _, id := range epicIDs {
		result.Epics = append(result.Epics, *boardEpics[id])
	}
	if withoutEpic.IssueCount() > 0 {
		result.Epics = append(result.Epics, *withoutEpic)
	}
	return result
}

// epicColor turns an issue colour value, a code such as ghx-label-7 or a name such as "dark_blue", into one of epicColors.
// It returns "" for no colour or an unknown one.
func epicColor(value json.RawMessage) string {
	var color string
	if value == nil || json.Unmarshal(value, &color) != nil {
		return ""
	}
	color = strings.ToLower(strings.TrimSpace(color))
	if code, ok := strings.CutPrefix(color, "ghx-label-"); ok {
		if n, err := strconv.Atoi(code); err == nil && n >= 1 && n <= len(epicColors) {
			return epicColors[n-1]
		}
		return ""
	}
	color = strings.NewReplacer("_", "-", " ", "-", "grey", "gray").Replace(color)
	if slices.Contains(epicColors, color) {
		return color
	}
	return ""
}

func cardOf(issue Issue, teamField string, issueURL func(key string) string) board.Issue {
	card := board.Issue{
		Key:     issue.Key,
		Summary: issue.Fields.Summary,
		Type:    issue.Fields.IssueType.Name,
		Status:  issue.Fields.Status.Name,
		Flagged: issue.Fields.Flagged,
		URL:     issueURL(issue.Key),
	}
	switch issue.Fields.Status.StatusCategory.Key {
	case "indeterminate":
		card.StatusCategory = board.InProgress
	case "done":
		card.StatusCategory = board.Done
	}
	if issue.Fields.Priority != nil {
		card.Priority = issue.Fields.Priority.Name
	}
	if parent := issue.Fields.Parent; parent != nil && parent.Fields.IssueType.HierarchyLevel < epicLevel {
		card.Parent = board.Parent{
			Key: parent.Key, Summary: parent.Fields.Summary, Type: parent.Fields.IssueType.Name, URL: issueURL(parent.Key),
		}
	}
	card.SubtaskCount = len(issue.Fields.Subtasks)
	for _, subtask := range issue.Fields.Subtasks {
		if subtask.Fields.Status.StatusCategory.Key == "done" {
			card.SubtasksDone++
		}
	}
	if issue.Fields.Assignee != nil {
		card.Assignee = issue.Fields.Assignee.DisplayName
		card.AssigneeAvatar = issue.Fields.Assignee.AvatarURLs["48x48"]
	}
	if value := issue.Fields.All[teamField]; teamField != "" && value != nil {
		var team struct {
			Name string `json:"name"`
		}
		// A value in another shape leaves the team blank rather than failing the whole board.
		if json.Unmarshal(value, &team) == nil {
			card.Team = team.Name
		}
	}
	return card
}
