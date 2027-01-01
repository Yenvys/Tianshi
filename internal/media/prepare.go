package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/windows"
)

const (
	photoSide    = 1600 // sisi terpanjang foto biasa
	videoSide    = 1280
	videoRate    = 3_000_000 // bit per detik, di atas ini dikecilkan
	flattenAlpha = "format=rgba,split[a][b];[a]drawbox=c=white:t=fill:replace=1[a];[a][b]overlay=format=auto"
)

var jfifHeader = []byte{0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0x01, 0x01, 0x00, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00}

// Ready adalah foto atau video yang siap diunggah.
type Ready struct {
	W, H, Secs int
	Thumb      []byte // JPEG kecil yang tampil sebelum filenya diunduh
}

// Kind menentukan file dikirim sebagai apa: image, video, audio, atau doc.
func Kind(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg", ".png", ".webp", ".bmp":
		return "image"
	case ".mp4", ".mov", ".m4v", ".mkv", ".webm", ".avi", ".3gp":
		return "video"
	case ".mp3", ".ogg", ".opus", ".m4a", ".wav", ".flac", ".aac":
		return "audio"
	}
	return "doc"
}

// run menjalankan ffmpeg atau ffprobe dengan prioritas rendah dan mengembalikan keluarannya.
func run(ctx context.Context, stdin *os.File, name string, args ...string) ([]byte, error) {
	cmd, err := command(ctx, name, args...)
	if err != nil {
		return nil, err
	}
	cmd.SysProcAttr.CreationFlags |= windows.BELOW_NORMAL_PRIORITY_CLASS
	var out bytes.Buffer
	cmd.Stdout = &out
	if stdin != nil {
		cmd.Stdin = stdin
	}
	if err := start(cmd); err != nil {
		return nil, err
	}
	if err := cmd.Wait(); err != nil {
		return nil, errors.Join(ctx.Err(), errors.New("file ini tidak bisa diolah, coba kirim sebagai dokumen"))
	}
	return out.Bytes(), nil
}

func shrink(side, divisor int) string {
	return fmt.Sprintf("scale='min(%d,iw)':'min(%[1]d,ih)':force_original_aspect_ratio=decrease:force_divisible_by=%d", side, divisor)
}

// Photo menulis src sebagai JPEG ke dst, tanpa data EXIF seperti lokasi. full mempertahankan ukuran aslinya.
func Photo(ctx context.Context, src, dst string, full bool) (r Ready, err error) {
	f, err := os.Open(src) // lewat pipa, karena % di nama file foto dianggap nomor urut
	if err != nil {
		return r, err
	}
	defer f.Close()
	var filters []string
	if ext := strings.ToLower(filepath.Ext(src)); ext == ".png" || ext == ".webp" { // JPEG tidak bisa tembus pandang
		filters = append(filters, flattenAlpha)
	}
	quality := []string{"-qmin", "1", "-q:v", "1"}
	if !full {
		filters, quality = append(filters, shrink(photoSide, 1)), []string{"-q:v", "3", "-pix_fmt", "yuvj420p"}
	}
	args := []string{"-nostdin", "-y", "-protocol_whitelist", "pipe", "-i", "pipe:0", "-map_metadata", "-1", "-frames:v", "1"}
	if len(filters) > 0 {
		args = append(args, "-vf", strings.Join(filters, ","))
	}
	if _, err := run(ctx, f, "ffmpeg", append(append(args, quality...), "-f", "mjpeg", dst)...); err != nil {
		return r, err
	}
	out, err := os.Open(dst)
	if err != nil {
		return r, err
	}
	defer out.Close()
	size, err := jpeg.DecodeConfig(out)
	if err != nil {
		return r, err
	}
	r.W, r.H = size.Width, size.Height
	r.Thumb, err = small(ctx, dst)
	return r, err
}

// Video menulis src sebagai MP4 H.264 ke dst, tanpa data seperti lokasi. Kalau isinya sudah cocok, cukup disalin.
func Video(ctx context.Context, src, dst string, full bool) (r Ready, err error) {
	in, err := probe(ctx, src)
	if err != nil {
		return r, err
	}
	args := []string{"-nostdin", "-y", "-i", src, "-map", "0:v:0", "-map", "0:a:0?", "-map_metadata", "-1", "-map_chapters", "-1"}
	switch {
	case in.fits && (full || max(in.W, in.H) <= videoSide && in.rate <= videoRate):
		args = append(args, "-c", "copy")
	case full:
		args = append(args, "-vf", "scale=trunc(iw/2)*2:trunc(ih/2)*2", "-crf", "18")
	default:
		args = append(args, "-vf", shrink(videoSide, 2), "-crf", "27")
	}
	if args[len(args)-1] != "copy" {
		args = append(args, "-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p", "-c:a", "aac", "-b:a", "128k")
	}
	if _, err := run(ctx, nil, "ffmpeg", append(args, "-movflags", "+faststart", "-f", "mp4", dst)...); err != nil {
		return r, err
	}
	out, err := probe(ctx, dst)
	if err != nil {
		return r, err
	}
	out.Thumb, err = small(ctx, dst)
	return out.Ready, err
}

func small(ctx context.Context, path string) ([]byte, error) {
	return run(ctx, nil, "ffmpeg", "-nostdin", "-i", path, "-frames:v", "1", "-vf", shrink(100, 1), "-q:v", "8", "-pix_fmt", "yuvj420p", "-f", "mjpeg", "pipe:1")
}

