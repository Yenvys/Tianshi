// Package media mendekode foto, stiker, video, dan suara lewat ffmpeg, supaya bebannya tidak ada di proses whatsli.
package media

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const createNoWindow = 0x08000000 // tanpa konsol, supaya tidak menulis ke layar atau membaca tombol kita

func command(ctx context.Context, name string, args ...string) (*exec.Cmd, error) {
	path, err := exec.LookPath(name)
	if err != nil {
		return nil, fmt.Errorf("butuh %s, pasang dengan `winget install ffmpeg`", name)
	}
	cmd := exec.CommandContext(ctx, path, append(append([]string{"-loglevel", "error"}, safe...), args...)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	return cmd, nil
}

// File ini dari orang lain. Tanpa batasan ini, isinya bisa berupa daftar putar yang menyuruh ffmpeg membuka
// alamat internet, atau \\komputer\folder yang membuat Windows mengirim data login.
var safe = []string{"-protocol_whitelist", "file", "-format_whitelist",
	"mov,matroska,avi,ogg,mp3,aac,wav,amr,gif,image2,jpeg_pipe,png_pipe,webp_pipe,bmp_pipe,webp,webp_anim"}

// job mematikan semua isinya saat whatsli berakhir, juga kalau terminalnya langsung ditutup.
var job = sync.OnceValue(func() windows.Handle {
	h, _ := windows.CreateJobObject(nil, nil)
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE}}
	windows.SetInformationJobObject(h, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
	return h
})

func start(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	if p, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid)); err == nil {
		windows.AssignProcessToJobObject(job(), p)
		windows.CloseHandle(p)
	}
	return nil
}

// Frames mengecilkan gambar supaya muat di w x h piksel lalu memberikannya ke show.
// fps 0 berarti gambar diam. Selain itu diputar sesuai waktu aslinya sampai habis atau ctx selesai.
func Frames(ctx context.Context, path string, fps, w, h int, show func(*image.NRGBA)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	filter := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease", max(w, 1), max(h, 1))
	if fps > 0 {
		filter = fmt.Sprintf("fps=%d,", fps) + filter
	}
	args := []string{"-nostdin", "-i", path, "-an", "-sn", "-vf", filter}
	if fps == 0 { // palet yang pas untuk gambar ini. Menghitungnya di sini jauh lebih murah daripada di penulis Sixel.
		// trim: palettegen menunggu sampai videonya habis
		args[len(args)-1] = "trim=end_frame=1," + filter + ",split[a][b];[a]palettegen=max_colors=255[p];[b][p]paletteuse=dither=sierra2_4a"
		args = append(args, "-frames:v", "1")
	}
	cmd, err := command(ctx, "ffmpeg", append(args, "-c:v", "pam", "-pix_fmt", "rgba", "-f", "image2pipe", "pipe:1")...)
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := start(cmd); err != nil {
		return err
	}
	defer cmd.Wait()
	defer cancel()
	r, n, began := bufio.NewReaderSize(out, 64<<10), 0, time.Time{}
	for ctx.Err() == nil {
		img, err := readPAM(r)
		if err != nil {
			break
		}
		if n == 0 {
			began = time.Now()
		}
		wait := time.Duration(0)
		if fps > 0 { // ffmpeg menunggu di pipe selama kita tidur
			wait = time.Until(began.Add(time.Duration(n) * time.Second / time.Duration(fps)))
		}
		n++
		if fps > 0 && wait < -time.Second/time.Duration(fps) {
			continue // ketinggalan dari suaranya
		}
		time.Sleep(wait)
		show(img)
	}
	if n == 0 && ctx.Err() == nil {
		return errors.New("file ini tidak bisa ditampilkan")
	}
	return nil
}

// readPAM membaca satu gambar RGBA. Formatnya teks header lalu piksel mentah.
func readPAM(r *bufio.Reader) (*image.NRGBA, error) {
	size := map[string]int{}
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		key, value, _ := strings.Cut(strings.TrimSpace(line), " ")
		if key == "ENDHDR" {
			break
		}
		size[key], _ = strconv.Atoi(value)
	}
	w, h := size["WIDTH"], size["HEIGHT"]
	if w < 1 || h < 1 || w > 4096 || h > 4096 || size["DEPTH"] != 4 || size["MAXVAL"] != 255 {
		return nil, fmt.Errorf("gambar %dx%d tidak dikenal", w, h)
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	_, err := io.ReadFull(r, img.Pix)
	return img, err
}

// Sound memutar suara sampai habis atau ctx selesai.
func Sound(ctx context.Context, path string) error {
	cmd, err := command(ctx, "ffplay", "-nodisp", "-autoexit", "-vn", "-sn", path)
	if err != nil {
		return err
	}
	if err := start(cmd); err != nil {
		return err
	}
	if err := cmd.Wait(); err != nil && ctx.Err() == nil {
		return errors.New("suaranya tidak bisa diputar")
	}
	return nil
}
