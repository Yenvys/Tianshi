// Package wa adalah satu-satunya package yang boleh import whatsmeow.
package wa

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"go.mau.fi/whatsmeow"
	wmstore "go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"

	"github.com/Yenvys/tianshi/internal/store"
)

var (
	ErrNotLoggedIn = errors.New("belum login, jalankan `tianshi login` dulu")
	ErrLoggedOut   = errors.New("perangkat ini sudah dicabut dari HP, jalankan `tianshi login` lagi")
)

type Client struct {
	DB      *store.DB
	Changed func() // dipanggil setiap ada data baru atau koneksi berubah, isi sebelum Sync
	// Incoming dipanggil untuk pesan orang lain yang baru saja dikirim, kecuali dari chat yang dibisukan. Isi sebelum Sync.
	Incoming func(store.Message)

	dir     string
	log     waLog.Logger
	session *sqlstore.Container
	wm      *whatsmeow.Client

	started    bool
	loggingOut atomic.Bool
	sending    atomic.Int32  // Send yang belum selesai, Sync menunggu ini
	kick       chan struct{} // ada history sync yang perlu diproses, atau koneksi baru tersambung
	fatal      chan error
	synced     atomic.Bool  // antrean pesan offline sudah habis
	historyErr atomic.Bool  // history sync gagal diproses, dicoba lagi saat tersambung berikutnya
	lastEvent  atomic.Int64 // unix nano
	retries    sync.Map     // ID pesan -> chan *events.MediaRetry
}

