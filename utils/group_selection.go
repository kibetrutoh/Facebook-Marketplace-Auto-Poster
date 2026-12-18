package utils

import "math/rand/v2"

const minimumAudienceGroupSelection = 20

var audienceGroupSelectionCycle groupSelectionCycle

type groupSelectionCycle struct {
	remaining []string
	members   map[string]struct{}
}

func (cycle *groupSelectionCycle) next(keys []string, limit int) []string {
	activeKeys := uniqueGroupKeys(keys)
	if len(activeKeys) == 0 {
		return nil
	}

	active := make(map[string]struct{}, len(activeKeys))
	for _, key := range activeKeys {
		active[key] = struct{}{}
	}

	if len(cycle.members) == 0 {
		cycle.members = active
		cycle.remaining = append([]string(nil), activeKeys...)
		rand.Shuffle(len(cycle.remaining), func(i, j int) {
			cycle.remaining[i], cycle.remaining[j] = cycle.remaining[j], cycle.remaining[i]
		})
		return selectionForLimit(cycle.remaining, activeKeys, limit)
	}

	for key := range cycle.members {
		if _, ok := active[key]; !ok {
			delete(cycle.members, key)
		}
	}

	remaining := cycle.remaining[:0]
	seenRemaining := make(map[string]struct{}, len(cycle.remaining))
	for _, key := range cycle.remaining {
		if _, ok := active[key]; !ok {
			continue
		}
		if _, duplicate := seenRemaining[key]; duplicate {
			continue
		}
		remaining = append(remaining, key)
		seenRemaining[key] = struct{}{}
	}
	cycle.remaining = remaining

	newKeys := make([]string, 0)
	for _, key := range activeKeys {
		if _, known := cycle.members[key]; known {
			continue
		}
		cycle.members[key] = struct{}{}
		newKeys = append(newKeys, key)
	}
	rand.Shuffle(len(newKeys), func(i, j int) {
		newKeys[i], newKeys[j] = newKeys[j], newKeys[i]
	})
	cycle.remaining = append(cycle.remaining, newKeys...)

	if len(cycle.remaining) == 0 {
		cycle.members = active
		cycle.remaining = append([]string(nil), activeKeys...)
		rand.Shuffle(len(cycle.remaining), func(i, j int) {
			cycle.remaining[i], cycle.remaining[j] = cycle.remaining[j], cycle.remaining[i]
		})
	}

	return selectionForLimit(cycle.remaining, activeKeys, limit)
}

func selectionForLimit(remaining []string, active []string, limit int) []string {
	selection := append([]string(nil), remaining...)
	if limit <= 0 || len(active) <= limit {
		return selection
	}

	if len(selection) >= limit {
		return selection[:limit]
	}

	repeats := append([]string(nil), active...)
	rand.Shuffle(len(repeats), func(i, j int) {
		repeats[i], repeats[j] = repeats[j], repeats[i]
	})
	selected := make(map[string]struct{}, len(selection))
	for _, key := range selection {
		selected[key] = struct{}{}
	}
	for _, key := range repeats {
		if _, exists := selected[key]; exists {
			continue
		}
		selected[key] = struct{}{}
		selection = append(selection, key)
		if len(selection) == limit {
			break
		}
	}
	return selection
}

func (cycle *groupSelectionCycle) markSelected(key string) {
	for index, remaining := range cycle.remaining {
		if remaining != key {
			continue
		}
		cycle.remaining = append(cycle.remaining[:index], cycle.remaining[index+1:]...)
		return
	}
}

func uniqueGroupKeys(keys []string) []string {
	unique := make([]string, 0, len(keys))
	seen := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		unique = append(unique, key)
	}
	return unique
}
