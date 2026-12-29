package main

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"

	"github.com/kronael/reveries/go/internal/plugins"
	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/stories"
)

func listName(text string) (title string, nameable bool, orderOffset *int) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return "All photos", false, nil
	}
	parsed, err := plugins.ParseSearch(text)
	if err != nil {
		return trimmed, false, nil
	}
	if parsed.HasOrderBy {
		orderOffset = &parsed.OrderBy.Offset
		trimmed = strings.TrimSpace(string(utf16.Decode(utf16.Encode([]rune(text))[:*orderOffset])))
	}
	return listTitle(trimmed, parsed), hasRequiredFace(parsed), orderOffset
}

func hasRequiredFace(node *query.Node) bool {
	switch node.Type {
	case "keyValue":
		return node.Key == "face"
	case "query", "paren":
		child, _ := node.Value.(*query.Node)
		return child != nil && hasRequiredFace(child)
	case "terms", "and":
		return slices.ContainsFunc(node.Value.([]*query.Node), hasRequiredFace)
	default:
		return false
	}
}

func listTitle(text string, parsed *query.Node) string {
	root, _ := parsed.Value.(*query.Node)
	if root == nil {
		return "All photos"
	}
	if date := dateTitle(root); date != "" {
		return date
	}
	terms := []*query.Node{root}
	if root.Type == "terms" {
		terms = root.Value.([]*query.Node)
	}
	if !slices.ContainsFunc(terms, func(term *query.Node) bool { return term.Type != "text" && term.Type != "value" }) {
		return "Results for “" + text + "”"
	}

	first := terms[0]
	cut := strings.IndexFunc(text, unicode.IsSpace)
	if len(terms) > 1 && cut > 0 && first.Type == "keyValue" && (first.Key == "similar" || first.Key == "face") {
		return termLabel(first) + " · " + strings.TrimSpace(text[cut:])
	}
	labels := []string{}
	for _, term := range terms {
		label := termLabel(term)
		if label == "" || len(terms) > 1 && term.Type != "paren" {
			return text
		}
		// "Our trip, 18 May 2024" says 2024 already.
		if len(labels) == 1 && strings.Contains(label+" /", " "+labels[0]+" /") {
			labels = nil
		}
		labels = append(labels, label)
	}
	return strings.Join(labels, " · ")
}

func termLabel(term *query.Node) string {
	if term.Type == "paren" {
		inner, _ := term.Value.(*query.Node)
		if inner == nil {
			return ""
		}
		term = inner
	}
	if date := dateTitle(term); date != "" {
		return date
	}
	value := termValue(term)
	if value == "" {
		return ""
	}
	switch term.Key {
	case "path":
		if value == trashFolder {
			return trashFolder
		}
		if name := stories.FolderName(value); name != value {
			return name
		}
		return "Folder " + value
	case "tag":
		if owner := tagOwner(value); owner != "" {
			return "Tag " + strings.TrimPrefix(value, "@"+owner+"/") + " · " + owner
		}
		kind, title := browseTag(value)
		if kind == "person" || kind == "journey" {
			return title
		}
		return "Tag " + value
	case "city":
		return value
	case "object":
		if value == "person" {
			return "Photos with people"
		}
	case "type":
		if value == "video" {
			return "Videos"
		}
	case "similar":
		return "Similar photos"
	case "face":
		return "Unnamed person"
	case "person":
		return "Merged person"
	case "story":
		return stories.Title(value)
	}
	return ""
}

// termValue is the plain value a term asks its key to equal, or empty.
func termValue(term *query.Node) string {
	if term.Type != "keyValue" && (term.Type != "cmp" || term.Operation != "=") {
		return ""
	}
	node, _ := term.Value.(*query.Node)
	if node == nil || node.Type != "value" && node.Type != "text" {
		return ""
	}
	value, _ := node.Value.(string)
	return value
}

// dateTitle names the year, month, day or range of days that node asks for, or is empty.
func dateTitle(node *query.Node) string {
	if node.Type == "inRange" && node.Key == "date" {
		return rangeTitle(node)
	}
	terms := []*query.Node{node}
	if node.Type == "terms" {
		terms = node.Value.([]*query.Node)
	}
	keys := []string{"year", "month", "day"}
	if len(terms) > len(keys) {
		return ""
	}
	values := []string{}
	for index, term := range terms {
		if term.Key != keys[index] {
			return ""
		}
		values = append(values, termValue(term))
	}
	last := len(values) - 1
	date, err := time.Parse([]string{"2006", "2006-1", "2006-1-2"}[last], strings.Join(values, "-"))
	if err != nil {
		return ""
	}
	return date.Format([]string{"2006", "January 2006", "2 January 2006"}[last])
}

func rangeTitle(node *query.Node) string {
	days := []string{}
	for _, bound := range node.Value.([]*query.Node) {
		value, _ := bound.Value.(string)
		day, err := time.Parse(time.DateOnly, value)
		if err != nil {
			return ""
		}
		days = append(days, day.Format("2 January 2006"))
	}
	return strings.Join(slices.Compact(days), " to ")
}

func dayQuery(date string) string {
	day := date[:min(len(date), 10)]
	if _, err := time.Parse(time.DateOnly, day); err != nil {
		return ""
	}
	return fmt.Sprintf("year:%s month:%s day:%s", day[:4], day[5:7], day[8:10])
}
