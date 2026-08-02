package common

import "strings"

type FileType string

const (
	FileTypeImage    FileType = "image"
	FileTypeBinImage FileType = "binImage"
	FileTypeRawImage FileType = "rawImage"
	FileTypeVideo    FileType = "video"
	FileTypeSound    FileType = "sound"
	FileTypeGPS      FileType = "gps"
	FileTypeText     FileType = "text"
	FileTypeMeta     FileType = "meta"
	FileTypeDocument FileType = "document"
	FileTypeArchive  FileType = "archive"
	FileTypeBin      FileType = "bin"
	FileTypeUnknown  FileType = "unknown"
)

type FileTypeSpec struct {
	Type       FileType `json:"type"`
	Extensions []string `json:"extensions"`
}

var fileTypeSpecs = []FileTypeSpec{
	{FileTypeImage, splitExtensions("ico,bmp,gif,png,jpg,jpeg,jpe,tif,tiff,thm,webp,avif")},
	{FileTypeBinImage, splitExtensions("psd,xcf")},
	{FileTypeRawImage, splitExtensions("arw,cr2,cr3,crw,dng,gpr,heic,heif,mrw,nef,nrw,orf,raf,rw2,sr2,srf,srw")},
	{FileTypeVideo, splitExtensions("avi,wmv,mov,mpg,mpeg,mp4,m4v,3gp,mjpeg,mts,flv,swf,webm,mkv")},
	{FileTypeSound, splitExtensions("wav,mp3,ogg,flac,m4a,aac,wma")},
	{FileTypeGPS, splitExtensions("gpx,kmz")},
	{FileTypeText, splitExtensions("txt,conf,md,yml,html,sh,json,ts,js,csv,xml,ini,svg,m3u")},
	{FileTypeMeta, splitExtensions("xmp")},
	{FileTypeDocument, splitExtensions("txt,doc,docx,md,log,ai,pdf")},
	{FileTypeArchive, splitExtensions("zip,tar,gz,bzip")},
	{FileTypeBin, splitExtensions("exe,dll")},
}

func FileTypeSpecs() []FileTypeSpec {
	result := make([]FileTypeSpec, len(fileTypeSpecs))
	for index, spec := range fileTypeSpecs {
		result[index] = FileTypeSpec{
			Type:       spec.Type,
			Extensions: append([]string(nil), spec.Extensions...),
		}
	}
	return result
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
