package jira

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/avanrish/dashboard-for-jira/internal/board"
)

// boardCacheTTL is how long a board reuses what changes rarely: its settings and quick filters, the site's fields,
// and the subtasks' parents and the epics' order and colours.
const boardCacheTTL = 5 * time.Minute

var boardFields = []string{"summary", "status", "issuetype", "priority", "assignee", "parent", "subtasks", "flagged"}

// recentlyDone hides finished issues not updated for 7 days, as the board in Jira does, which keeps long-lived boards short.
const recentlyDone = "statusCategory != Done OR updated >= -7d"

// BoardSource loads a Jira board with its issues grouped by epic, as the board in Jira shows them.
type BoardSource struct {
	Client  *Client
	BoardID int
}

// Board shows only the issues that match every quick filter whose ID is in quickFilterIDs, as Jira does;
// IDs of filters the board does not have are ignored.
func (s BoardSource) Board(ctx context.Context, quickFilterIDs []int) (board.Board, error) {
	var configuration BoardConfiguration
	var customFields CustomFields
	var quickFilters []QuickFilter
	var configurationErr, customFieldsErr, quickFiltersErr error
	var wait sync.WaitGroup
	cached := RequestOptions{CacheTTL: boardCacheTTL}
	wait.Go(func() { configuration, configurationErr = s.Client.BoardConfiguration(ctx, s.BoardID, cached) })
	wait.Go(func() { customFields, customFieldsErr = s.Client.CustomFields(ctx, cached) })
	wait.Go(func() { quickFilters, quickFiltersErr = s.Client.QuickFilters(ctx, s.BoardID, cached) })
	wait.Wait()
	// An expired token or a wrong site fails every request the same way, so report only the first error.
	if err := cmp.Or(configurationErr, customFieldsErr, quickFiltersErr); err != nil {
		return board.Board{}, fmt.Errorf("loading the settings of board %d: %w", s.BoardID, err)
	}

	boardQuickFilters := make([]board.QuickFilter, len(quickFilters))
	var quickFilterJQL string
	for i, filter := range quickFilters {
		active := slices.Contains(quickFilterIDs, filter.ID)
		boardQuickFilters[i] = board.QuickFilter{ID: filter.ID, Name: filter.Name, Description: filter.Description, Active: active}
		if active {
			quickFilterJQL += fmt.Sprintf(" AND (%s)", filter.JQL)
		}
	}

	columns := configuration.ColumnConfig.Columns
	// With the Kanban backlog on, Jira lists it as a first column named Backlog, which the board does not show.
	// The API has no flag for it: the features endpoint that reports it only works for team-managed boards.
	if configuration.Type == "kanban" && len(columns) > 0 && strings.EqualFold(columns[0].Name, "Backlog") {
		columns = columns[1:]
	}
	var statusIDs []string
	for _, column := range columns {
		for _, status := range column.Statuses {
			statusIDs = append(statusIDs, status.ID)
		}
	}
	if len(statusIDs) == 0 {
		result := buildBoard(configuration.Name, columns, nil, nil, nil, customFields, s.Client.IssueURL)
		result.QuickFilters = boardQuickFilters
		return result, nil
	}

	jql := fmt.Sprintf("status in (%s) AND (%s)%s", strings.Join(statusIDs, ", "), recentlyDone, quickFilterJQL)
	if configuration.SubQuery.Query != "" {
		jql = fmt.Sprintf("(%s) AND %s", configuration.SubQuery.Query, jql)
	}
	fields := boardFields
	if customFields.Team != "" {
		fields = append(slices.Clone(boardFields), customFields.Team)
	}
	// Fetch the issues on every load, so the cards are never stale. The searches below stay cached, but their URLs list
	// the IDs these issues mention, so they still go to Jira when a new epic or parent appears.
	issues, err := s.Client.BoardIssues(ctx, s.BoardID, jql, fields, RequestOptions{})
	if err != nil {
		return board.Board{}, fmt.Errorf("loading the issues of board %d: %w", s.BoardID, err)
	}

	var parents []Issue
	if ids := missingParents(issues); len(ids) > 0 {
		jql := fmt.Sprintf("id in (%s)", strings.Join(ids, ", "))
		parents, err = s.Client.SearchIssues(ctx, jql, []string{"parent"}, cached)
		if err != nil {
			return board.Board{}, fmt.Errorf("loading the parents of subtasks on board %d: %w", s.BoardID, err)
		}
	}
	epics := epicsByIssue(issues, parents)
	var rankedEpics []Issue
	if len(epics) > 0 {
		ids := make(map[string]bool)
		for _, epic := range epics {
			ids[epic.ID] = true
		}
		var epicFields []string
		if customFields.IssueColor != "" {
			epicFields = []string{customFields.IssueColor}
		}
		jql := fmt.Sprintf("id in (%s) ORDER BY Rank ASC", strings.Join(slices.Sorted(maps.Keys(ids)), ", "))
		rankedEpics, err = s.Client.SearchIssues(ctx, jql, epicFields, cached)
		if err != nil {
			return board.Board{}, fmt.Errorf("ordering the epics of board %d: %w", s.BoardID, err)
		}
	}
	result := buildBoard(configuration.Name, columns, issues, epics, rankedEpics, customFields, s.Client.IssueURL)
	result.QuickFilters = boardQuickFilters
	return result, nil
}
