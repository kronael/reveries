package extractor

// FFProbeSuffix is the storage suffix of extracted video metadata.
const FFProbeSuffix = "ffprobe.json"

const FFProbeGalleryVersion = 2

var ffprobeArguments = []string{
	"-v", "quiet", "-print_format", "json", "-show_format", "-show_streams",
}