type probed struct {
	Ready
	rate int
	fits bool // bisa diputar HP tanpa dikonversi
}

func probe(ctx context.Context, path string) (p probed, err error) {
	raw, err := run(ctx, nil, "ffprobe", "-show_streams", "-show_format", "-of", "json", path)
	if err != nil {
		return p, err
	}
	var got struct {
		Streams []struct {
			Type     string `json:"codec_type"`
			Codec    string `json:"codec_name"`
			Pixels   string `json:"pix_fmt"`
			W        int    `json:"width"`
			H        int    `json:"height"`
			SideData []struct {
				Rotation float64 `json:"rotation"`
			} `json:"side_data_list"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
			Rate     string `json:"bit_rate"`
		} `json:"format"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		return p, err
	}
	video, audio := false, false
	p.fits = true
	for _, s := range got.Streams {
		switch {
		case s.Type == "video" && !video:
			video, p.W, p.H = true, s.W, s.H
			p.fits = p.fits && s.Codec == "h264" && s.Pixels == "yuv420p"
			for _, d := range s.SideData {
				if math.Mod(math.Abs(d.Rotation), 180) == 90 {
					p.W, p.H = p.H, p.W
				}
			}
		case s.Type == "audio" && !audio:
			audio = true
			p.fits = p.fits && s.Codec == "aac"
		}
	}
	if !video {
		return p, errors.New("tidak ada gambar di video ini, coba kirim sebagai dokumen")
	}
	secs, _ := strconv.ParseFloat(got.Format.Duration, 64)
	p.Secs = int(math.Round(secs))
	p.rate, _ = strconv.Atoi(got.Format.Rate)
	return p, nil
}

// Audio mengolah file suara ke format yang didukung WhatsApp: OGG Opus untuk pesan suara (voice), atau M4A AAC untuk file audio biasa.
func Audio(ctx context.Context, src, dst string, voice bool) (r Ready, err error) {
	in, err := probeAudio(ctx, src)
	if err != nil {
		return r, err
	}
	args := []string{"-nostdin", "-y", "-i", src, "-vn", "-sn", "-map_metadata", "-1", "-map_chapters", "-1"}
	if voice {
		args = append(args, "-c:a", "libopus", "-b:a", "32k", "-ac", "1", "-ar", "48000", "-f", "ogg", dst)
	} else {
		args = append(args, "-c:a", "aac", "-b:a", "128k", "-movflags", "+faststart", "-f", "mp4", dst)
	}
	if _, err := run(ctx, nil, "ffmpeg", args...); err != nil {
		return r, err
	}
	r.Secs = in
	if secs, err := probeAudio(ctx, dst); err == nil && secs > 0 {
		r.Secs = secs
	}
	return r, nil
}

func probeAudio(ctx context.Context, path string) (int, error) {
	raw, err := run(ctx, nil, "ffprobe", "-show_streams", "-show_format", "-of", "json", path)
	if err != nil {
		return 0, err
	}
	var got struct {
		Streams []struct {
			Type string `json:"codec_type"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		return 0, err
	}
	hasAudio := false
	for _, s := range got.Streams {
		if s.Type == "audio" {
			hasAudio = true
			break
		}
	}
	if !hasAudio {
		return 0, errors.New("tidak ada suara di file ini, coba kirim sebagai dokumen")
	}
	secs, _ := strconv.ParseFloat(got.Format.Duration, 64)
	return int(math.Round(secs)), nil
}

// Square memotong foto jadi persegi 640 x 640 berformat JPEG JFIF standar untuk foto profil.
func Square(ctx context.Context, src string) ([]byte, error) {
	f, err := os.Open(src) // lewat pipa, sama seperti Photo
	if err != nil {
		return nil, err
	}
	defer f.Close()
	vf := "crop='min(iw,ih)':'min(iw,ih)',scale=640:640"
	if ext := strings.ToLower(filepath.Ext(src)); ext == ".png" || ext == ".webp" { // JPEG tidak bisa tembus pandang
		vf = flattenAlpha + "," + vf
	}
	out, err := run(ctx, f, "ffmpeg", "-nostdin", "-protocol_whitelist", "pipe", "-i", "pipe:0", "-map_metadata", "-1", "-frames:v", "1",
		"-fflags", "+bitexact", "-flags:v", "+bitexact", "-vf", vf, "-q:v", "2", "-pix_fmt", "yuvj420p", "-f", "mjpeg", "pipe:1")
	if err != nil {
		return nil, err
	}
	img, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil {
		return nil, errors.New("file ini tidak bisa diolah sebagai JPEG")
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		return nil, err
	}
	return ensureJFIF(buf.Bytes())
}

func ensureJFIF(out []byte) ([]byte, error) {
	if len(out) < 4 || out[0] != 0xff || out[1] != 0xd8 {
		return nil, errors.New("file ini tidak bisa diolah sebagai JPEG")
	}
	if out[2] == 0xff && out[3] == 0xe0 {
		return out, nil
	}
	buf := make([]byte, 0, len(out)+len(jfifHeader))
	buf = append(buf, out[:2]...)
	buf = append(buf, jfifHeader...)
	return append(buf, out[2:]...), nil
}
