# Arsitektur & Detail Teknis

## Gambaran Umum

```text
tianshi (TUI)   tianshi send    tianshi search / chats / read / status
      |               |                           |
      |        ada pemegang koneksi?              |
      |         ya /        \ tidak               |
      |     titip lewat   konek sendiri,          |
      |       socket      kirim, keluar           |
      v           v           v                   v
 +----------------------------------+       +-------------+
 | core: whatsmeow (internal/wa)    |------>| messages.db |
 | maksimal satu koneksi aktif      |       +-------------+
 +----------------------------------+
                 |
            session.db
```

## Struktur Package

```text
cmd/tianshi/       entry point binary tianshi
internal/app/      folder data, lock, config, clipboard, file picker, notifikasi (Windows)
internal/wa/       adapter whatsmeow (satu-satunya package yang mengimpor whatsmeow)
internal/store/    SQLite (CGO + FTS5), migrasi schema, keyset pagination
internal/ipc/      server dan client Unix domain socket (AF_UNIX)
internal/book/     resolusi nama kontak dan sanitasi karakter kontrol
internal/media/    decode & konversi media lewat ffmpeg, ffprobe, dan ffplay
internal/cli/      definisi perintah Cobra
internal/tui/      antarmuka Bubble Tea v2, kartu pesan, format teks, Sixel, wallpaper, ornamen
```

## Aturan Arsitektur

1. **Maksimal satu koneksi aktif:** dua koneksi memakai sesi yang sama akan saling memutus, sehingga dijaga file lock (`tianshi.lock`). Membuka TUI saat `tianshi sync --follow` berjalan akan meminta proses `sync` berhenti lewat IPC lalu mengambil alih; TUI kedua akan ditolak.
2. **Setiap proses yang terhubung wajib menangani pesan masuk:** termasuk `tianshi send`. Event handler (`internal/wa/client.go`, `ingest`, `queueHistory`) menyimpan pesan atau notifikasi history sync secara sinkron ke `messages.db` sebelum selesai, sehingga `SynchronousAck` tidak mengirim acknowledgment sebelum penyimpanan selesai. `EnableDecryptedEventBuffer` digunakan untuk mempertahankan hasil dekripsi sementara agar pemrosesan dapat dilanjutkan jika terjadi kegagalan, lalu dibersihkan setelah berhasil.
3. **Perintah baca selalu offline:** `chats`, `read`, `search`, dan `status` hanya membuka `messages.db` tanpa menyambung ke WhatsApp.
4. **Batas `whatsmeow` ketat:** hanya `internal/wa` yang boleh mengimpor `go.mau.fi/whatsmeow`.

## Catatan Implementasi

- **IPC di Windows:** `internal/ipc` menggunakan `net.Listen("unix", path)` dan `net.DialTimeout("unix", path, ...)` (`AF_UNIX` Unix domain socket, didukung Windows 10 build 17063+ dan Windows 11).
- **Stiker bersuara:** dideteksi dari field protobuf `StickerMessage.AudioMessage` langsung di `messages.media`, sehingga berlaku untuk pesan lama maupun baru tanpa migrasi skema. Suara diunduh terpisah dan diputar paralel lewat `ffplay`.
- **Info/About profil (MEX):** dikirim menggunakan `SetStatusMessage` dengan `ephemeral_duration_sec` (`jsontime.Seconds`). Karena `GetUserInfo` pada `whatsmeow` belum membaca field About MEX terbaru dan bisa mengembalikan nilai kosong/spasi dari node `<status>` lama, nilai terakhir yang dipasang dari Tianshi disimpan di tabel `meta` (`self_info` dan `self_info_until`) sampai kedaluwarsa.
- **Konfigurasi ketat:** parser `config.json` menggunakan `DisallowUnknownFields()`.
- **Keamanan media & file:**
  - `ffmpeg`/`ffprobe`/`ffplay` dijalankan dengan `-protocol_whitelist file` dan daftar format terbatas, serta diikat ke Windows Job Object (`JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`) agar ikut berhenti ketika aplikasi ditutup.
  - Encode media berjalan pada `BELOW_NORMAL_PRIORITY_CLASS` dan membuang metadata EXIF/lokasi.
  - File yang disimpan ke Downloads dibersihkan namanya (`safeName`) dan diberi `Zone.Identifier` (`ZoneId=3`).
- **Optimasi TUI & cache SQLite:** cache ornamen dibatasi (`artLoop = 24`, `kompas` dilepas saat membuka chat), baris wallpaper di-memo per baris (`rowMemo`), `debug.FreeOSMemory()` dijalankan setelah idle (5 dtk di FULL, 2 dtk di `--lite`) atau saat jendela kehilangan fokus (`BlurMsg`). Ukuran cache SQLite dibatasi per koneksi.
- **Cakupan OS:** implementasi OS saat ini berada di `internal/app/*_windows.go`, `internal/media/*`, dan `internal/tui/shift_windows.go`.

Rancangan awal dan riwayat milestone tercatat di [PLAN.md](../PLAN.md).
