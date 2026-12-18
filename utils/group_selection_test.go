package utils

import "testing"

func TestGroupSelectionCycleUsesEachGroupBeforeRepeating(t *testing.T) {
	cycle := groupSelectionCycle{}
	groups := []string{"group-a", "group-b", "group-c", "group-d", "group-e"}

	firstBatch := cycle.next(groups, minimumAudienceGroupSelection)
	if len(firstBatch) != len(groups) {
		t.Fatalf("first batch has %d groups, want %d", len(firstBatch), len(groups))
	}

	selected := map[string]struct{}{}
	for _, key := range firstBatch[:2] {
		selected[key] = struct{}{}
		cycle.markSelected(key)
	}

	secondBatch := cycle.next(groups, minimumAudienceGroupSelection)
	if len(secondBatch) != len(groups)-2 {
		t.Fatalf("second batch has %d groups, want %d", len(secondBatch), len(groups)-2)
	}
	for _, key := range secondBatch {
		if _, repeated := selected[key]; repeated {
			t.Fatalf("group %q was selected again before all groups were used", key)
		}
		cycle.markSelected(key)
	}

	nextCycle := cycle.next(groups, minimumAudienceGroupSelection)
	if len(nextCycle) != len(groups) {
		t.Fatalf("next cycle has %d groups, want all %d groups", len(nextCycle), len(groups))
	}
}

func TestGroupSelectionCycleSelectsExactlyTwentyGroups(t *testing.T) {
	cycle := groupSelectionCycle{}
	groups := make([]string, 25)
	for index := range groups {
		groups[index] = string(rune('a' + index))
	}

	firstBatch := cycle.next(groups, minimumAudienceGroupSelection)
	if len(firstBatch) != minimumAudienceGroupSelection {
		t.Fatalf("first batch has %d groups, want %d", len(firstBatch), minimumAudienceGroupSelection)
	}
	for _, key := range firstBatch {
		cycle.markSelected(key)
	}

	secondBatch := cycle.next(groups, minimumAudienceGroupSelection)
	if len(secondBatch) != minimumAudienceGroupSelection {
		t.Fatalf("second batch has %d groups, want %d", len(secondBatch), minimumAudienceGroupSelection)
	}
	seen := make(map[string]struct{}, len(secondBatch))
	for _, key := range secondBatch {
		if _, duplicate := seen[key]; duplicate {
			t.Fatalf("group %q appears more than once in the same batch", key)
		}
		seen[key] = struct{}{}
	}
}

func TestGroupSelectionCycleCanSelectAllGroupsWithoutLimit(t *testing.T) {
	cycle := groupSelectionCycle{}
	groups := make([]string, 25)
	for index := range groups {
		groups[index] = string(rune('a' + index))
	}

	firstBatch := cycle.next(groups, minimumAudienceGroupSelection)
	for _, key := range firstBatch {
		cycle.markSelected(key)
	}

	unlimitedBatch := cycle.next(groups, 0)
	if len(unlimitedBatch) != len(groups)-len(firstBatch) {
		t.Fatalf(
			"unlimited batch has %d groups, want %d",
			len(unlimitedBatch),
			len(groups)-len(firstBatch),
		)
	}
}

func TestGroupSelectionCycleDoesNotRepeatWhenFewerThanTwentyGroups(t *testing.T) {
	cycle := groupSelectionCycle{}
	groups := []string{"group-a", "group-b", "group-c"}

	firstBatch := cycle.next(groups, minimumAudienceGroupSelection)
	if len(firstBatch) != len(groups) {
		t.Fatalf("first batch has %d groups, want %d", len(firstBatch), len(groups))
	}
}

func TestPrioritizeAudienceGroupOrderIncludesEveryVisibleGroup(t *testing.T) {
	visible := []string{"group-a", "group-b", "group-c", "group-d"}
	unique := []string{"group-c", "group-a", "group-c"}

	order := prioritizeAudienceGroupOrder(visible, unique)
	want := []string{"group-c", "group-a", "group-b", "group-d"}

	if len(order) != len(want) {
		t.Fatalf("order has %d groups, want %d", len(order), len(want))
	}
	for index, key := range want {
		if order[index] != key {
			t.Fatalf("order[%d] is %q, want %q", index, order[index], key)
		}
	}
}
