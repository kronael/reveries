package events

func Apply(entries []*Taggable, source []Event) []*Taggable {
	byID := make(map[string][]*Taggable)
	for _, entry := range entries {
		byID[entry.ID] = append(byID[entry.ID], entry)
	}

	changed := make([]*Taggable, 0)
	for _, event := range source {
		if !valid(event) || isCollectionEvent(event) {
			continue
		}
		targets := make([]*Taggable, 0)
		for _, id := range event.TargetIDs {
			for _, entry := range byID[id] {
				if !contains(entry.AppliedEventIDs, event.ID) {
					targets = append(targets, entry)
				}
			}
		}
		for _, entry := range targets {
			entryChanged := false
			for _, action := range event.Actions {
				entryChanged = applyAction(entry, action) || entryChanged
			}
			if entry.AppliedEventIDs == nil {
				ids := make([]string, 0, 1)
				entry.AppliedEventIDs = &ids
			}
			entry.appliedSet = true
			*entry.AppliedEventIDs = append(*entry.AppliedEventIDs, event.ID)
			if !entryChanged {
				continue
			}
			if !containsEntry(changed, entry) {
				changed = append(changed, entry)
			}
			applyDate(entry, event.Date)
		}
	}
	return changed
}

func valid(event Event) bool {
	return event.Type == "userAction" &&
		len(event.TargetIDs) > 0 && len(event.Actions) > 0
}

func applyAction(entry *Taggable, action Action) bool {
	switch action.Action {
	case "addTag":
		if entry.Tags == nil {
			tags := make([]string, 0, 1)
			entry.Tags = &tags
		}
		entry.tagsSet = true
		for _, tag := range *entry.Tags {
			if tag == action.Value {
				return false
			}
		}
		*entry.Tags = append(*entry.Tags, action.Value)
		return true
	case "removeTag":
		if entry.Tags == nil || len(*entry.Tags) == 0 {
			return false
		}
		for index, tag := range *entry.Tags {
			if tag == action.Value {
				copy((*entry.Tags)[index:], (*entry.Tags)[index+1:])
				*entry.Tags = (*entry.Tags)[:len(*entry.Tags)-1]
				return true
			}
		}
	}
	return false
}

func applyDate(entry *Taggable, date *string) {
	if date == nil || *date == "" {
		return
	}
	if entry.Updated == nil || *entry.Updated == "" || *entry.Updated < *date {
		value := *date
		entry.Updated = &value
		entry.updatedSet = true
	}
}

func contains(values *[]string, target string) bool {
	if values == nil {
		return false
	}
	for _, value := range *values {
		if value == target {
			return true
		}
	}
	return false
}

func containsEntry(entries []*Taggable, target *Taggable) bool {
	for _, entry := range entries {
		if entry == target {
			return true
		}
	}
	return false
}

func isCollectionEvent(event Event) bool {
	if len(event.Actions) == 0 {
		return false
	}
	for _, action := range event.Actions {
		if action.Action != "putCollection" && action.Action != "deleteCollection" {
			return false
		}
	}
	return true
}
