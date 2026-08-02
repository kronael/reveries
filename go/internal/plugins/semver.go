package plugins

import (
	"regexp"
	"strings"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

var pluginVersionPattern = regexp.MustCompile(`^(\d+(\.\d+(\.\d+)?)?)`)

// SemVer is the plugin dependency version. An unparsable version keeps the
// TypeScript defaults of 1.0.0 without minor or patch precision.
//
// It is deliberately not common.SemVer: that type parses gallery file versions
// with different defaults and comparison rules.
type SemVer struct {
	Major    float64
	Minor    float64
	Patch    float64
	HasMinor bool
	HasPatch bool
}

func NewSemVer(version string) *SemVer {
	semVer := &SemVer{Major: 1}

	match := pluginVersionPattern.FindStringSubmatch(version)
	if match == nil {
		return semVer
	}

	parts := strings.Split(match[1], ".")
	semVer.Major = common.JSToNumber(parts[0])
	if len(parts) > 1 {
		semVer.HasMinor = true
		semVer.Minor = common.JSToNumber(parts[1])
	}
	if len(parts) > 2 {
		semVer.HasPatch = true
		semVer.Patch = common.JSToNumber(parts[2])
	}
	return semVer
}

// Matches reports whether this version satisfies the required other version.
// Missing precision on either side satisfies that level.
func (version *SemVer) Matches(other *SemVer) bool {
	if version.Major != other.Major {
		return false
	}

	if !version.HasMinor || !other.HasMinor || version.Minor > other.Minor {
		return true
	} else if version.Minor < other.Minor {
		return false
	}

	return !version.HasPatch || !other.HasPatch || version.Patch >= other.Patch
}
