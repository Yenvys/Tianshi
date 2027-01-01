# Changelog

## v0.1.0

Rilis awal publik **Tianshi** (`github.com/Yenvys/Tianshi`) untuk Windows 10/11.

### Fitur utama
- Antarmuka TUI layar penuh bertema navy-purple dengan bingkai tiang, wallpaper statis, animasi layar awal, notifikasi desktop, dan mode `--lite`.
- Perintah CLI ramah script: `login`, `logout`, `sync`, `chats`, `read`, `search` (SQLite FTS5), `send` (argumen atau stdin), dan output `--json`.
- Manajemen chat dasar: pencarian inline, badge belum dibaca, menu klik kanan (info, sematkan, arsipkan, blokir/buka blokir, hapus chat), serta menu **Keluar** (tutup atau logout/ganti sesi).
- Pesan & media: format teks WhatsApp, balasan, edit, reaksi, bintang, daftar pesan disematkan, teruskan, hapus (termasuk sebagai admin grup), foto, video, dokumen, pesan suara, audio, tempel gambar dari clipboard, dan simpan ke Downloads.
- Kartu & fitur tambahan: polling (kirim dan vote), kontak, lokasi, baca acara/undangan grup/paket stiker, Status 24 jam, dan Channel baca-saja.
- Profil & privasi: ubah nama, foto profil (JPEG JFIF 640×640), Info/About sementara, centang biru, dan privasi status.

### Perbaikan & keandalan
- Perbaikan ganti foto profil (`media.Square` di-encode ulang ke JPEG JFIF 1.01 standar dan fallback target JID sendiri bila diperlukan).
- Perbaikan Info/About sementara sesuai format baru WhatsApp (dengan cache lokal).
- Pemulihan antrean history sync setelah keluar mendadak, penanganan error database rusak/hanya-baca, serta delegasi `send` melalui IPC saat koneksi dipegang proses lain.

### Catatan & batasan
- Khusus **Windows 10/11** (`tianshi.exe`). Linux/macOS masih berupa rencana.
- Fitur pengolahan/pemutaran media tetap memerlukan `ffmpeg`/`ffprobe`/`ffplay` di `PATH`.
- TUI belum melalui pengujian soak 24 jam+ otomatis; lihat [docs/bench.md](docs/bench.md) untuk metodologi dan hasil ukur.
