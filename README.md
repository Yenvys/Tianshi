# whatsli (Tianshi)

Client WhatsApp untuk terminal dalam satu binary Go (`wa`) untuk TUI dan CLI, tanpa browser atau Electron. Fokus utamanya adalah penggunaan RAM dan CPU serendah mungkin saat dibiarkan terbuka seharian.

> Implementasi OS saat ini khusus **Windows** (`internal/app/*_windows.go`, `internal/media/*`, `internal/tui/shift_windows.go`).

## Fitur

### TUI (`wa`)
- **Tema Tianshi:** palet navy-purple, bingkai tiang, wallpaper statis redup di area chat, kompas ASCII bergerak saat belum membuka chat, dan judul tab `(N) Tianshi` untuk jumlah pesan belum dibaca.
- **Mode `--lite`:** mematikan foto profil, Sixel, media inline, wallpaper, dan animasi untuk pemakaian RAM dan CPU startup lebih ringan.
- **Halaman lengkap:** Chat (dengan pencarian inline dan badge belum dibaca), Status (lihat & pasang status 24 jam), Grup (detail, ganti nama, tambah/hapus anggota, keluar, jumlah anggota), Kontak, Channel (baca saja, menyimpan hingga 200 kiriman terbaru per channel), Arsip, serta Setelan (Profil & Privasi).
- **Format teks WhatsApp:** `*tebal*`, `_miring_`, `~coret~`, `` `kode` ``, ```` ```blok kode``` ````, `> kutipan`, dan daftar bullet/bernomor.
- **Aksi pesan:** info pesan, balas, salin, edit, reaksi, teruskan, bintang, sematkan (dengan daftar pesan disematkan di atas isi chat), dan hapus (untuk saya saja, untuk semua orang, atau untuk semua orang sebagai admin grup).
- **Keluar / ganti sesi:** menu `Keluar` di kiri menawarkan **Tutup aplikasi** atau **Logout (ganti sesi)** (cabut perangkat, hapus sesi & riwayat lokal, lalu tawarkan scan QR / kode pairing akun baru). Menjalankan `wa` saat belum login juga langsung menawarkan QR / pairing.
- **Media & kartu pesan:**
  - Foto, video, dan stiker inline lewat `ffmpeg` dan Sixel (di terminal pendukung seperti Windows Terminal).
  - Pesan suara & file audio dengan gelombang suara, durasi, dan pemutaran lewat `ffplay`.
  - Kartu dokumen (badge tipe file, ukuran, jumlah halaman, simpan ke Downloads).
  - Polling (buat & pilih opsi), kontak, lokasi, acara, undangan grup, dan paket stiker.
  - Tempel gambar langsung dari clipboard (`Ctrl+V`).
- **Notifikasi desktop** Windows dan indikator status pesan (`…`, `✓`, `✓✓` abu/biru, gagal terkirim).

### CLI
- Perintah terpisah untuk login, sinkronisasi, daftar chat, baca, cari (FTS5), kirim pesan, dan cek status.
- Output `--json` (satu objek per baris) pada perintah baca (`chats`, `read`, `search`, `status`).
- `wa send` mendukung baca teks dari stdin (`-`), menolak nama ganda tanpa menebak, dan menolak nama profil buatan pengirim (`~`) demi mencegah salah kirim.
- Titip kirim lewat IPC Unix socket (`wa.sock`) saat `wa` atau `wa sync --follow` sedang memegang koneksi.

## Prasyarat

- **Windows 10/11** (IPC memakai Unix socket bawaan Windows 10+).
- **Go 1.27.5+** (sesuai [go.mod](go.mod)).
- **`gcc` (CGO aktif)** karena `github.com/mattn/go-sqlite3` dibangun dengan tag `sqlite_fts5`.
- **`ffmpeg`, `ffprobe`, dan `ffplay`** (opsional, untuk menampilkan/memutar/mengirim foto, video, audio, stiker, dan foto profil):
  ```powershell
  winget install ffmpeg
  ```
