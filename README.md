```text
  ✦
 ╭┼╮   _____ _                 _     _
 ╰┼╯  |_   _(_) __ _ _ __  ___| |__ (_)
  │     | | | |/ _` | '_ \/ __| '_ \| |
  ✦     | | | | (_| | | | \__ \ | | | |
        |_| |_|\__,_|_| |_|___/_| |_|_|
```

# Tianshi

Client WhatsApp untuk terminal — TUI layar penuh dan CLI dalam satu executable utama, tanpa browser atau Electron.

![Go](https://img.shields.io/badge/Go-1.27.5-00ADD8?logo=go&logoColor=white)
![Platform](https://img.shields.io/badge/Platform-Windows%2010%2F11-0078D4?logo=windows&logoColor=white)
![Protocol](https://img.shields.io/badge/Protocol-whatsmeow-25D366?logo=whatsapp&logoColor=white)
![TUI](https://img.shields.io/badge/TUI-Bubble%20Tea%20v2-6C60AD)
![License](https://img.shields.io/badge/License-MIT-blue)

---

## Overview

**Tianshi** (`github.com/Yenvys/tianshi`) adalah client WhatsApp multi-device untuk terminal yang menggabungkan antarmuka TUI layar penuh dengan perintah CLI yang ramah script. Aplikasi utama dikompilasi menjadi satu binary (`tianshi.exe`), sedangkan fitur pengolahan/pemutaran media memakai FFmpeg eksternal bila tersedia.

> Implementasi OS saat ini khusus **Windows 10/11**. Dukungan Linux/macOS (binary `tianshi`, konfigurasi `~/.config/tianshi/`) masih berupa rencana dan belum diimplementasikan.

---

## Preview

Fallback pratinjau ASCII (`112×26`, data contoh, tanpa ANSI warna):

```text
 > Tianshi v0.1.0                                                                          ● Tersambung • 21:53
╔╤═✦══════════════✦═╤╗╔╤═✦════════════════════════════✦═╤╦╤═✦═══════════════════════════════════════════════✦═╤╗
║ ▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄ ║║ Chat Terbaru                 ✦ 3 ║ Budi                                                ║
║  ♦  Chat      (1)  ║╠╪═✦════════════════════════════✦═╪╬╪═✦═══════════════════════════════════════════════✦═╪╣
║ ▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀ ║║  ⌕ Cari chat atau pesan...       ║  pesan ke-232  21:40                                ║
║  ○  Status         ║║   ■   Arsip                      ║  pesan ke-233  21:40     ⡄                  ⡀       ║
║                    ║║       1 chat                 (1) ║  pesan ke-234  21:40     ⡇           ⢠⡴⠶⠶⣦⣄ ⠃       ║
║  ♣  Grup           ║║  K    Keluarga             21:53 ║  pesan ke-235  21:40   ⡠⠤⡧⠤⣀⣀        ⣟⢵⠑⢌⢜⢿⡆⠇       ║
║                    ║║ ▀▀▀▀  ~Ani: rapat jam 8      (1) ║  pesan ke-236  21:40   ⠁⠲⠻⠃⢠⠺⢙⣂⢄     ⢻⣝⣦⡟⡀⢼⡇⡆  ⡀    ║
║  ♥  Kontak         ║║  B    Budi                 21:40 ║  pesan ke-237  21:40   ⠙⠉⡘⠉⠻⠒⣬⡐⡠⢟⢧⠠⢤⠤⠤⢒⠇⢂⣴⡿⠃⠄⠠⠤⡧⠄   ║
║                    ║║ ▀▀▀▀  pesan ke-249               ║  pesan ke-238  21:40     ⡇   ⡡⠨⢢⣈⠤⣥⠐⣈⣴⣤⣶⠿⢋⣀⣤⣤⣀⣀⠁    ║
║  »  Channel        ║║                                  ║  pesan ke-239  21:40   ⣤ ⡇⢤⣄⠈  ⠐⢳⢈⣀⢇⢛⣯⣽⣶⣿⠟⠟⡉⠙⡙⠟⠿⣦⣄  ║
║                    ║║                                  ║  pesan ke-240  21:40   ⣁⣼⣿⣄⡙⠁   ⠉⡇⣎⣸⠘⢛⡕⠠⢐⡬⠔⠒⠁⠒⠢⢅⠍⢻⡆ ║
║  ☼  Setelan        ║║                                  ║  pesan ke-241  21:40   ⡛⢿⣿⠟⣫⡏⠉⠉⠉⣉⡏⠏⢿⠹⠭⠛⠉⠁  ⢀⣤⠤⢤⡈⡡⢹⡗ ║
║                    ║║                                  ║  pesan ke-242  21:40   ⠛⠎⡏⠘⠋⢀  ⢀⡽⢈⠵⡎       ⢸⣽⣶⢶⣾⢶⣽⡇ ║
║  ×  Keluar         ║║                                  ║  pesan ke-243  21:40     ⡇   ⠑⣄⠝⢉⡢⡜ ⠩⢙⠶⢄    ⣿⠿⠿⠧⡂⠿⣧ ║
║                    ║║                                  ║  pesan ke-244  21:40   ⣄⣠⢃⣠⣠⠮⢚⠡⢱⣤⣞⣴⣷⣶⣿⣟⣶⣝⢢⣀ ⠘⠒⠂⢀⢃⢅⣿ ║
║          ⡄     ⡆   ║║                                  ║  pesan ke-245  21:40    ⣴⡴⠄⣘⢐⣼⠰⢊⠈   ⡏⠙⠻⣷⣽⣆⢂⠩⠙⢂⢒⠩⣰⣾⠃ ║
║  ⠠⠆⢀⡀⠤⠒⢒⢒⡗⡒⠢⠤⡈⡉⠏⠁  ║║                                  ║  pesan ke-246  21:40   ⠑⠒⡗⠒⠉⠉⠲⣶⣌⢍⠖⡠⡀⢉⣓⣴⢟⡿⠛⠻⠷⠷⣶⡶⠿⠛⠁  ║
║ ⡀⡤⠊⢅⠘⢀⣃⡨⠭⡯⢅⣘⡀⠃⡨⠓⢦⣀ ║║                                  ║  pesan ke-247  21:40     ⡇ ⢀⣠  ⠉⠛⠷⠶⢤⣵⣵⡷⠟⠁           ║
║⣴⣋⠢⢈⠔⠊⠁   ⡇  ⠈⠑⠦⡁⠔⠁⢦║║                                  ║  pesan ke-248  21:40    ⠈⠁  ⠈                       ║
║⣿⣿⣷⣿⣷⣦    ⡇    ⠔⠉⢢⣵⣾║║                                  ║  pesan ke-249  21:40                                ║
║⣿⣿⣿⣿⣿⣿⣢⡐⠒⠂⡟ ⢤⠔  ⣾⣿⣿⣿║║                                  ║──────────────────────────────────────────╴[+ File]╶─║
║⣿⣿⠿⠿⢿⣿⣿⣿⣤⣄⡇⢀⣀⢰⣾⣿⣿⣿⣿⣿║║                                  ║  ketik pesan...                                     ║
╚╧═✦══════════════✦═╧╝╚╧═✦════════════════════════════✦═╧╩╧═✦═══════════════════════════════════════════════✦═╧╝
  [ i ] tulis   [ f ] file   [ a ] lampirkan   [ ↑↓ ] pilih   [ m ] menu   [ d ] detail   [ / ] cari
```

> Simpan screenshot asli Windows Terminal ke `docs/preview.png` lalu tampilkan di bagian ini agar tampilan warna, foto profil, dan media inline terlihat penuh.

---

## Features

- **Tampilan & Mode Ringan:** tema navy-purple dengan bingkai tiang, wallpaper statis, animasi layar awal, notifikasi desktop, dan mode `--lite` tanpa gambar/animasi untuk penggunaan yang lebih ringan.
- **Chat, Grup, Status & Channel:** pencarian inline, badge belum dibaca, menu klik kanan chat (lihat kontak/info, sematkan, arsipkan, blokir/buka blokir, hapus chat), Status 24 jam, manajemen grup dasar, Channel baca-saja, serta menu **Keluar** (tutup atau logout/ganti sesi).
- **Pesan & Kartu:** format teks WhatsApp (tebal, miring, coret, kode, kutipan, daftar), balasan, edit, reaksi, bintang, daftar pesan disematkan, teruskan, hapus (termasuk sebagai admin grup), dokumen, polling, kontak, lokasi, dan acara.
- **Media:** tampil/putar foto, video, video note, stiker (termasuk stiker bersuara), pesan suara dengan gelombang suara, file audio, tempel gambar dari clipboard, dan simpan ke Downloads. *(Dukungan gambar Sixel bergantung pada terminal; fitur media tertentu memerlukan FFmpeg.)*
- **CLI & Otomasi:** daftar chat, baca riwayat, pencarian FTS5, kirim teks dari argumen/stdin, output `--json`, dan titip kirim ke sesi yang sedang terbuka.
- **Profil & Privasi:** ubah nama, foto profil, centang biru, privasi status, dan Info/About sementara (`1 jam`, `8 jam`, `1 hari`, `2 hari`, `1 minggu`, atau kustom).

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

```powershell
# Clone repository
git clone https://github.com/Yenvys/tianshi.git
cd tianshi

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

| Kondisi | Private WS (sampel) | CPU diam |
|---|---|---|
| `sync --follow` (tanpa TUI) | 10,4 MB | ~0% |
| TUI `--lite` (fresh / idle ±26 mnt / aktif) | 12,3–18,4 MB | 0 ms / 3 dtk |
| TUI FULL (fresh / stabil usai aktif / puncak aktif berat) | 13,4 / 30,1–31,5 / 43,5 MB | 0 ms / 3 dtk |

Angka di atas **bukan jaminan pemakaian RAM di semua kondisi**, dan pengukuran diambil pada build terdahulu saat binary masih bernama `wa.exe` (sebelum rename ke `tianshi.exe`). Penggunaan aktual bergantung pada jumlah chat dan pesan yang disinkronkan, media yang dimuat, kondisi koneksi, terminal, konfigurasi sistem, serta durasi aplikasi berjalan. Proses `ffmpeg.exe` berjalan terpisah saat mengolah/memutar media dan langsung dilepas ketika selesai. Metodologi serta pemisahan pengujian akun asli vs data buatan ada di [docs/bench.md](docs/bench.md).

---

## Disclaimer

**Tianshi** adalah client WhatsApp **tidak resmi (unofficial)** yang menggunakan [`go.mau.fi/whatsmeow`](https://github.com/tulir/whatsmeow). Project ini **tidak berafiliasi, disponsori, atau didukung** oleh Meta Platforms, Inc. atau WhatsApp LLC.

- Penggunaan client tidak resmi berisiko pembatasan atau pemblokiran akun sesuai Ketentuan Layanan WhatsApp. Gunakan dengan risiko sendiri.
- Telepon/video call, multi-akun, dan broadcast/blast tidak didukung; header grup menampilkan jumlah total anggota karena jumlah anggota online tidak tersedia.
- Jangan pernah membagikan atau meng-commit `session.db` karena berisi kunci login akun kamu.

---

## License

Dilisensikan di bawah **MIT License** — lihat teks lengkap di [LICENSE](LICENSE) (`Copyright (c) 2027 Yenvys`).
