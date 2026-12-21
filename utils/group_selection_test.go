package utils

import (
	"errors"
	"testing"
)

func TestRetryAudienceGroupSelectionResumesCurrentGroupAfterReconnect(t *testing.T) {
	simulatedDisconnect := errors.New("simulated connection drop")
	attempts := 0
	waitCalls := 0
	resumeCalls := 0
	checked, disabled, err := retryAudienceGroupSelection(
		"group-a",
		func() (bool, bool, error) {
			attempts++
			if attempts == 1 {
				return false, false, simulatedDisconnect
			}
			return true, false, nil
		},
		func() { waitCalls++ },
		func(err error) bool {
			resumeCalls++
			return err == simulatedDisconnect
		},
	)
	if err != nil {
		t.Fatalf("retryAudienceGroupSelection() error = %v", err)
	}
	if !checked || disabled {
		t.Fatalf("retryAudienceGroupSelection() = (%t, %t), want (true, false)", checked, disabled)
	}
	if attempts != 2 || waitCalls != 2 || resumeCalls != 1 {
		t.Fatalf("attempts/waits/resumes = %d/%d/%d, want 2/2/1", attempts, waitCalls, resumeCalls)
	}
}

func TestRetryAudienceGroupSelectionReturnsNonConnectionError(t *testing.T) {
	wantErr := errors.New("simulated selection failure")
	attempts := 0
	_, _, err := retryAudienceGroupSelection(
		"group-a",
		func() (bool, bool, error) {
			attempts++
			return false, false, wantErr
		},
		func() {},
		func(error) bool { return false },
	)
	if err != wantErr {
		t.Fatalf("retryAudienceGroupSelection() error = %v, want %v", err, wantErr)
	}
	if attempts != 1 {
		t.Fatalf("selection attempts = %d, want 1", attempts)
	}
}

func TestAudienceGroupKeyDisambiguatesDuplicateNames(t *testing.T) {
	nameCounts := make(map[string]int)
	if got := audienceGroupKey("Group A", 0, nameCounts); got != "group a" {
		t.Fatalf("first audienceGroupKey() = %q, want %q", got, "group a")
	}
	if got := audienceGroupKey("group a", 1, nameCounts); got != "group a#2" {
		t.Fatalf("second audienceGroupKey() = %q, want %q", got, "group a#2")
	}
}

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
