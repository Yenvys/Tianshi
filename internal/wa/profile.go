package wa

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.mau.fi/util/jsontime"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/types"

	"github.com/Yenvys/tianshi/internal/media"
)

const (
	avatarAge = 7 * 24 * time.Hour // setelah ini fotonya ditanyakan lagi ke server
	avatarMax = 4 << 20
)

func (c *Client) avatarPath(jid string, full bool) string {
	name := fmt.Sprintf("%x", sha256.Sum256([]byte(jid))) // nomor orang tidak ikut di nama file
	if full {
		name += "-besar"
	}
	return filepath.Join(c.dir, "avatars", name)
}

// Avatar mengembalikan file foto profil orang atau grup, kosong kalau tidak ada atau disembunyikan.
// Disimpan di disk supaya tidak ditanyakan ke server tiap kali daftar chat dibuka. full berarti ukuran aslinya.
func (c *Client) Avatar(ctx context.Context, jid string, full bool) (string, error) {
	path := c.avatarPath(jid, full)
	info, err := os.Stat(path)
	if err == nil && (time.Since(info.ModTime()) < avatarAge || !c.Online()) {
		if info.Size() == 0 { // file kosong berarti sudah ditanyakan dan memang tidak ada
			return "", nil
		}
		return path, nil
	}
	if !c.Online() {
		return "", errOffline
	}
	to, err := address(jid)
	if err != nil {
		return "", err
	}
	var raw []byte
	var pic *types.ProfilePictureInfo
	if to.Server == types.NewsletterServer {
		raw, err = c.channelPhoto(ctx, to, full)
	} else {
		pic, err = c.wm.GetProfilePictureInfo(ctx, to, &whatsmeow.GetProfilePictureParams{Preview: !full})
	}
	switch {
	case errors.Is(err, whatsmeow.ErrProfilePictureNotSet), errors.Is(err, whatsmeow.ErrProfilePictureUnauthorized):
	case err != nil:
		return "", fmt.Errorf("gagal mengambil foto profil: %w", err)
	case pic != nil:
		if raw, err = fetch(ctx, pic.URL); err != nil {
			return "", fmt.Errorf("gagal mengunduh foto profil: %w", err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(path+".tmp", raw, 0o600); err != nil { // jangan sampai separuhnya saja yang tersimpan
		return "", err
	}
	if err := os.Rename(path+".tmp", path); err != nil || len(raw) == 0 {
		return "", err
	}
	return path, nil
}

// fetch mengambil foto profil, yang tidak dienkripsi seperti file di dalam pesan.
func fetch(ctx context.Context, url string) ([]byte, error) {
	if !strings.HasPrefix(url, "https://") {
		return nil, errors.New("alamatnya bukan https")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New(resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, avatarMax))
}

func (c *Client) forgetAvatar(jid types.JID) {
	for _, full := range []bool{false, true} {
		os.Remove(c.avatarPath(c.canon(jid), full))
	}
}

// --- profil sendiri

func (c *Client) SetProfileName(ctx context.Context, name string) error {
	if name = strings.TrimSpace(name); name == "" {
		return errors.New("namanya kosong")
	}
	if !c.wm.WaitForConnection(30 * time.Second) {
		return errOffline
	}
	if err := c.wm.SendAppState(ctx, appstate.BuildSettingPushName(name)); err != nil {
		return fmt.Errorf("gagal mengganti nama: %w", err)
	}
	return nil
}

func (c *Client) SetProfileInfo(ctx context.Context, text string, d time.Duration) error {
	if !c.wm.WaitForConnection(30 * time.Second) {
		return errOffline
	}
	in := types.SetStatusInput{Text: &text}
	if d > 0 {
		in.Duration = jsontime.S(d)
	}
	if err := c.wm.SetStatusMessage(ctx, in); err != nil {
		return fmt.Errorf("gagal mengganti info: %w", err)
	}
	until := int64(0)
	if text != "" && d > 0 {
		until = time.Now().Add(d).Unix()
	}
	if err := c.DB.SetSelfInfo(text, until); err != nil {
		c.log.Warnf("Gagal menyimpan cache info profil: %v", err)
	}
	return nil
}

// SetProfilePhoto memasang foto dari path, dipotong persegi di tengah. path kosong menghapus fotonya.
func (c *Client) SetProfilePhoto(ctx context.Context, path string) error {
	var raw []byte
	if path != "" {
		var err error
		if raw, err = media.Square(ctx, path); err != nil {
			return err
		}
	}
	if !c.wm.WaitForConnection(30 * time.Second) {
		return errOffline
	}
	_, err := c.wm.SetGroupPhoto(ctx, types.EmptyJID, raw) // tanpa tujuan berarti foto kita sendiri
	if errors.Is(err, whatsmeow.ErrInvalidImageFormat) && raw != nil {
		c.logProfilePhotoErr("empty", path, raw, err)
		if self := c.wm.Store.GetJID().ToNonAD(); !self.IsEmpty() {
			_, err = c.wm.SetGroupPhoto(ctx, self, raw)
			if err != nil {
				c.logProfilePhotoErr("self", path, raw, err)
			} else {
				c.log.Warnf("SetProfilePhoto(self) berhasil")
			}
		}
	} else if err != nil {
		c.logProfilePhotoErr("empty", path, raw, err)
	}
	if err != nil {
		return fmt.Errorf("gagal mengganti foto: %w", err)
	}
	c.forgetAvatar(c.wm.Store.GetJID())
	return nil
}

func (c *Client) logProfilePhotoErr(target, path string, raw []byte, err error) {
	var iqErr *whatsmeow.IQError
	code, text, node := 0, "", ""
	if errors.As(err, &iqErr) {
		code, text = iqErr.Code, iqErr.Text
		if iqErr.ErrorNode != nil {
			node = iqErr.ErrorNode.String()
		}
	}
	c.log.Warnf("SetProfilePhoto(%s) gagal: ext=%s len=%d head=%x code=%d text=%q node=%s err=%v",
		target, strings.ToLower(filepath.Ext(path)), len(raw), raw[:min(len(raw), 24)], code, text, node, err)
}
