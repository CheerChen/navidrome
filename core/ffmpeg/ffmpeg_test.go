package ffmpeg

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/navidrome/navidrome/conf"
	"github.com/navidrome/navidrome/log"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestFFmpeg(t *testing.T) {
	// Inline test init to avoid import cycle with tests package
	//nolint:dogsled
	_, file, _, _ := runtime.Caller(0)
	appPath, _ := filepath.Abs(filepath.Join(filepath.Dir(file), "..", ".."))
	confPath := filepath.Join(appPath, "tests", "navidrome-test.toml")
	_ = os.Chdir(appPath)
	conf.LoadFromFile(confPath)
	log.SetLevel(log.LevelFatal)
	RegisterFailHandler(Fail)
	RunSpecs(t, "FFmpeg Suite")
}

var _ = Describe("ffmpeg", func() {
	BeforeEach(func() {
		_, _ = ffmpegCmd()
		ffmpegPath = "ffmpeg"
		ffmpegErr = nil
	})
	Describe("createFFmpegCommand", func() {
		It("creates a valid command line", func() {
			args := createFFmpegCommand("ffmpeg -i %s -b:a %bk mp3 -", "/music library/file.mp3", 123, 0)
			Expect(args).To(Equal([]string{"ffmpeg", "-i", "/music library/file.mp3", "-b:a", "123k", "mp3", "-"}))
		})
		It("handles extra spaces in the command string", func() {
			args := createFFmpegCommand("ffmpeg    -i %s -b:a    %bk      mp3 -", "/music library/file.mp3", 123, 0)
			Expect(args).To(Equal([]string{"ffmpeg", "-i", "/music library/file.mp3", "-b:a", "123k", "mp3", "-"}))
		})
		Context("when command has time offset param", func() {
			It("creates a valid command line with offset", func() {
				args := createFFmpegCommand("ffmpeg -ss %t -i %s -b:a %bk mp3 -", "/music library/file.mp3", 123, 456)
				Expect(args).To(Equal([]string{"ffmpeg", "-ss", "456", "-i", "/music library/file.mp3", "-b:a", "123k", "mp3", "-"}))
			})

		})
		Context("when command does not have time offset param", func() {
			It("adds time offset before the input file name", func() {
				args := createFFmpegCommand("ffmpeg -i %s -b:a %bk mp3 -", "/music library/file.mp3", 123, 456)
				Expect(args).To(Equal([]string{"ffmpeg", "-ss", "456", "-i", "/music library/file.mp3", "-b:a", "123k", "mp3", "-"}))
			})
		})
	})

	Describe("createProbeCommand", func() {
		It("creates a valid command line", func() {
			args := createProbeCommand(probeCmd, []string{"/music library/one.mp3", "/music library/two.mp3"})
			Expect(args).To(Equal([]string{"ffmpeg", "-i", "/music library/one.mp3", "-i", "/music library/two.mp3", "-f", "ffmetadata"}))
		})
	})

	When("ffmpegPath is set", func() {
		It("returns the correct ffmpeg path", func() {
			ffmpegPath = "/usr/bin/ffmpeg"
			args := createProbeCommand(probeCmd, []string{"one.mp3"})
			Expect(args).To(Equal([]string{"/usr/bin/ffmpeg", "-i", "one.mp3", "-f", "ffmetadata"}))
		})
		It("returns the correct ffmpeg path with spaces", func() {
			ffmpegPath = "/usr/bin/with spaces/ffmpeg.exe"
			args := createProbeCommand(probeCmd, []string{"one.mp3"})
			Expect(args).To(Equal([]string{"/usr/bin/with spaces/ffmpeg.exe", "-i", "one.mp3", "-f", "ffmetadata"}))
		})
	})

	Describe("parseProbeOutput", func() {
		It("parses MP3 with embedded artwork (real ffprobe output)", func() {
			// Real: MP3 file with mjpeg artwork stream after audio
			data := []byte(`{"streams":[` +
				`{"index":0,"codec_name":"mp3","codec_long_name":"MP3 (MPEG audio layer 3)","codec_type":"audio",` +
				`"sample_fmt":"fltp","sample_rate":"44100","channels":2,"channel_layout":"stereo",` +
				`"bits_per_sample":0,"bit_rate":"198314","tags":{"encoder":"LAME3.99r"}},` +
				`{"index":1,"codec_name":"mjpeg","codec_type":"video","profile":"Baseline","width":400,"height":400}]}`)
			result, err := parseProbeOutput(data)
			Expect(err).ToNot(HaveOccurred())
			Expect(result.Codec).To(Equal("mp3"))
			Expect(result.Profile).To(BeEmpty()) // MP3 has no profile field
			Expect(result.SampleRate).To(Equal(44100))
			Expect(result.Channels).To(Equal(2))
			Expect(result.BitRate).To(Equal(198)) // 198314 bps -> 198 kbps
			Expect(result.BitDepth).To(Equal(0))  // lossy codec
		})

		It("parses AAC-LC in m4a container (real ffprobe output)", func() {
			// Real: AAC LC file with profile and artwork
			data := []byte(`{"streams":[` +
				`{"index":0,"codec_name":"aac","codec_long_name":"AAC (Advanced Audio Coding)",` +
				`"profile":"LC","codec_type":"audio","sample_fmt":"fltp","sample_rate":"44100",` +
				`"channels":2,"channel_layout":"stereo","bits_per_sample":0,"bit_rate":"279958"},` +
				`{"index":1,"codec_name":"mjpeg","codec_type":"video","profile":"Baseline"}]}`)
			result, err := parseProbeOutput(data)
			Expect(err).ToNot(HaveOccurred())
			Expect(result.Codec).To(Equal("aac"))
			Expect(result.Profile).To(Equal("LC"))
			Expect(result.SampleRate).To(Equal(44100))
			Expect(result.Channels).To(Equal(2))
			Expect(result.BitRate).To(Equal(279)) // 279958 bps -> 279 kbps
		})

		It("parses HE-AACv2 in mp4 container with video stream (real ffprobe output)", func() {
			// Real: Fraunhofer HE-AACv2 sample (LFE-SBRstereo.mp4), video stream before audio
			data := []byte(`{"streams":[` +
				`{"index":0,"codec_name":"h264","codec_type":"video","profile":"Main"},` +
				`{"index":1,"codec_name":"aac","codec_long_name":"AAC (Advanced Audio Coding)",` +
				`"profile":"HE-AACv2","codec_type":"audio","sample_fmt":"fltp",` +
				`"sample_rate":"48000","channels":2,"channel_layout":"stereo",` +
				`"bits_per_sample":0,"bit_rate":"55999"}]}`)
			result, err := parseProbeOutput(data)
			Expect(err).ToNot(HaveOccurred())
			Expect(result.Codec).To(Equal("aac"))
			Expect(result.Profile).To(Equal("HE-AACv2"))
			Expect(result.SampleRate).To(Equal(48000))
			Expect(result.Channels).To(Equal(2))
			Expect(result.BitRate).To(Equal(55)) // 55999 bps -> 55 kbps
		})

		It("parses FLAC using bits_per_raw_sample and format-level bit_rate (real ffprobe output)", func() {
			// Real: FLAC reports bit depth in bits_per_raw_sample, not bits_per_sample.
			// Stream-level bit_rate is absent; format-level bit_rate is used as fallback.
			data := []byte(`{"streams":[` +
				`{"index":0,"codec_name":"flac","codec_long_name":"FLAC (Free Lossless Audio Codec)",` +
				`"codec_type":"audio","sample_fmt":"s16","sample_rate":"44100","channels":2,` +
				`"channel_layout":"stereo","bits_per_sample":0,"bits_per_raw_sample":"16"},` +
				`{"index":1,"codec_name":"mjpeg","codec_type":"video","profile":"Baseline"}],` +
				`"format":{"bit_rate":"906900"}}`)
			result, err := parseProbeOutput(data)
			Expect(err).ToNot(HaveOccurred())
			Expect(result.Codec).To(Equal("flac"))
			Expect(result.SampleRate).To(Equal(44100))
			Expect(result.BitDepth).To(Equal(16)) // from bits_per_raw_sample
			Expect(result.BitRate).To(Equal(906)) // format-level: 906900 bps -> 906 kbps
			Expect(result.Profile).To(BeEmpty())  // no profile field in real output
		})

		It("parses Opus with format-level bit_rate fallback (real ffprobe output)", func() {
			// Real: Opus stream-level bit_rate is absent; format-level is used as fallback.
			data := []byte(`{"streams":[` +
				`{"index":0,"codec_name":"opus","codec_long_name":"Opus (Opus Interactive Audio Codec)",` +
				`"codec_type":"audio","sample_fmt":"fltp","sample_rate":"48000","channels":2,` +
				`"channel_layout":"stereo","bits_per_sample":0}],` +
				`"format":{"bit_rate":"128000"}}`)
			result, err := parseProbeOutput(data)
			Expect(err).ToNot(HaveOccurred())
			Expect(result.Codec).To(Equal("opus"))
			Expect(result.SampleRate).To(Equal(48000))
			Expect(result.Channels).To(Equal(2))
			Expect(result.BitRate).To(Equal(128)) // format-level: 128000 bps -> 128 kbps
			Expect(result.BitDepth).To(Equal(0))
		})

		It("parses WAV/PCM with bits_per_sample (real ffprobe output)", func() {
			// Real: WAV uses bits_per_sample directly
			data := []byte(`{"streams":[` +
				`{"index":0,"codec_name":"pcm_s16le","codec_long_name":"PCM signed 16-bit little-endian",` +
				`"codec_type":"audio","sample_fmt":"s16","sample_rate":"44100","channels":2,` +
				`"bits_per_sample":16,"bit_rate":"1411200"}]}`)
			result, err := parseProbeOutput(data)
			Expect(err).ToNot(HaveOccurred())
			Expect(result.Codec).To(Equal("pcm_s16le"))
			Expect(result.SampleRate).To(Equal(44100))
			Expect(result.Channels).To(Equal(2))
			Expect(result.BitDepth).To(Equal(16))
			Expect(result.BitRate).To(Equal(1411))
		})

		It("parses ALAC in m4a container (real ffprobe output)", func() {
			// Real: Beatles - You Can't Do That (2023 Mix), ALAC 16-bit
			data := []byte(`{"streams":[` +
				`{"index":0,"codec_name":"alac","codec_long_name":"ALAC (Apple Lossless Audio Codec)",` +
				`"codec_type":"audio","sample_fmt":"s16p","sample_rate":"44100","channels":2,` +
				`"channel_layout":"stereo","bits_per_sample":0,"bit_rate":"1011003",` +
				`"bits_per_raw_sample":"16"},` +
				`{"index":1,"codec_name":"mjpeg","codec_type":"video","profile":"Baseline"}]}`)
			result, err := parseProbeOutput(data)
			Expect(err).ToNot(HaveOccurred())
			Expect(result.Codec).To(Equal("alac"))
			Expect(result.BitDepth).To(Equal(16)) // from bits_per_raw_sample
			Expect(result.SampleRate).To(Equal(44100))
			Expect(result.Channels).To(Equal(2))
			Expect(result.BitRate).To(Equal(1011)) // 1011003 bps -> 1011 kbps
		})

		It("skips video-only streams", func() {
			data := []byte(`{"streams":[{"index":0,"codec_name":"mjpeg","codec_type":"video","profile":"Baseline"}]}`)
			_, err := parseProbeOutput(data)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("no audio stream"))
		})

		It("returns error for empty streams array", func() {
			data := []byte(`{"streams":[]}`)
			_, err := parseProbeOutput(data)
			Expect(err).To(HaveOccurred())
		})

		It("returns error for invalid JSON", func() {
			data := []byte(`not json`)
			_, err := parseProbeOutput(data)
			Expect(err).To(HaveOccurred())
		})

		It("parses HiRes multichannel FLAC with format-level bit_rate (real ffprobe output)", func() {
			// Real: Pink Floyd - 192kHz/24-bit/7.1 surround FLAC
			data := []byte(`{"streams":[` +
				`{"index":0,"codec_name":"flac","codec_long_name":"FLAC (Free Lossless Audio Codec)",` +
				`"codec_type":"audio","sample_fmt":"s32","sample_rate":"192000","channels":8,` +
				`"channel_layout":"7.1","bits_per_sample":0,"bits_per_raw_sample":"24"},` +
				`{"index":1,"codec_name":"mjpeg","codec_type":"video","profile":"Progressive"}],` +
				`"format":{"bit_rate":"18432000"}}`)
			result, err := parseProbeOutput(data)
			Expect(err).ToNot(HaveOccurred())
			Expect(result.Codec).To(Equal("flac"))
			Expect(result.SampleRate).To(Equal(192000))
			Expect(result.BitDepth).To(Equal(24))
			Expect(result.Channels).To(Equal(8))
			Expect(result.BitRate).To(Equal(18432)) // format-level: 18432000 bps -> 18432 kbps
		})

		It("parses DSD/DSF file (real ffprobe output)", func() {
			// Real: Yes - Owner of a Lonely Heart, DSD64 DSF
			data := []byte(`{"streams":[` +
				`{"index":0,"codec_name":"dsd_lsbf_planar",` +
				`"codec_long_name":"DSD (Direct Stream Digital), least significant bit first, planar",` +
				`"codec_type":"audio","sample_fmt":"fltp","sample_rate":"352800","channels":2,` +
				`"channel_layout":"stereo","bits_per_sample":8,"bit_rate":"5644800"},` +
				`{"index":1,"codec_name":"mjpeg","codec_type":"video","profile":"Baseline"}]}`)
			result, err := parseProbeOutput(data)
			Expect(err).ToNot(HaveOccurred())
			Expect(result.Codec).To(Equal("dsd_lsbf_planar"))
			Expect(result.BitDepth).To(Equal(8))        // DSD reports 8 bits_per_sample
			Expect(result.SampleRate).To(Equal(352800)) // DSD64 sample rate
			Expect(result.Channels).To(Equal(2))
			Expect(result.BitRate).To(Equal(5644)) // 5644800 bps -> 5644 kbps
		})

		It("prefers stream-level bit_rate over format-level when both are present", func() {
			// ALAC/DSD: stream has bit_rate, format also has bit_rate — stream wins
			data := []byte(`{"streams":[` +
				`{"index":0,"codec_name":"alac","codec_type":"audio","sample_fmt":"s16p",` +
				`"sample_rate":"44100","channels":2,"bits_per_sample":0,` +
				`"bit_rate":"1011003","bits_per_raw_sample":"16"}],` +
				`"format":{"bit_rate":"1050000"}}`)
			result, err := parseProbeOutput(data)
			Expect(err).ToNot(HaveOccurred())
			Expect(result.BitRate).To(Equal(1011)) // stream-level: 1011003 bps -> 1011 kbps (not format's 1050)
		})

		It("returns BitRate 0 when neither stream nor format has bit_rate", func() {
			data := []byte(`{"streams":[` +
				`{"index":0,"codec_name":"flac","codec_type":"audio","sample_fmt":"s16",` +
				`"sample_rate":"44100","channels":2,"bits_per_sample":0,"bits_per_raw_sample":"16"}],` +
				`"format":{}}`)
			result, err := parseProbeOutput(data)
			Expect(err).ToNot(HaveOccurred())
			Expect(result.BitRate).To(Equal(0))
		})

		It("clears 'unknown' profile to empty string", func() {
			data := []byte(`{"streams":[{"index":0,"codec_name":"flac",` +
				`"codec_type":"audio","profile":"unknown","sample_rate":"44100",` +
				`"channels":2,"bits_per_sample":0}]}`)
			result, err := parseProbeOutput(data)
			Expect(err).ToNot(HaveOccurred())
			Expect(result.Profile).To(BeEmpty())
		})
	})

	Describe("FFmpeg", func() {
		Context("stderr capture", func() {
			BeforeEach(func() {
				if runtime.GOOS == "windows" {
					Skip("stderr capture tests use /bin/sh, skipping on Windows")
				}
			})

			It("should include stderr in error when process fails", func() {
				ff := &ffmpeg{}
				ctx := GinkgoT().Context()

				// Directly call start() with a bash command that writes to stderr and fails
				args := []string{"/bin/sh", "-c", "echo 'codec not found: libopus' >&2; exit 1"}
				stream, err := ff.start(ctx, args)
				Expect(err).ToNot(HaveOccurred())
				defer stream.Close()

				buf := make([]byte, 1024)
				_, err = stream.Read(buf)
				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring("codec not found: libopus"))
			})

			It("should not include stderr in error when process succeeds", func() {
				ff := &ffmpeg{}
				ctx := GinkgoT().Context()

				// Command that writes to stderr but exits successfully
				args := []string{"/bin/sh", "-c", "echo 'warning: something' >&2; printf 'output'"}
				stream, err := ff.start(ctx, args)
				Expect(err).ToNot(HaveOccurred())
				defer stream.Close()

				buf := make([]byte, 1024)
				n, err := stream.Read(buf)
				Expect(err).ToNot(HaveOccurred())
				Expect(string(buf[:n])).To(Equal("output"))
			})
		})

		Context("with mock process behavior", func() {
			var longRunningArgs []string
			BeforeEach(func() {
				// Use a long-running command for testing cancellation
				switch runtime.GOOS {
				case "windows":
					longRunningArgs = []string{"powershell", "-Command", "Start-Sleep -Seconds 10"}
				default:
					longRunningArgs = []string{"sleep", "10"}
				}
			})

			It("should terminate the underlying process when context is cancelled", func() {
				ff := &ffmpeg{}
				ctx, cancel := context.WithTimeout(GinkgoT().Context(), 5*time.Second)
				defer cancel()

				// Start a process that will run for a while
				stream, err := ff.start(ctx, longRunningArgs)
				Expect(err).ToNot(HaveOccurred())
				defer stream.Close()

				// Give the process time to start
				time.Sleep(50 * time.Millisecond)

				// Cancel the context
				cancel()

				// Try to read from the stream, which should fail
				buf := make([]byte, 100)
				_, err = stream.Read(buf)
				Expect(err).To(HaveOccurred(), "Expected stream to be closed due to process termination")

				// Verify the stream is closed by attempting another read
				_, err = stream.Read(buf)
				Expect(err).To(HaveOccurred())
			})
		})
	})

	Describe("parseEncodersOutput", func() {
		const sample = `Encoders:
 V..... = Video
 ------
 V....D apng                 APNG (Animated Portable Network Graphics) image
 V....D libwebp_anim         libwebp WebP image (codec webp)
 V....D libwebp              libwebp WebP image (codec webp)
 A....D aac                  AAC (Advanced Audio Coding)
`
		It("returns true when the encoder is present", func() {
			Expect(parseEncodersOutput([]byte(sample), "libwebp_anim")).To(BeTrue())
			Expect(parseEncodersOutput([]byte(sample), "libwebp")).To(BeTrue())
			Expect(parseEncodersOutput([]byte(sample), "aac")).To(BeTrue())
		})
		It("returns false when the encoder is absent", func() {
			Expect(parseEncodersOutput([]byte(sample), "libwebp_missing")).To(BeFalse())
			Expect(parseEncodersOutput([]byte(sample), "")).To(BeFalse())
		})
		It("does not match partial names", func() {
			// libwebp is a prefix of libwebp_anim; the parser must treat names as whole-word.
			stripped := `Encoders:
 V....D libwebp              libwebp WebP image (codec webp)
`
			Expect(parseEncodersOutput([]byte(stripped), "libwebp_anim")).To(BeFalse())
		})
		It("handles empty output", func() {
			Expect(parseEncodersOutput(nil, "libwebp_anim")).To(BeFalse())
			Expect(parseEncodersOutput([]byte(""), "libwebp_anim")).To(BeFalse())
		})
	})

	Describe("ConvertAnimatedImage", func() {
		// Point ffmpegCmd at a stand-in binary that produces empty `-encoders`
		// output so hasAnimatedWebPEncoder returns false. /usr/bin/true is
		// portable across POSIX systems.
		It("returns ErrAnimatedWebPUnsupported when the binary lacks libwebp_anim", func() {
			truePath, err := exec.LookPath("true")
			if err != nil {
				Skip("true(1) not available")
			}
			origPath, origErr := ffmpegPath, ffmpegErr
			ffmpegPath = truePath
			ffmpegErr = nil
			defer func() {
				ffmpegPath, ffmpegErr = origPath, origErr
			}()

			ff := &ffmpeg{}
			_, err = ff.ConvertAnimatedImage(GinkgoT().Context(), strings.NewReader("x"), 100, 75)
			Expect(err).To(MatchError(ErrAnimatedWebPUnsupported))
		})
	})
})
