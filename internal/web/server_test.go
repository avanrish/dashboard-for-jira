package web

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/avanrish/dashboard-for-jira/internal/board"
)

type emptySource struct{}

func (emptySource) Board(context.Context, []int) (board.Board, error) {
	return board.Board{}, nil
}

type fixedSource board.Board

func (s fixedSource) Board(context.Context, []int) (board.Board, error) {
	return board.Board(s), nil
}

type sourceFunc func(ctx context.Context, quickFilterIDs []int) (board.Board, error)

func (f sourceFunc) Board(ctx context.Context, quickFilterIDs []int) (board.Board, error) {
	return f(ctx, quickFilterIDs)
}

func newTestHandler() http.Handler {
	return NewHandler(emptySource{}, slog.New(slog.DiscardHandler))
}

func TestOnlyLocalHostsAllowed(t *testing.T) {
	tests := []struct {
		host string
		want int
	}{
		{"localhost:8080", http.StatusOK},
		{"127.0.0.1:8080", http.StatusOK},
		{"[::1]:8080", http.StatusOK},
		{"localhost", http.StatusOK},
		{"evil.example", http.StatusForbidden},
		{"evil.example:8080", http.StatusForbidden},
		{"localhost.evil.example:8080", http.StatusForbidden},
	}
	handler := newTestHandler()
	for _, tt := range tests {
		t.Run(tt.host, func(t *testing.T) {
			request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			request.Host = tt.host
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			if recorder.Code != tt.want {
				t.Errorf("status = %d, want %d", recorder.Code, tt.want)
			}
		})
	}
}

func TestCrossOriginWritesRejected(t *testing.T) {
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://localhost:8080/", nil)
	request.Header.Set("Sec-Fetch-Site", "cross-site")
	recorder := httptest.NewRecorder()
	newTestHandler().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Errorf("status = %d, want %d", recorder.Code, http.StatusForbidden)
	}
}

func TestCollapsedEpicsRenderClosed(t *testing.T) {
	source := fixedSource{
		Columns: []string{"To Do"},
		Epics: []board.Epic{
			{Key: "ABC-1", Cells: [][]board.Group{nil}},
			{Key: "ABC-2", Cells: [][]board.Group{nil}},
			{Cells: [][]board.Group{nil}},
		},
	}
	tests := []struct {
		name   string
		cookie string
		want   map[string]bool
	}{
		{"no cookie", "", map[string]bool{"ABC-1": true, "ABC-2": true, "no-epic": true}},
		{"none collapsed", "collapsed_epics=", map[string]bool{"ABC-1": true, "ABC-2": true, "no-epic": true}},
		{"some collapsed", "collapsed_epics=ABC-2,no-epic", map[string]bool{"ABC-1": true, "ABC-2": false, "no-epic": false}},
		{"unknown epic", "collapsed_epics=XYZ-9", map[string]bool{"ABC-1": true, "ABC-2": true, "no-epic": true}},
	}
	handler := NewHandler(source, slog.New(slog.DiscardHandler))
	detailsTag := regexp.MustCompile(`<details[^>]*>`)
	epicAttribute := regexp.MustCompile(`data-epic="([^"]*)"`)
	openAttribute := regexp.MustCompile(`\sopen[\s>]`)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://localhost:8080/", nil)
			if tt.cookie != "" {
				request.Header.Set("Cookie", tt.cookie)
			}
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
			}

			open := map[string]bool{}
			for _, tag := range detailsTag.FindAllString(recorder.Body.String(), -1) {
				epic := epicAttribute.FindStringSubmatch(tag)
				if epic == nil {
					t.Fatalf("epic without data-epic: %s", tag)
				}
				open[epic[1]] = openAttribute.MatchString(tag)
			}
			if !maps.Equal(open, tt.want) {
				t.Errorf("open epics = %v, want %v", open, tt.want)
			}
		})
	}
}

func TestQuickFiltersFromAddress(t *testing.T) {
	var requested []int
	source := sourceFunc(func(_ context.Context, quickFilterIDs []int) (board.Board, error) {
		requested = quickFilterIDs
		return board.Board{QuickFilters: []board.QuickFilter{
			{ID: 5, Name: "Bugs"},
			{ID: 3, Name: "Only my issues", Active: true},
		}}, nil
	})
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://localhost:8080/?quickFilter=3&quickFilter=x&quickFilter=12", nil)
	recorder := httptest.NewRecorder()
	NewHandler(source, slog.New(slog.DiscardHandler)).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	if want := []int{3, 12}; !slices.Equal(requested, want) {
		t.Errorf("quick filters requested = %v, want %v", requested, want)
	}
	checkbox := regexp.MustCompile(`<input type="checkbox" name="quickFilter" value="(\d+)"( checked)?`)
	checked := map[string]bool{}
	for _, match := range checkbox.FindAllStringSubmatch(recorder.Body.String(), -1) {
		checked[match[1]] = match[2] != ""
	}
	if want := map[string]bool{"5": false, "3": true}; !maps.Equal(checked, want) {
		t.Errorf("checked quick filters = %v, want %v", checked, want)
	}
}

// htmx asks for a partial response when the quick filters change or the board refreshes, and gets only the board, or the error in its place.
func TestPartialRequestsGetOnlyTheBoard(t *testing.T) {
	failing := sourceFunc(func(context.Context, []int) (board.Board, error) {
		return board.Board{}, errors.New("Jira is down")
	})
	tests := []struct {
		name        string
		source      BoardSource
		requestType string // HX-Request-Type
		wantStatus  int
		wantPage    bool
		wantText    string
	}{
		{"page", emptySource{}, "", http.StatusOK, true, "No issues on this board."},
		{"board", emptySource{}, "partial", http.StatusOK, false, "No issues on this board."},
		{"whole page through htmx", emptySource{}, "full", http.StatusOK, true, "No issues on this board."},
		{"error page", failing, "", http.StatusInternalServerError, true, "Jira is down"},
		{"error in the board", failing, "partial", http.StatusInternalServerError, false, "Jira is down"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://localhost:8080/", nil)
			if tt.requestType != "" {
				request.Header.Set("HX-Request", "true")
				request.Header.Set("HX-Request-Type", tt.requestType)
			}
			recorder := httptest.NewRecorder()
			NewHandler(tt.source, slog.New(slog.DiscardHandler)).ServeHTTP(recorder, request)

			body := recorder.Body.String()
			if recorder.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", recorder.Code, tt.wantStatus)
			}
			if page := strings.Contains(body, "<html"); page != tt.wantPage {
				t.Errorf("whole page = %t, want %t", page, tt.wantPage)
			}
			if !strings.Contains(body, tt.wantText) {
				t.Errorf("body does not contain %q", tt.wantText)
			}
			if vary := recorder.Header().Values("Vary"); !slices.Contains(vary, "HX-Request-Type") {
				t.Errorf("Vary = %q, want HX-Request-Type", vary)
			}
		})
	}
}