- **Windows Terminal** dengan **Nerd Font** disarankan agar foto profil Sixel, ikon bulat, dan media inline tampil penuh. Di `conhost.exe` / PowerShell klasik atau terminal VS Code, foto profil otomatis diganti inisial.

## Build & Test

```powershell
$env:CGO_ENABLED = 1
go build -tags sqlite_fts5 -ldflags "-s -w" -o bin\wa.exe ./cmd/wa
```

Menjalankan test:

```powershell
go test -tags sqlite_fts5 ./...
```

## Cara Pakai

### Tautkan akun & jalankan TUI

```powershell
# Tautkan lewat QR code di terminal
.\bin\wa.exe login

# Atau pakai kode pairing
.\bin\wa.exe login --phone 62812xxxx

# Buka TUI penuh (Tianshi)
.\bin\wa.exe

# Buka TUI hemat RAM (Tianshi Lite)
.\bin\wa.exe --lite
```

### Perintah CLI

| Perintah | Fungsi | Terhubung ke WhatsApp? |
|---|---|---|
| `wa [--lite] [--debug]` | Buka TUI layar penuh; jika belum login akan menawarkan QR / pairing (`--lite` hanya di root) | ya |
| `wa login [--phone 62...]` | Tautkan perangkat lewat QR atau kode pairing | ya |
| `wa logout` | Cabut perangkat, hapus sesi & riwayat lokal (chat di HP aman) | ya |
| `wa send <tujuan> <teks>` | Kirim teks (`-` membaca dari stdin) | ya / titip via IPC |
| `wa sync [--follow]` | Tarik pesan baru, atau tetap tersambung | ya |
| `wa chats [--json]` | Daftar chat | tidak |
| `wa read <chat> [-n 50] [--json]` | Tampilkan pesan terakhir di satu chat | tidak |
| `wa search <kata> [--chat x] [-n 50] [--json]` | Cari pesan di riwayat lokal (FTS5) | tidak |
| `wa status [--json]` | Status login, pemegang koneksi, ukuran DB, dan RAM | tidak |

Flag global `--debug` tersedia di semua perintah untuk menampilkan log koneksi.

Contoh penggunaan script:

```powershell
.\bin\wa.exe chats --json
.\bin\wa.exe search "invoice" -n 20 --json
"Halo dari terminal" | .\bin\wa.exe send 62812xxxx -
```

## Mode `--lite`

Menjalankan `wa --lite` akan:
- Tidak meminta dukungan gambar Sixel (`tea.RequestImageSupport`).
- Mematikan foto profil, media inline, wallpaper, kompas, dan animasi.
- Mengubah header menjadi 1 baris bertanda `[lite]` dan judul jendela menjadi `Tianshi Lite`.
- Mempercepat timer idle pemangkasan memori dari 5 detik menjadi 2 detik.
- Tetap menyediakan kartu teks, dokumen, polling, audio/pesan suara, dan penanda `[foto]`/`[stiker]` yang tetap bisa dibuka dari menu pesan.

## Shortcut TUI

### Global
| Tombol | Fungsi |
|---|---|
| `/` | Cari pesan (atau filter daftar orang saat memilih anggota) |
| `i` | Fokus ke kotak tulis pesan |
| `q` | Keluar |
| `Ctrl+C` | Salin teks yang diblok, atau keluar (2× jika masih ada pesan belum terkirim) |

### Daftar chat
| Tombol | Fungsi |
|---|---|
| `j` / `k` atau `↑` / `↓` | Pindah pilihan |
| `PgUp` / `PgDn` | Lompat per halaman |
| `Enter` | Buka chat |
| `Tab` / `Shift+Tab` | Pindah halaman menu kiri (`Chat`, `Status`, `Grup`, `Kontak`, `Channel`, `Setelan`) |
| `c` | Buka daftar Kontak |
| `s` | Buka Setelan |
| `Esc` | Bersihkan filter pencarian / keluar dari mode Teruskan / kembali dari Arsip |

