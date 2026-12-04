package board

import (
	"reflect"
	"testing"
)

func TestGroupSubtasks(t *testing.T) {
	story := Issue{Key: "A-1"}
	elsewhere := Parent{Key: "A-9"}
	subtaskOfStory := func(key string) Issue { return Issue{Key: key, Parent: Parent{Key: story.Key}} }
	subtaskElsewhere := func(key string) Issue { return Issue{Key: key, Parent: elsewhere} }
	bug := Issue{Key: "A-5"}

	tests := []struct {
		name   string
		issues []Issue
		want   []Group
	}{
		{
			name:   "subtasks follow their parent, even one ranked above it",
			issues: []Issue{subtaskOfStory("A-2"), bug, story, subtaskOfStory("A-3")},
			want: []Group{
				{Issue: &bug},
				{Issue: &story, Subtasks: []Issue{subtaskOfStory("A-2"), subtaskOfStory("A-3")}},
			},
		},
		{
			name:   "subtasks of a parent in another cell stay where the first of them is",
			issues: []Issue{subtaskElsewhere("A-10"), bug, subtaskElsewhere("A-11")},
			want: []Group{
				{Subtasks: []Issue{subtaskElsewhere("A-10"), subtaskElsewhere("A-11")}},
				{Issue: &bug},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := GroupSubtasks(tt.issues); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("GroupSubtasks() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
