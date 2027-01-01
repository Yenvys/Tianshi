<p align="center">
  <img src="docs/banner.png" alt="Tianshi" width="760">
</p>

# Tianshi

Client WhatsApp untuk terminal — TUI layar penuh dan CLI dalam satu executable utama, tanpa browser atau Electron.

![Go](https://img.shields.io/badge/Go-1.27.5-00ADD8?logo=go&logoColor=white)
![Platform](https://img.shields.io/badge/Platform-Windows%2010%2F11-0078D4?logo=windows&logoColor=white)
![Protocol](https://img.shields.io/badge/Protocol-whatsmeow-25D366?logo=whatsapp&logoColor=white)
![TUI](https://img.shields.io/badge/TUI-Bubble%20Tea%20v2-6C60AD)
![License](https://img.shields.io/badge/License-MIT-blue)

---

## Overview

**Tianshi** (`github.com/Yenvys/Tianshi`) adalah client WhatsApp multi-device untuk terminal yang menggabungkan antarmuka TUI layar penuh dengan perintah CLI yang ramah script. Aplikasi utama dikompilasi menjadi satu binary (`tianshi.exe`), sedangkan fitur pengolahan/pemutaran media memakai FFmpeg eksternal bila tersedia.

> Implementasi OS saat ini khusus **Windows 10/11**. Dukungan Linux/macOS (binary `tianshi`, konfigurasi `~/.config/tianshi/`) masih berupa rencana dan belum diimplementasikan.

---

## Preview

![Tampilan chat Tianshi dengan media inline, dokumen, audio, dan pesan suara](docs/preview.jpg)

| Layar awal | Setelan & profil | Mode `--lite` |
| :---: | :---: | :---: |
| ![Layar awal Tianshi](docs/welcome.jpg) | ![Halaman profil Tianshi](docs/profile.jpg) | ![Mode lite Tianshi](docs/lite.jpg) |

*Seluruh nama chat, nama grup, nama file pribadi, dan nomor telepon pada screenshot telah disensor.*

---

## Features

Status kematangan berdasarkan kode dan cakupan test saat ini (`Stabil`, `Terbatas`, `Belum didukung`):

| Area | Status | Cakupan & catatan |
|---|---|---|
| Chat 1:1 & grup | Stabil | Format teks WhatsApp, balasan, edit, reaksi, bintang, daftar pesan disematkan, teruskan, hapus (termasuk sebagai admin grup), arsip, semat chat, blokir, hapus chat, menu klik kanan |
| Tampilan TUI & `--lite` | Stabil | Tema navy-purple, wallpaper statis, animasi layar awal, pencarian inline, badge belum dibaca, notifikasi desktop, menu **Keluar** (tutup atau logout/ganti sesi) |
| Media utama | Stabil | Foto, video, dokumen, pesan suara dengan gelombang suara, file audio, tempel gambar dari clipboard, simpan ke Downloads *(olah/putar media memakai FFmpeg; Sixel bergantung pada terminal)* |
| CLI & otomasi | Stabil | `login`, `logout`, `sync`, `chats`, `read`, `search` (FTS5), `send` (argumen/stdin), `--json`, dan titip kirim IPC saat koneksi dipakai proses lain |
| Profil & privasi | Stabil | Ubah nama, foto profil (JPEG JFIF 640×640), centang biru, privasi status, dan Info/About sementara (`1 jam`–`1 minggu`/kustom) |
| Polling, kontak & lokasi | Terbatas | Dapat dikirim & tampil sebagai kartu; polling mendukung vote dari TUI. Belum ada pelacakan *live location* atau edit polling |
| Channel | Terbatas | Baca-saja (daftar channel diikuti & 50 kiriman terbaru per muat); belum bisa kirim, mengikuti, atau berhenti mengikuti dari TUI |
| Status (Story) | Terbatas | Status 24 jam (kirim teks/foto/video); belum mendukung kirim dokumen/audio atau seluruh interaksi status |
| Acara, undangan, paket stiker, video note & stiker bersuara | Terbatas | Hanya baca/tampil/putar (media via FFmpeg); belum bisa membuat atau mengirim jenis baru ini dari TUI |
| Indikator baca & header grup | Terbatas | Status baca pesan grup berhenti di *terkirim* (belum per anggota); header grup menampilkan total anggota karena jumlah anggota online tidak tersedia |
| Dukungan Linux/macOS | Belum didukung | Masih berupa rencana (implementasi saat ini khusus Windows 10/11) |
| Telepon/video call, multi-akun, broadcast/blast | Belum didukung | Tidak direncanakan dalam rilis saat ini |

Detail perintah dan tombol ada di [docs/cli.md](docs/cli.md) dan [docs/shortcuts.md](docs/shortcuts.md).

---

## Requirements

- **OS:** Windows 10 atau Windows 11.
- **Saat menjalankan binary jadi:**
  - `ffmpeg`, `ffprobe`, dan `ffplay` *(opsional)* untuk menampilkan, memutar, atau mengirim media dan foto profil.
  - **Terminal:** Terminal dengan dukungan Sixel diperlukan untuk menampilkan gambar inline (foto profil, ikon bulat, foto/video/stiker). Windows Terminal **1.22+** direkomendasikan.
  - **Font:** Nerd Font direkomendasikan untuk ikon dan glyph tambahan *(tidak mengaktifkan Sixel)*.
  - Pada terminal tanpa Sixel (mis. `conhost.exe` atau terminal VS Code), foto profil tampil sebagai inisial.
- **Saat membangun dari source:**
  - **Go `1.27.5`** (sesuai `go.mod`; diverifikasi dengan `go version go1.27.5 windows/amd64`).
  - **`gcc` (CGO aktif)** hanya dibutuhkan waktu kompilasi SQLite FTS5, **bukan** saat menjalankan `tianshi.exe` yang sudah di-build.

---

## Installation

### Melalui GitHub Releases (disarankan — Windows 10/11)

Tidak perlu memasang Go atau GCC. Unduh langsung dari [Releases (`v0.1.0`)](https://github.com/Yenvys/Tianshi/releases/tag/v0.1.0) *(atau [rilis terbaru](https://github.com/Yenvys/Tianshi/releases/latest))*:

- `tianshi-windows-amd64.zip` — arsip berisi `tianshi.exe`, `README.md`, `LICENSE`, dan `CHANGELOG.md`
- `tianshi.exe` — binary tunggal siap jalan
- `SHA256SUMS.txt` — checksum SHA-256 untuk verifikasi integritas file
- Catatan perubahan pada [CHANGELOG.md](CHANGELOG.md)

Atau unduh, verifikasi checksum, dan ekstrak lewat PowerShell:

```powershell
# Buat folder lalu unduh ZIP + checksum dari rilis v0.1.0
New-Item -ItemType Directory -Force -Path tianshi | Out-Null
$base = "https://github.com/Yenvys/Tianshi/releases/download/v0.1.0"
Invoke-WebRequest "$base/tianshi-windows-amd64.zip" -OutFile "tianshi\tianshi-windows-amd64.zip"
Invoke-WebRequest "$base/SHA256SUMS.txt" -OutFile "tianshi\SHA256SUMS.txt"

# Verifikasi checksum SHA-256 (pastikan cocok dengan SHA256SUMS.txt)
Get-FileHash "tianshi\tianshi-windows-amd64.zip" -Algorithm SHA256
Get-Content "tianshi\SHA256SUMS.txt"

# Ekstrak dan jalankan
Expand-Archive "tianshi\tianshi-windows-amd64.zip" -DestinationPath "tianshi" -Force
.\tianshi\tianshi.exe
```

*(Opsional)* Pasang FFmpeg bila ingin menampilkan, memutar, atau mengirim media:

```powershell
winget install ffmpeg
```

Rilis baru dibuat otomatis oleh workflow [.github/workflows/release.yml](.github/workflows/release.yml) setiap ada tag `v*`.

### Build dari source

```powershell
# Clone repository
git clone https://github.com/Yenvys/Tianshi.git
cd Tianshi

# (Opsional) Pasang FFmpeg untuk dukungan media
winget install ffmpeg

# Buat folder output lalu build binary Windows
New-Item -ItemType Directory -Force -Path bin | Out-Null
$env:CGO_ENABLED = 1
go build -tags sqlite_fts5 -ldflags "-s -w" -o bin\tianshi.exe ./cmd/tianshi
```

Menjalankan test:

```powershell
go test -tags sqlite_fts5 ./...
```

---

## Quick Start

```powershell
# Tautkan akun (QR code, atau tambah --phone 62812xxxx untuk kode pairing)
.\bin\tianshi.exe login

# Jalankan TUI penuh
.\bin\tianshi.exe

# Jalankan TUI mode ringan
.\bin\tianshi.exe --lite
```

Menjalankan `.\bin\tianshi.exe` saat belum login juga langsung menawarkan kode pairing atau scan QR.

---

## Documentation

- **CLI Usage:** daftar perintah, mode `--lite`, dan contoh `--json`/stdin → [docs/cli.md](docs/cli.md)
- **TUI Shortcuts:** seluruh tombol dan aksi mouse → [docs/shortcuts.md](docs/shortcuts.md)
- **Configuration:** lokasi data (`%LOCALAPPDATA%\tianshi\` di Windows; rencana `~/.config/tianshi/` di Linux/macOS), `config.json`, Info/About, serta **prosedur backup & migrasi aman dari `whatsli`** → [docs/configuration.md](docs/configuration.md)
- **Architecture:** diagram, struktur package, aturan koneksi, dan detail teknis → [docs/architecture.md](docs/architecture.md)
- **Benchmarks:** hasil pengukuran lengkap & catatan pengujian → [docs/bench.md](docs/bench.md)

---

## Performance

Contoh pengukuran pada satu mesin Windows 11 (`-tags sqlite_fts5 -ldflags "-s -w"`, metrik *private working set*):

| Binary | Kondisi | Private WS (sampel) | Waktu / CPU diam |
|---|---|---|---|
| `tianshi.exe` (`7843bda`) | CLI `search yang` / `read -n 50` / `search a -n 100000` (34,8 rb pesan) | 3,9 / 4,1 / 25,1 MB | 77 / 63 / 412 ms |
| `tianshi.exe` (`go test`) | Streaming history sync 19.800 pesan (data buatan) | Heap 3,8 → 3,5 MB | 2,38 dtk |
| `tianshi.exe` (`30eb6c5`) | TUI `--lite` fresh `wt.exe` (`t+12s..23s`) | 12,9 MB | 0 ms / 3 dtk |
| `tianshi.exe` (`30eb6c5`) | TUI FULL idle 12 sesi / ±55 mnt (`wt.exe`) | 16,1–17,3 MB | 0 ms / 3 dtk *(11/12 sesi)* |
| `wa.exe` *(lama)* | `sync --follow` (tanpa TUI) | 10,4 MB | ~0% |
| `wa.exe` *(lama)* | TUI FULL aktif berat (`dab6b18`) | puncak 43,5 MB | — |

Angka di atas **bukan jaminan pemakaian RAM di semua kondisi**. Pemantauan `tianshi.exe` 12 sesi dilakukan dalam kondisi **idle** (belum uji soak 24 jam+ maupun pemakaian aktif berat dengan `tianshi.exe`; puncak aktif berat masih sampel build lama `wa.exe`). Penggunaan aktual bergantung pada jumlah chat dan pesan, media yang dimuat, kondisi koneksi, terminal, konfigurasi sistem, serta durasi aplikasi berjalan. Proses `ffmpeg.exe` berjalan terpisah saat mengolah/memutar media dan langsung dilepas ketika selesai. Rincian pengukuran, matriks uji keandalan, dan keterbatasan pengujian ada di [docs/bench.md](docs/bench.md).

---

## Disclaimer

**Tianshi** adalah client WhatsApp **tidak resmi (unofficial)** yang menggunakan [`go.mau.fi/whatsmeow`](https://github.com/tulir/whatsmeow). Project ini **tidak berafiliasi, disponsori, atau didukung** oleh Meta Platforms, Inc. atau WhatsApp LLC.

- Penggunaan client tidak resmi berisiko pembatasan atau pemblokiran akun sesuai Ketentuan Layanan WhatsApp. Gunakan dengan risiko sendiri.
- Telepon/video call, multi-akun, dan broadcast/blast tidak didukung; header grup menampilkan jumlah total anggota karena jumlah anggota online tidak tersedia.
- Jangan pernah membagikan atau meng-commit `session.db` karena berisi kunci login akun kamu.

---

## License

Dilisensikan di bawah **MIT License** — lihat teks lengkap di [LICENSE](LICENSE) (`Copyright (c) 2027 Yenvys`).
