package stream

// Request contains the resolved parameters for creating a media stream.
// Transcoding has been removed; streaming is always raw, so only Format
// (always "raw" or empty) and Offset are meaningful. The remaining fields
// are retained so callers built around the previous API keep compiling.
type Request struct {
	Format     string
	BitRate    int // kbps
	SampleRate int
	BitDepth   int
	Channels   int
	Offset     int // seconds
}
