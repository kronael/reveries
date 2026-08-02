package common

import (
	"regexp"
	"strings"
)

var galleryFileTypePattern = regexp.MustCompile(
	`^[-A-Za-z0-9_/]+(@[0-9]+(\.[0-9]+(\.[0-9]+)?)?)?$`,
)

type GalleryFileType struct {
	Name      string
	SemVer    *SemVer
	MinSemVer *SemVer
}

func NewGalleryFileType(fileType string, minVersion *string) *GalleryFileType {
	parts := strings.Split(fileType, "@")
	version := "1.0"
	if len(parts) > 1 && parts[1] != "" {
		version = parts[1]
	}
	semVer := NewSemVer(version)

	minimum := jsNumberToString(semVer.Major) + ".0.0"
	if minVersion != nil && *minVersion != "" {
		minimum = *minVersion
	}

	return &GalleryFileType{
		Name:      parts[0],
		SemVer:    semVer,
		MinSemVer: NewSemVer(minimum),
	}
}

func IsGalleryFileType(fileType string) bool {
	return galleryFileTypePattern.MatchString(fileType)
}

func (fileType *GalleryFileType) IsCompatible(other *GalleryFileType) bool {
	return fileType.Name == other.Name &&
		fileType.SemVer.GreaterThanOrEqual(other.SemVer) &&
		other.SemVer.GreaterThanOrEqual(fileType.MinSemVer)
}

func (fileType *GalleryFileType) IsCompatibleType(other string) bool {
	return IsGalleryFileType(other) &&
		fileType.IsCompatible(NewGalleryFileType(other, nil))
}

func (fileType *GalleryFileType) String() string {
	return fileType.Name + "@" + fileType.SemVer.String()
}
