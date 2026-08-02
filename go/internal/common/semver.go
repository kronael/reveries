package common

import "strings"

type SemVer struct {
	Major        float64
	Minor        float64
	Patch        float64
	VersionDepth int
}

func NewSemVer(version string) *SemVer {
	versions := strings.Split(version, ".")
	semVer := &SemVer{
		Major:        jsToNumber(versions[0]),
		VersionDepth: len(versions),
	}
	if len(versions) > 1 {
		semVer.Minor = jsToNumber(versions[1])
	}
	if !jsNumberTruthy(semVer.Minor) {
		semVer.Minor = 0
	}
	if len(versions) > 2 {
		semVer.Patch = jsToNumber(versions[2])
	}
	if !jsNumberTruthy(semVer.Patch) {
		semVer.Patch = 0
	}
	return semVer
}

func (version *SemVer) HasMinor() bool {
	return version.VersionDepth > 1
}

func (version *SemVer) HasPatch() bool {
	return version.VersionDepth > 2
}

func (version *SemVer) GreaterThan(other *SemVer) bool {
	return version.Major > other.Major ||
		(version.Major == other.Major &&
			((!version.HasMinor() && other.HasMinor()) ||
				(version.HasMinor() && other.HasMinor() &&
					version.Minor > other.Minor))) ||
		(version.Major == other.Major && version.Minor == other.Minor &&
			((!version.HasPatch() && other.HasPatch()) ||
				(version.HasPatch() && other.HasPatch() &&
					version.Patch > other.Patch)))
}

func (version *SemVer) GreaterThanOrEqual(other *SemVer) bool {
	return version.Major > other.Major ||
		(version.Major == other.Major &&
			(!version.HasMinor() || !other.HasMinor() ||
				version.Minor > other.Minor)) ||
		(version.Major == other.Major && version.Minor == other.Minor &&
			(!version.HasPatch() || !other.HasPatch() ||
				version.Patch >= other.Patch))
}

func (version *SemVer) IsCompatible(other *SemVer) bool {
	return version.Major == other.Major &&
		(!version.HasMinor() || !other.HasMinor() ||
			version.Minor >= other.Minor)
}

func (version *SemVer) String() string {
	if version.VersionDepth == 1 {
		return jsNumberToString(version.Major)
	}
	if version.VersionDepth == 2 {
		return jsNumberToString(version.Major) + "." +
			jsNumberToString(version.Minor)
	}
	return jsNumberToString(version.Major) + "." +
		jsNumberToString(version.Minor) + "." +
		jsNumberToString(version.Patch)
}
