package events

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrInvalidEvent     = errors.New("invalid event")
	ErrDuplicateEventID = errors.New("duplicate event id in request")
	ErrEventIDConflict  = errors.New("event id already has different content")
)

func Validate(event Event) error {
	if err := validateWireEvent(event.raw); err != nil {
		return err
	}
	if event.Type != "userAction" {
		return fmt.Errorf("%w: type must be userAction", ErrInvalidEvent)
	}
	if event.ID == "" {
		return fmt.Errorf("%w: id is required", ErrInvalidEvent)
	}
	if len(event.TargetIDs) == 0 {
		return fmt.Errorf("%w: targets are required", ErrInvalidEvent)
	}
	for _, id := range event.TargetIDs {
		if id == "" {
			return fmt.Errorf("%w: target id is required", ErrInvalidEvent)
		}
	}
	if len(event.Actions) == 0 {
		return fmt.Errorf("%w: actions are required", ErrInvalidEvent)
	}
	for _, action := range event.Actions {
		switch action.Action {
		case "addTag", "removeTag":
			if strings.TrimSpace(action.Value) == "" {
				return fmt.Errorf("%w: tag is required", ErrInvalidEvent)
			}
		case "comment":
			if err := validateComment(event, action); err != nil {
				return err
			}
		case "removeComment":
			if err := validateOneAction(event); err != nil {
				return err
			}
			if action.Value == "" {
				return fmt.Errorf("%w: comment id is required", ErrInvalidEvent)
			}
		default:
			return fmt.Errorf(
				"%w: unknown action %q", ErrInvalidEvent, action.Action,
			)
		}
	}
	return nil
}

func validateOneAction(event Event) error {
	if len(event.TargetIDs) != 1 || len(event.Actions) != 1 {
		return fmt.Errorf(
			"%w: a comment event has one target and one action", ErrInvalidEvent,
		)
	}
	return nil
}

func validateComment(event Event, action Action) error {
	if err := validateOneAction(event); err != nil {
		return err
	}
	length := utf8.RuneCountInString(strings.TrimSpace(action.Value))
	if length == 0 || length > MaxCommentLength {
		return fmt.Errorf(
			"%w: a comment is 1 to %d characters", ErrInvalidEvent, MaxCommentLength,
		)
	}
	return nil
}

func validateWireEvent(value *jsonValue) error {
	if value == nil {
		return nil
	}
	if value.kind != jsonObject {
		return fmt.Errorf("%w: event must be an object", ErrInvalidEvent)
	}
	for _, field := range []string{"type", "id"} {
		property, found := value.property(field)
		if found && property.kind != jsonString {
			return fmt.Errorf("%w: %s must be a string", ErrInvalidEvent, field)
		}
	}
	if date, found := value.property("date"); found && date.kind != jsonString {
		return fmt.Errorf("%w: date must be a string", ErrInvalidEvent)
	}
	targets, found := value.property("targetIds")
	if found {
		if targets.kind != jsonArray {
			return fmt.Errorf("%w: targetIds must be an array", ErrInvalidEvent)
		}
		for _, target := range targets.array {
			if target.kind != jsonString {
				return fmt.Errorf("%w: target id must be a string", ErrInvalidEvent)
			}
		}
	}
	actions, found := value.property("actions")
	if !found {
		return nil
	}
	if actions.kind != jsonArray {
		return fmt.Errorf("%w: actions must be an array", ErrInvalidEvent)
	}
	for _, action := range actions.array {
		if action.kind != jsonObject {
			return fmt.Errorf("%w: action must be an object", ErrInvalidEvent)
		}
		name, exists := action.property("action")
		if !exists || name.kind != jsonString {
			return fmt.Errorf("%w: action name must be a string", ErrInvalidEvent)
		}
		value, exists := action.property("value")
		if !exists || value.kind != jsonString {
			return fmt.Errorf("%w: action value must be a string", ErrInvalidEvent)
		}
	}
	return nil
}

func Accept(filename string, source []Event) ([]Event, error) {
	requested := make(map[string]struct{}, len(source))
	for _, event := range source {
		if err := Validate(event); err != nil {
			return nil, err
		}
		if _, found := requested[event.ID]; found {
			return nil, fmt.Errorf("%w: %q", ErrDuplicateEventID, event.ID)
		}
		requested[event.ID] = struct{}{}
	}
	if len(source) == 0 {
		return nil, nil
	}

	var accepted []Event
	err := withEventLock(filename, func() error {
		if isMissingOrEmpty(filename) {
			accepted = append([]Event(nil), source...)
			data, encodeErr := encodeEvents(accepted)
			if encodeErr != nil {
				return fmt.Errorf("%s: encode events: %w", filename, encodeErr)
			}
			return appendUnlocked(filename, data, time.Now())
		}
		database, err := readUnlocked(filename)
		if err != nil {
			return err
		}

		persisted := make(map[string][]Event, len(database.Data))
		for _, event := range database.Data {
			persisted[event.ID] = append(persisted[event.ID], event)
		}
		accepted = make([]Event, 0, len(source))
		for _, event := range source {
			existing := persisted[event.ID]
			if len(existing) == 0 {
				accepted = append(accepted, event)
				continue
			}
			for _, stored := range existing {
				if !sameEvent(stored, event) {
					return fmt.Errorf("%w: %q", ErrEventIDConflict, event.ID)
				}
			}
		}
		if len(accepted) == 0 {
			return nil
		}
		data, encodeErr := encodeEvents(accepted)
		if encodeErr != nil {
			return fmt.Errorf("%s: encode events: %w", filename, encodeErr)
		}
		return appendUnlocked(filename, data, time.Now())
	})
	if err != nil {
		return nil, err
	}
	return accepted, nil
}

func AcceptOne(filename string, event Event) (bool, error) {
	accepted, err := Accept(filename, []Event{event})
	return len(accepted) == 1, err
}

func sameEvent(left Event, right Event) bool {
	if left.Type != right.Type || left.ID != right.ID ||
		!slices.Equal(left.TargetIDs, right.TargetIDs) ||
		!slices.Equal(left.Actions, right.Actions) || left.User != right.User {
		return false
	}
	if left.Date == nil || right.Date == nil {
		return left.Date == nil && right.Date == nil
	}
	return *left.Date == *right.Date
}