// Open membuka session.db dan messages.db di dir tanpa terhubung ke WhatsApp.
// Log ditulis ke out: error saja, atau semuanya kalau debug.
func Open(ctx context.Context, dir string, out io.Writer, debug bool) (*Client, error) {
	c := &Client{dir: dir, log: &logger{out: out, debug: debug, name: "wa"}, Changed: func() {}, Incoming: func(store.Message) {}, kick: make(chan struct{}, 1), fatal: make(chan error, 1)}

	var err error
	if c.DB, err = store.Open(filepath.Join(dir, "messages.db")); err != nil {
		return nil, err
	}
	session, err := store.OpenSQLite(filepath.Join(dir, "session.db"), 256)
	if err != nil {
		c.Close()
		return nil, err
	}
	c.session = sqlstore.NewWithDB(session, "sqlite3", c.log.Sub("session"))
	if err := c.session.Upgrade(ctx); err != nil {
		c.Close()
		return nil, fmt.Errorf("buka session.db: %w", err)
	}
	device, err := c.session.GetFirstDevice(ctx)
	if err != nil {
		c.Close()
		return nil, fmt.Errorf("baca sesi: %w", err)
	}
	c.use(device)
	if err := errors.Join(c.DB.PurgeExpired(), c.DB.Retext(retext)); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

func (c *Client) use(device *wmstore.Device) {
	wmstore.DeviceProps.Os = proto.String("Tianshi") // nama di daftar perangkat tertaut
	c.wm = whatsmeow.NewClient(device, c.log)
	// Server baru diberi tahu setelah handler selesai menyimpan. Hasil dekripsi ikut disimpan,
	// karena pesan yang dikirim ulang tidak bisa didekripsi dua kali.
	c.wm.SynchronousAck = true
	c.wm.EnableDecryptedEventBuffer = true
	c.wm.ManualHistorySyncDownload = true
	c.wm.UseRetryMessageStore = true // `wa send` langsung keluar, padahal penerima bisa minta kirim ulang nanti
	c.wm.AddEventHandlerWithSuccessStatus(c.handle)
}

func (c *Client) Close() {
	if c.wm != nil {
		c.wm.Disconnect()
	}
	if c.session != nil {
		c.session.Close()
	}
	c.DB.Close()
}

func (c *Client) LoggedIn() bool { return c.wm.Store.ID != nil }

func (c *Client) connect() error {
	if c.started {
		return nil // setelah login, whatsmeow menyambung ulang sendiri
	}
	c.started = true
	return c.wm.Connect()
}

// Login menautkan perangkat. Kalau phone kosong, onQR dipanggil tiap kali QR berganti.
// Kalau diisi, onCode dipanggil sekali dengan kode pairing.
func (c *Client) Login(ctx context.Context, phone string, onQR, onCode func(string)) (number string, err error) {
	if c.LoggedIn() {
		return "", fmt.Errorf("sudah login sebagai %s", c.wm.Store.ID.User)
	}
	owner, err := c.DB.Owner()
	if err != nil {
		return "", err
	}
	var rejected error
	c.wm.PrePairCallback = func(jid types.JID, _, _ string) bool {
		if owner != "" && owner != jid.User {
			rejected = fmt.Errorf("riwayat di komputer ini milik %s, jalankan `tianshi logout` dulu untuk menghapusnya", owner)
		}
		return rejected == nil
	}
	qr, err := c.wm.GetQRChannel(ctx)
	if err != nil {
		return "", err
	}
	if err := c.connect(); err != nil {
		return "", fmt.Errorf("gagal menyambung: %w", err)
	}
	last := errors.New("koneksi terputus")
	for item := range qr {
		switch {
		case item == whatsmeow.QRChannelSuccess:
			return c.wm.Store.ID.User, nil
		case item == whatsmeow.QRChannelTimeout:
			last = errors.New("waktu habis, coba `tianshi login` lagi")
		case item == whatsmeow.QRChannelClientOutdated:
			last = errOutdated
		case item.Event != whatsmeow.QRChannelEventCode:
			last = fmt.Errorf("gagal login (%s): %v", item.Event, item.Error)
		case phone == "":
			onQR(item.Code)
		case onCode != nil:
			code, err := c.wm.PairPhone(ctx, phone, true, whatsmeow.PairClientChrome, "Chrome (Windows)")
			if err != nil {
				return "", fmt.Errorf("minta kode pairing: %w", err)
			}
			onCode(code)
			onCode = nil
		}
	}
	if rejected != nil {
		return "", rejected
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return "", last
}

// Logout mencabut perangkat ini dari akun. File lokal dihapus oleh pemanggil.
func (c *Client) Logout(ctx context.Context) error {
	if !c.LoggedIn() {
		return nil // sudah dicabut dari HP
	}
	if err := c.connect(); err != nil {
		return err
	}
	if !c.wm.WaitForConnection(30 * time.Second) {
		return errors.New("tidak bisa tersambung ke WhatsApp")
	}
	c.loggingOut.Store(true)
	err := c.wm.Logout(ctx)
	if err != nil {
		c.loggingOut.Store(false)
	}
	return err
}

// Sync tersambung dan menyimpan semua yang masuk. Dengan follow, jalan terus sampai ctx selesai.
// Tanpa follow, selesai setelah antrean habis dan tidak ada kejadian baru selama quiet.
func (c *Client) Sync(ctx context.Context, follow bool, quiet time.Duration) error {
	if !c.LoggedIn() {
		return ErrNotLoggedIn
	}
	if err := c.DB.SetOwner(c.wm.Store.GetJID().User); err != nil {
		return err
	}
	c.lastEvent.Store(time.Now().UnixNano())
	c.wm.InitialAutoReconnect = follow // TUI tetap bisa dibuka saat internet mati
	if err := c.connect(); err != nil {
		return fmt.Errorf("gagal menyambung: %w", err)
	}
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Go(func() { c.historyLoop(ctx) })
	defer func() {
		c.wm.Disconnect()
		cancel()
		wg.Wait()
	}()

	var tick <-chan time.Time // nil saat follow, supaya tidak ada ticker waktu idle
	if !follow {
		t := time.NewTicker(500 * time.Millisecond)
		defer t.Stop()
		tick = t.C
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-c.fatal:
			return err
		case <-tick:
			idle := time.Since(time.Unix(0, c.lastEvent.Load()))
			if !c.synced.Load() {
				if idle > 2*time.Minute {
					return errors.New("tidak ada jawaban dari WhatsApp")
				}
				continue
			}
			if idle < quiet || c.sending.Load() > 0 {
				continue
			}
			if c.historyErr.Load() {
				return errors.New("riwayat belum lengkap, jalankan `tianshi sync` lagi")
			}
			if id, _, err := c.DB.NextPending(); err != nil || id == "" {
				return err
			}
		}
	}
}

var errOutdated = errors.New("WhatsApp menolak versi client ini, whatsmeow perlu di-update")

func (c *Client) stop(err error) {
	select {
	case c.fatal <- err:
	default:
	}
}

func (c *Client) wake() {
	select {
	case c.kick <- struct{}{}:
	default:
	}
}

// handle mengembalikan false kalau gagal menyimpan, supaya server mengirim ulang pesannya.
func (c *Client) handle(evt any) bool {
	c.lastEvent.Store(time.Now().UnixNano())
	var err error
	switch e := evt.(type) {
	case *events.Message:
		if n := e.Message.GetProtocolMessage().GetHistorySyncNotification(); n != nil {
			err = c.queueHistory(e.Info.ID, n)
		} else {
			err = c.ingest(e)
		}
	case *events.UndecryptableMessage:
		if e.UnavailableType == events.UnavailableTypeViewOnce && wanted(e.Info.Chat) {
			err = c.DB.Save(c.base(e.Info, "viewonce"))
		}
	case *events.Receipt:
		read := e.Type == types.ReceiptTypeRead || e.Type == types.ReceiptTypeReadSelf || e.Type == types.ReceiptTypePlayed
		switch {
		case e.IsFromMe && read && e.Chat == types.StatusBroadcastJID:
			err = c.DB.MarkRead(store.Story + c.canon(e.MessageSender))
		case e.IsFromMe && read:
			err = c.DB.MarkRead(c.canon(e.Chat))
		case e.IsFromMe || e.Chat.Server == types.GroupServer: // shortcut: status di grup berhenti di "terkirim", butuh hitungan per anggota
		case read:
			err = c.DB.Receipt(c.canon(e.Chat), e.MessageIDs, store.StatusRead)
		case e.Type == types.ReceiptTypeDelivered:
			err = c.DB.Receipt(c.canon(e.Chat), e.MessageIDs, store.StatusDelivered)
		}
	case *events.Archive:
		err = c.DB.SetArchived(c.canon(e.JID), e.Action.GetArchived())
	case *events.Pin:
		err = c.DB.SetPinned(c.canon(e.JID), e.Action.GetPinned())
	case *events.Star:
		err = c.DB.Star(c.canon(e.ChatJID), e.MessageID, e.Action.GetStarred())
	case *events.DeleteForMe:
		err = c.DB.Delete(c.canon(e.ChatJID), e.MessageID)
	case *events.MediaRetry:
		if ch, ok := c.retries.Load(e.MessageID); ok {
			select {
			case ch.(chan *events.MediaRetry) <- e:
			default:
			}
		}
	case *events.Picture:
		c.forgetAvatar(e.JID)
	case *events.JoinedGroup:
		err = c.DB.SetName(e.JID.String(), e.GroupInfo.Name)
	case *events.GroupInfo:
		if e.Name != nil {
			err = c.DB.SetName(e.JID.String(), e.Name.Name)
		}
		if e.Ephemeral != nil && err == nil {
			err = c.DB.SetEphemeral(e.JID.String(), int64(e.Ephemeral.DisappearingTimer))
		}
	case *events.Connected:
		c.announce()
		c.wake()
	case *events.PushNameSetting:
		c.announce()
	case *events.OfflineSyncCompleted:
		c.synced.Store(true)
	case *events.LoggedOut:
		if c.loggingOut.Load() {
			return true
		}
		c.stop(ErrLoggedOut)
	case *events.StreamReplaced:
		c.stop(errors.New("sesi ini dipakai proses lain"))
	case *events.ClientOutdated:
		c.stop(errOutdated)
	case *events.TemporaryBan:
		c.stop(fmt.Errorf("nomor ini diblokir sementara: %s", e))
	}
	if err != nil {
		c.log.Errorf("Gagal menyimpan %T: %v", evt, err)
	}
	c.Changed()
	return err == nil
}

// announce mengirim nama tanpa tampil online. Tanpa ini nama kita muncul sebagai "-" di orang lain.
func (c *Client) announce() {
	if c.wm.Store.PushName == "" {
		return // dikirim lagi saat PushNameSetting datang
	}
	if err := c.wm.SendPresence(context.Background(), types.PresenceUnavailable); err != nil {
		c.log.Warnf("Gagal mengirim presence: %v", err)
	}
}
