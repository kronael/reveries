package index

import (
	"fmt"
	"regexp"
	"strings"
)

type IgnoreMatcher struct {
	patterns []ignorePattern
}

type ignorePattern struct {
	negated       bool
	directoryOnly bool
	expression    *regexp.Regexp
}

// NewIgnoreMatcher parses gitignore lines; a nil matcher excludes nothing.
func NewIgnoreMatcher(lines []string) (*IgnoreMatcher, error) {
	matcher := &IgnoreMatcher{}
	for lineNumber, line := range lines {
		pattern, ok, err := parseIgnorePattern(line)
		if err != nil {
			return nil, fmt.Errorf("invalid exclude pattern on line %d: %w", lineNumber+1, err)
		}
		if ok {
			matcher.patterns = append(matcher.patterns, pattern)
		}
	}
	return matcher, nil
}

func parseIgnorePattern(line string) (ignorePattern, bool, error) {
	line = strings.TrimSuffix(line, "\r")
	line = trimUnescapedSpaces(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return ignorePattern{}, false, nil
	}
	negated := strings.HasPrefix(line, "!")
	if negated {
		line = strings.TrimPrefix(line, "!")
	} else if strings.HasPrefix(line, `\!`) || strings.HasPrefix(line, `\#`) {
		line = line[1:]
	}
	directoryOnly := hasUnescapedSuffix(line, '/')
	if directoryOnly {
		line = strings.TrimSuffix(line, "/")
	}
	anchored := strings.HasPrefix(line, "/")
	line = strings.TrimPrefix(line, "/")
	if line == "" {
		return ignorePattern{}, false, nil
	}
	expression, err := ignoreRegexp(line, anchored || strings.Contains(line, "/"))
	if err != nil {
		return ignorePattern{}, false, err
	}
	return ignorePattern{
		negated: negated, directoryOnly: directoryOnly,
		expression: expression,
	}, true, nil
}

func trimUnescapedSpaces(value string) string {
	for strings.HasSuffix(value, " ") {
		backslashes := 0
		for index := len(value) - 2; index >= 0 && value[index] == '\\'; index-- {
			backslashes++
		}
		if backslashes%2 == 1 {
			value = value[:len(value)-2] + " "
			break
		}
		value = strings.TrimSuffix(value, " ")
	}
	return value
}

func hasUnescapedSuffix(value string, suffix byte) bool {
	if value == "" || value[len(value)-1] != suffix {
		return false
	}
	backslashes := 0
	for index := len(value) - 2; index >= 0 && value[index] == '\\'; index-- {
		backslashes++
	}
	return backslashes%2 == 0
}

func ignoreRegexp(pattern string, hasSlash bool) (*regexp.Regexp, error) {
	var expression strings.Builder
	if hasSlash {
		expression.WriteByte('^')
	} else {
		expression.WriteString(`^(?:.*/)?`)
	}
	for index := 0; index < len(pattern); index++ {
		char := pattern[index]
		switch char {
		case '\\':
			if index+1 < len(pattern) {
				index++
				expression.WriteString(regexp.QuoteMeta(pattern[index : index+1]))
			} else {
				expression.WriteString(`\\`)
			}
		case '*':
			if index+1 < len(pattern) && pattern[index+1] == '*' {
				for index+1 < len(pattern) && pattern[index+1] == '*' {
					index++
				}
				if index+1 < len(pattern) && pattern[index+1] == '/' {
					index++
					expression.WriteString(`(?:.*/)?`)
				} else {
					expression.WriteString(`.*`)
				}
			} else {
				expression.WriteString(`[^/]*`)
			}
		case '?':
			expression.WriteString(`[^/]`)
		case '[':
			end := index + 1
			if end < len(pattern) && (pattern[end] == '!' || pattern[end] == '^') {
				end++
			}
			if end < len(pattern) && pattern[end] == ']' {
				end++
			}
			for end < len(pattern) && pattern[end] != ']' {
				end++
			}
			if end == len(pattern) {
				return nil, fmt.Errorf("unterminated character class in %q", pattern)
			}
			class := pattern[index+1 : end]
			if strings.HasPrefix(class, "!") {
				class = "^" + class[1:]
			}
			expression.WriteByte('[')
			expression.WriteString(class)
			expression.WriteByte(']')
			index = end
		default:
			expression.WriteString(regexp.QuoteMeta(pattern[index : index+1]))
		}
	}
	expression.WriteByte('$')
	compiled, err := regexp.Compile(expression.String())
	if err != nil {
		return nil, fmt.Errorf("compile %q: %w", pattern, err)
	}
	return compiled, nil
}

// Excluded reports whether the slash-separated path, relative to the root, is
// excluded; directory says whether the path itself is a directory.
func (matcher *IgnoreMatcher) Excluded(path string, directory bool) bool {
	if matcher == nil {
		return false
	}
	path = strings.TrimPrefix(strings.ReplaceAll(path, `\`, "/"), "/")
	parts := strings.Split(path, "/")
	excluded := false
	for _, pattern := range matcher.patterns {
		matched := false
		for count := 1; count <= len(parts); count++ {
			candidateDirectory := count < len(parts) || directory
			if pattern.directoryOnly && !candidateDirectory {
				continue
			}
			candidate := strings.Join(parts[:count], "/")
			if pattern.expression.MatchString(candidate) {
				if pattern.negated && count < len(parts) {
					continue
				}
				matched = true
			}
		}
		if matched {
			excluded = !pattern.negated
		}
	}
	return excluded
}