### Isi chat
| Tombol | Fungsi |
|---|---|
| `j` / `k` atau `↑` / `↓` | Pilih pesan |
| `PgUp` / `PgDn` | Gulir isi chat |
| `G` / `End` | Lompat ke pesan terbaru |
| `Enter` / `m` | Buka menu aksi pesan |
| `d` | Buka detail chat / grup |
| `f` | Pilih file untuk dikirim |
| `a` | Menu lampiran tambahan (file, tempel gambar, polling, kontak, lokasi) |
| `Ctrl+V` | Tempel gambar dari clipboard |
| `Esc` | Kembali ke daftar chat |

### Status & Kotak tulis
- **Status:** `←`/`↑`/`k` sebelumnya, `→`/`↓`/`j` berikutnya, `Space` jeda/lanjut, `Esc` tutup.
- **Kotak tulis:** `Enter` kirim, `Shift+Enter` baris baru, `Ctrl+O` pilih file, `Ctrl+V` tempel gambar, `PgUp`/`PgDn` gulir chat, `Esc` batal edit/balas/lampiran dan keluar ke isi chat.

Klik kanan dan seleksi teks dengan mouse juga didukung.

## Data Lokal & Konfigurasi

Data disimpan di `%LOCALAPPDATA%\whatsli\` (berasal dari `os.UserCacheDir()` + `whatsli`):

| File / Folder | Isi |
|---|---|
| `session.db` | Kunci login WhatsApp. **Jangan di-commit, dibagikan, atau di-sync ke cloud.** |
| `messages.db` | Riwayat chat dan indeks pencarian FTS5 (cache SQLite dibatasi) |
| `config.json` | Setelan privasi: `centang_biru` (bool) dan `lihat_status` (bool) |
| `wa.lock`, `wa.sock` | File lock satu koneksi dan socket IPC |
| `wa.log` | Log koneksi saat TUI berjalan |
| `media/` | File sementara saat membuka/menyiapkan media; dikosongkan saat TUI dibuka dan ditutup |

Contoh `config.json`:

```json
{
  "centang_biru": true,
  "lihat_status": true
}
```

Nama field yang tidak dikenal akan ditolak oleh parser agar salah ketik tidak diam-diam mengaktifkan centang biru.

## Performa & Bukti Pengecekan

Hasil ukur pada Windows 11 dengan binary rilis (`-tags sqlite_fts5 -ldflags "-s -w"`). Metrik RAM utama adalah **private working set** (kolom Memory di Task Manager), diambil dengan `Win32_PerfRawData_PerfProc_Process`. Detail benchmark lain ada di [docs/bench.md](docs/bench.md).

### Ringkasan

| Kondisi | Private WS | CPU diam |
|---|---|---|
| `wa sync --follow` (tanpa TUI, akun asli) | 10,4 MB | ~0% |
| `wa` FULL — baru dibuka & diam di `wt.exe` | 13,36 MB | 0 ms / 3 dtk |
| `wa` FULL — setelah dipakai aktif | 20,21–21,15 MB | 0 ms / 3 dtk |
| `wa --lite` — baru dibuka & diam di `wt.exe` | 12,34–12,58 MB | 0 ms / 3 dtk |
| `wa --lite` — idle ±26 menit | 12,48–16,05 MB | 0 ms / 3 dtk |
| `wa --lite` — setelah dipakai aktif | 17,29–18,35 MB | 0 ms / 3 dtk |

### Uji berdampingan di Windows Terminal (`wt.exe`, fresh idle)

Diukur 1 Januari 2027 (`bin\wa.exe` build `16:40:25`, akun asli, belum membuka chat):

| Mode | PID | Tahap | Private WS | Working Set | Private Bytes | CPU Total |
|---|---|---|---|---|---|---|
| LITE *(uji awal)* | `5084` | settled (±25 dtk+) | 12,34 MB | 31,24 MB | 58,39 MB | 0,234 s |
| FULL | `668` | `t+5s` | 14,39 MB | 33,52 MB | 60,20 MB | 0,266 s |
| FULL | `668` | `t+12s` | 13,36 MB | 32,50 MB | 59,05 MB | 0,266 s |
| FULL | `668` | `t+20s` | 13,36 MB | 32,50 MB | 59,05 MB | 0,266 s |
| FULL | `668` | `t+23s` | 13,36 MB | 32,50 MB | 59,05 MB | 0,266 s |
| LITE | `7520` | `t+5s` | 12,58 MB | 31,46 MB | 58,53 MB | 0,125 s |
| LITE | `7520` | `t+12s` | 12,58 MB | 31,46 MB | 58,53 MB | 0,125 s |
| LITE | `7520` | `t+20s` | 12,48 MB | 31,43 MB | 58,42 MB | 0,125 s |
| LITE | `7520` | `t+23s` | 12,48 MB | 31,43 MB | 58,42 MB | 0,125 s |

Delta CPU `t+20s..23s` pada kedua mode adalah **0 ms** (`ffmpeg`/`ffplay`: 0).

### Log pemantauan berkala `wa.exe --lite` (PID `7520`)

| Waktu | Cek | Private WS | Working Set | Private Bytes | CPU Total | Delta CPU (3 dtk) |
|---|---|---|---|---|---|---|
| `16:45` | `t+23s` | 12,48 MB | 31,43 MB | 58,42 MB | 0,125 s | 0 ms |
| `16:46` | #5 | 12,74 MB | 31,74 MB | 58,66 MB | 0,234 s | 0 ms |
| `16:51` | #6 | 12,88 MB | 31,95 MB | 58,79 MB | 0,266 s | 0 ms |
| `16:56` | #7 | 14,25 MB | 34,05 MB | 60,29 MB | 0,484 s | 0 ms |
| `16:58` | manual | 14,51 MB | 34,32 MB | 60,54 MB | 0,547 s | 0 ms |
| `17:01` | #8 | 14,67 MB | 34,48 MB | 60,68 MB | 0,594 s | 0 ms |
| `17:06` | #9 | 15,64 MB | 38,03 MB | 61,66 MB | 0,938 s | 0 ms |
| `17:11` | #10 | 16,05 MB | 38,48 MB | 62,15 MB | 1,203 s | 0 ms |

### Log pemantauan berkala `wa.exe` FULL (build `dab6b18`, 1 jam)

Diukur 1 Januari 2027 (`"C:\Users\alfar\Documents\code\whatsli\bin\wa.exe"`, akun asli, 12 putaran tiap 5 menit, tanpa `ffmpeg`/`ffplay` yang tertinggal):

| Waktu | Cek | PID | Private WS | Working Set | Private Bytes | CPU Total | Delta CPU (3 dtk) | Catatan |
|---|---|---|---|---|---|---|---|---|
| `19:31` | #0 | `10908` | 23,87 MB | 45,86 MB | 69,21 MB | 4,609 s | 0 ms | idle |
| `19:31` | #1 | `10908` | 23,87 MB | 45,86 MB | 69,21 MB | 4,609 s | 0 ms | idle |
| `19:36` | #2 | `10908` | 37,94 MB | 62,50 MB | 83,14 MB | 10,328 s | 312,5 ms | aktif |
| `19:41` | #3 | `14728` | 21,68 MB | 43,19 MB | 66,82 MB | 1,734 s | 0 ms | idle (sesi baru) |
| `19:46` | #4 | `14728` | 30,75 MB | 52,73 MB | 76,24 MB | 11,734 s | 0 ms | idle usai aktif |
| `19:51` | #5 | `14728` | 31,25 MB | 53,36 MB | 76,73 MB | 14,250 s | 31,2 ms | aktivitas ringan |
| `19:56` | #6 | `14728` | 31,46 MB | 53,61 MB | 76,92 MB | 16,984 s | 0 ms | idle |
| `20:01` | #7 | `14728` | 31,16 MB | 53,32 MB | 76,43 MB | 18,156 s | 46,9 ms | aktivitas ringan |
| `20:06` | #8 | `14728` | 30,51 MB | 52,68 MB | 75,80 MB | 18,953 s | 0 ms | idle |
| `20:11` | #9 | `14728` | 30,07 MB | 52,25 MB | 75,26 MB | 20,359 s | 0 ms | idle |
| `20:16` | #10 | `14728` | 30,26 MB | 52,44 MB | 75,48 MB | 20,516 s | 0 ms | idle |
| `20:21` | #11 | `14728` | 43,47 MB | 68,05 MB | 88,72 MB | 23,438 s | 937,5 ms | aktif berat |
| `20:26` | #12 | `14728` | 43,13 MB | 68,00 MB | 88,37 MB | 32,094 s | 109,4 ms | aktif |

> Catatan: pada mode FULL, puncak saat aktif berat berada di **37,9–43,5 MB**, lalu mendatar/turun ke **30,1–31,5 MB** saat diam dengan CPU **0 ms / 3 dtk**. Untuk pemakaian paling hemat, gunakan `--lite`.

### Sampel saat dipakai aktif (1 Januari 2027)

| Mode | PID | Waktu | Private WS | Working Set | Private Bytes | CPU Total | Delta CPU (3 dtk) |
|---|---|---|---|---|---|---|---|
| FULL *(build `16:20:28`)* | `148` | `16:30` | 20,21 MB | 41,95 MB | 66,51 MB | 1,422 s | 0 ms |
| FULL *(build `16:20:28`)* | `148` | `16:35` | 21,15 MB | 42,68 MB | 67,02 MB | 1,734 s | — |
| FULL *(build `16:20:28`)* | `148` | `16:36` | 21,01 MB | 42,53 MB | 66,78 MB | 1,766 s | 0 ms |
| LITE *(build `16:40:25`)* | `11200` | `16:41` | 17,29 MB | 36,99 MB | 62,82 MB | 0,609 s | 0 ms |
| LITE *(build `16:40:25`)* | `11200` | `16:42` | 18,35 MB | 39,19 MB | 63,88 MB | 1,547 s | 0 ms |

> Catatan: pada uji PID `148`, `wa.exe` dijalankan lewat PowerShell klasik (`conhost.exe`). Build `16:40:25` hanya menambahkan flag `--lite`.

## Arsitektur

```
cmd/wa/            entry point binary
internal/app/      folder data, lock satu koneksi, config, clipboard, file picker, notifikasi (Windows)
internal/wa/       adapter whatsmeow (satu-satunya package yang boleh import whatsmeow)
internal/store/    SQLite, migrasi schema, query keyset, dan FTS5
internal/ipc/      server & client Unix socket untuk titip kirim dan alih koneksi
internal/book/     resolusi nama kontak dan sanitasi teks
internal/media/    decode & konversi foto/video/audio lewat ffmpeg/ffprobe/ffplay
internal/cli/      perintah Cobra
internal/tui/      antarmuka Bubble Tea v2, kartu pesan, format teks, Sixel, wallpaper, dan ornamen
```

Aturan utama:
1. **Maksimal satu proses terhubung ke WhatsApp.** Jika `wa` dibuka saat `wa sync --follow` aktif, TUI mengambil alih lewat IPC; TUI kedua akan ditolak.
2. **Setiap proses yang terhubung wajib menyimpan pesan masuk**, termasuk `wa send` (`SynchronousAck` + `EnableDecryptedEventBuffer`).
3. **Perintah baca tidak pernah membuka koneksi.** `chats`, `read`, `search`, dan `status` hanya membaca SQLite.
4. **Batas `whatsmeow` ketat:** hanya `internal/wa` yang boleh mengimpornya.

## Keamanan & Batasan

- Karakter kontrol di nama dan isi pesan dibuang sebelum ditampilkan ke terminal.
- Media dari orang lain diproses `ffmpeg` dengan `-protocol_whitelist file` dan daftar format terbatas; proses anak diikat ke Windows Job Object agar ikut mati saat `wa` ditutup.
- File yang disimpan ke Downloads dibersihkan namanya (`safeName`) dan diberi `Zone.Identifier` (Mark of the Web).
- Metadata EXIF/lokasi dibuang saat mengunggah foto, video, dan audio.
- **Batasan:** telepon/video call, multi-akun, dan broadcast/blast tidak didukung; WhatsApp/`whatsmeow` juga tidak menyediakan jumlah anggota online secara langsung di grup, sehingga header grup menampilkan jumlah total anggota.

Rancangan awal dan riwayat milestone tercatat di [PLAN.md](PLAN.md).
