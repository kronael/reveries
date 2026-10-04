package extractor

import "github.com/reveries-gallery/reveries/go/internal/common"

// VideoFramesLogModule is the @home-gallery/logger module name the frame
// extraction logs under.
const VideoFramesLogModule = "extractor.video.frames"

// VideoPreviewSuffix is the preview the frames are taken from.
const VideoPreviewSuffix = "video-preview-720.mp4"

// FirstFrameSuffix marks an entry whose frames were already extracted.
const FirstFrameSuffix = "video-frame-001.jpg"

// FramePatternSuffix names the frames, numbered by the extractor.
const FramePatternSuffix = "video-frame-%00i.jpg"

// FrameStorage is the storage contract the frame extraction uses.
type FrameStorage interface {
	HasFile(entry *Entry, suffix string) bool
	EntryFilename(entry *Entry, suffix string) string
	EntryDirname(entry *Entry) string
	EntryBasename(entry *Entry, suffix string) string
	AddEntryBasename(entry *Entry, filename string)
}

// VideoFramesTest reports whether an entry needs its frames extracted: a video
// whose preview exists and whose first frame does not.
func VideoFramesTest(storage FrameStorage, entry *Entry) bool {
	return entry.Type == "video" &&
		storage.HasFile(entry, VideoPreviewSuffix) &&
		!storage.HasFile(entry, FirstFrameSuffix)
}

// FrameRequest is what the frame extractor is asked for.
type FrameRequest struct {
	Source          string
	Directory       string
	FilenamePattern string
	FrameCount      int
}

// FrameExtractor produces the frame files of a video preview.
type FrameExtractor func(request FrameRequest) ([]string, error)

// ExtractVideoFrames runs the extractor for one entry and records the files it
// produced. A failure is logged and the entry is left without frames.
func ExtractVideoFrames(
	storage FrameStorage,
	entry *Entry,
	frameCount int,
	extract FrameExtractor,
	log LogSink,
) {
	if !VideoFramesTest(storage, entry) {
		return
	}

	filenames, err := extract(FrameRequest{
		Source:          storage.EntryFilename(entry, VideoPreviewSuffix),
		Directory:       storage.EntryDirname(entry),
		FilenamePattern: storage.EntryBasename(entry, FramePatternSuffix),
		FrameCount:      frameCount,
	})
	if err != nil {
		if log != nil {
			log.Error("Could not extract video frames from " +
				entry.String() + ": " + common.JSError(err))
		}
		return
	}

	for _, filename := range filenames {
		storage.AddEntryBasename(entry, filename)
	}
}

// FrameTimemarks reports where in a video the frames are taken, as the
// percentages the extractor understands.
//
// The marks are spread from the start, so the last one sits before the end and
// a single frame is taken at the very beginning.
func FrameTimemarks(frameCount int) []string {
	marks := make([]string, 0, frameCount)
	for index := 0; index < frameCount; index++ {
		percent := 100 * float64(index) / float64(frameCount)
		marks = append(marks, common.ToFixed(percent, 1)+"%")
	}
	return marks
}
