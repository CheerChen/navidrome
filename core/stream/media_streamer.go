package stream

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/navidrome/navidrome/log"
	"github.com/navidrome/navidrome/model"
	"github.com/navidrome/navidrome/model/request"
	"github.com/navidrome/navidrome/utils/req"
)

type MediaStreamer interface {
	NewStream(ctx context.Context, mf *model.MediaFile, req Request) (*Stream, error)
}

func NewMediaStreamer() MediaStreamer {
	return &mediaStreamer{}
}

type mediaStreamer struct{}

// NewStream creates a Stream that serves the original (raw) media file.
// Transcoding has been removed, so the requested format/bitrate are ignored
// and the source file is always streamed as-is.
func (ms *mediaStreamer) NewStream(ctx context.Context, mf *model.MediaFile, _ Request) (*Stream, error) {
	filePath := mf.AbsolutePath()
	s := &Stream{ctx: ctx, mf: mf, format: mf.Suffix, bitRate: mf.BitRate}

	log.Debug(ctx, "Streaming RAW file", "id", mf.ID, "path", filePath,
		"format", mf.Suffix, "bitRate", mf.BitRate)

	f, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	s.ReadCloser = f
	s.Seeker = f

	log.Info(ctx, "Streaming file", "title", mf.Title, "artist", mf.Artist, "format", mf.Suffix,
		"bitRate", mf.BitRate, "user", userName(ctx), "originalFormat", mf.Suffix, "originalBitRate", mf.BitRate)

	return s, nil
}

type Stream struct {
	ctx     context.Context
	mf      *model.MediaFile
	bitRate int
	format  string
	io.ReadCloser
	io.Seeker
}

func (s *Stream) Seekable() bool      { return s.Seeker != nil }
func (s *Stream) Duration() float32   { return s.mf.Duration }
func (s *Stream) ContentType() string { return mime.TypeByExtension("." + s.format) }
func (s *Stream) Name() string        { return s.mf.Title + "." + s.format }
func (s *Stream) ModTime() time.Time  { return s.mf.UpdatedAt }
func (s *Stream) EstimatedContentLength() int {
	return int(s.mf.Duration * float32(s.bitRate) / 8 * 1024)
}

// Serve writes the stream to the HTTP response. For seekable streams it uses http.ServeContent
// (supporting range requests). For non-seekable streams it writes directly and logs any errors.
// Returns the number of bytes written and an error only when io.Copy fails with 0 bytes written
// (meaning the HTTP 200 status has not been flushed yet and the caller can still send an error response).
// Empty output (0 bytes, no error) is logged but not treated as an error.
func (s *Stream) Serve(ctx context.Context, w http.ResponseWriter, r *http.Request) (int64, error) {
	if s.Seekable() {
		http.ServeContent(w, r, s.Name(), s.ModTime(), s)
		return -1, nil
	}

	w.Header().Set("Accept-Ranges", "none")
	w.Header().Set("Content-Type", s.ContentType())

	if req.Params(r).BoolOr("estimateContentLength", false) {
		length := strconv.Itoa(s.EstimatedContentLength())
		log.Trace(ctx, "Estimated content-length", "contentLength", length)
		w.Header().Set("Content-Length", length)
	}

	if r.Method == http.MethodHead {
		go func() { _, _ = io.Copy(io.Discard, s) }()
		return 0, nil
	}

	id := s.mf.ID
	c, err := io.Copy(w, s)
	if err != nil {
		log.Error(ctx, "Error sending file", "id", id, err)
		if c == 0 {
			w.Header().Del("Content-Length")
			return 0, fmt.Errorf("sending file: %w", err)
		}
		return c, nil
	}
	if c == 0 {
		log.Error(ctx, "Streaming returned empty output", "id", id, "format", s.ContentType())
	} else {
		log.Trace(ctx, "Success sending file", "id", id, "size", c)
	}
	return c, nil
}

// NewStream creates a non-seekable Stream from the given components.
func NewStream(mf *model.MediaFile, format string, bitRate int, r io.ReadCloser) *Stream {
	return &Stream{
		ctx:        context.Background(),
		mf:         mf,
		format:     format,
		bitRate:    bitRate,
		ReadCloser: r,
	}
}

// userName extracts the username from the context for logging purposes.
func userName(ctx context.Context) string {
	if user, ok := request.UserFrom(ctx); !ok {
		return "UNKNOWN"
	} else {
		return user.UserName
	}
}
