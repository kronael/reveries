package common

import "strings"

type FileType string

const (
	FileTypeImage    FileType = "image"
	FileTypeRawImage FileType = "rawImage"
	FileTypeVideo    FileType = "video"
	FileTypeMeta     FileType = "meta"
	FileTypeUnknown  FileType = "unknown"
)

type FileTypeSpec struct {
	Type       FileType `json:"type"`
	Extensions []string `json:"extensions"`
}

var fileTypeSpecs = []FileTypeSpec{
	{FileTypeImage, splitExtensions("ico,bmp,gif,png,jpg,jpeg,jpe,tif,tiff,thm,webp,avif")},
	{FileTypeRawImage, splitExtensions("arw,cr2,cr3,crw,dng,gpr,heic,heif,mrw,nef,nrw,orf,raf,rw2,sr2,srf,srw")},
	{FileTypeVideo, splitExtensions("avi,wmv,mov,mpg,mpeg,mp4,m4v,3gp,mjpeg,mts,flv,swf,webm,mkv")},
	{FileTypeMeta, splitExtensions("xmp")},
}

func GetFileTypeByExtension(filename string) FileType {
	extension, ok := fileExtension(filename)
	if !ok {
		return FileTypeUnknown
	}
	for _, spec := range fileTypeSpecs {
		if containsString(spec.Extensions, extension) {
			return spec.Type
		}
	}
	return FileTypeUnknown
}

func fileExtension(filename string) (string, bool) {
	dot := strings.LastIndexByte(filename, '.')
	if dot < 0 {
		return "", false
	}
	extension := filename[dot+1:]
	if len(extension) < 2 || len(extension) > 4 {
		return "", false
	}
	for index := 0; index < len(extension); index++ {
		char := extension[index]
		if !('a' <= char && char <= 'z') &&
			!('A' <= char && char <= 'Z') &&
			!('0' <= char && char <= '9') && char != '_' {
			return "", false
		}
	}
	return strings.ToLower(extension), true
}

func splitExtensions(value string) []string {
	return strings.Split(value, ",")
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
