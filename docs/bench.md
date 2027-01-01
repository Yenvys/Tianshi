# Hasil Pengukuran RAM dan CPU

Dokumen ini memisahkan **pengujian akun asli** dari **pengujian data buatan** agar pembaca tidak membandingkan skenario yang berbeda seolah-olah setara.

> **Catatan nama binary:** seluruh angka di bawah diambil pada build terdahulu saat executable masih bernama `wa` / `wa.exe` (sebelum rename ke `tianshi` / `tianshi.exe`). Perubahan rename tidak mengubah arsitektur runtime.

## Metodologi Pengujian

- **Metrik RAM:** *private working set* (setara kolom Memory di Task Manager), diambil di Windows melalui `Win32_PerfRawData_PerfProc_Process`.
- **Metrik CPU:** delta `TotalProcessorTime`. Angka seperti `38 ms per detik` berarti **~3,8% dari satu logical CPU**, bukan persentase total kapasitas semua inti CPU komputer.
- **Konfigurasi build:** binary rilis `-tags sqlite_fts5 -ldflags "-s -w"`.
- **Penting:** seluruh angka merupakan sampel pada lingkungan dan kondisi di bawah, **bukan jaminan pemakaian RAM di semua skenario**. Hasil nyata bergantung pada jumlah chat/pesan, media yang dimuat, kondisi koneksi, terminal, konfigurasi sistem, serta durasi aplikasi berjalan.

## Lingkungan Pengujian

- **OS:** Windows 11
- **Terminal:** Windows Terminal (`wt.exe`) untuk uji berdampingan, dan PowerShell klasik (`conhost.exe`) pada sampel awal PID `148` (dicatat terpisah)
- **Dataset akun asli:**
  - Uji 31 Desember 2026: 12 chat berisi pesan, ±20 ribu pesan, 298 nama
  - Uji 1 Januari 2027: ±20 ribu–34,7 ribu pesan (berjalan dengan akun asli)

---

## Pengujian Akun Asli

Kondisi penggunaan nyata — sulit direproduksi secara identik di mesin lain.

### Sync

| Kondisi | Private WS | CPU | Target |
|---|---|---|---|
| `wa sync --follow`, 10 menit (31 Des 2026) | 10,4 MB tertinggi | 61 ms dalam 585 detik (~0%) | < 15 MB, ~0% |

### TUI FULL

| Kondisi | Private WS | CPU | Catatan |
|---|---|---|---|
| Baru dibuka lalu diam (31 Des 2026) | 14,0 MB | — | sebelum redesign/pangkas |
| Usai cari, buka chat, kirim, lalu diam 30 dtk (31 Des 2026) | 17,0 MB | 0 ms, 0 byte ditulis | — |
| Dukungan gambar & notifikasi, diam 20 dtk (31 Des 2026) | 14,7 MB | 0 ms | — |
| Desain baru, diam 65 dtk (31 Des 2026) | 15,2–19,2 MB | 16 ms | versi sebelumnya hari yang sama 16,5–16,8 MB |
| Uji berdampingan di `wt.exe`, fresh idle `t+5s` (`PID 668`, 1 Jan 2027) | 14,39 MB | 0,266 s total | belum membuka chat |
| Uji berdampingan di `wt.exe`, fresh idle `t+12s..23s` (`PID 668`, 1 Jan 2027) | 13,36 MB | 0,266 s total (delta 0 ms / 3 dtk) | `WS 32,50 MB`, `PrivBytes 59,05 MB` |
| Sampel dipakai aktif (`PID 148`, build `16:20:28`, 1 Jan 2027) | 20,21–21,15 MB | 1,422–1,766 s total (delta 0 ms / 3 dtk) | dijalankan lewat `conhost.exe` |

### TUI LITE

| Kondisi | Private WS | CPU | Catatan |
|---|---|---|---|
| Uji awal di `wt.exe`, settled ±25 dtk+ (`PID 5084`, 1 Jan 2027) | 12,34 MB | 0,234 s total (delta 0 ms / 3 dtk) | `WS 31,24 MB`, `PrivBytes 58,39 MB` |
| Uji berdampingan di `wt.exe`, fresh idle `t+5s..12s` (`PID 7520`, 1 Jan 2027) | 12,58 MB | 0,125 s total | belum membuka chat |
| Uji berdampingan di `wt.exe`, fresh idle `t+20s..23s` (`PID 7520`, 1 Jan 2027) | 12,48 MB | 0,125 s total (delta 0 ms / 3 dtk) | `WS 31,43 MB`, `PrivBytes 58,42 MB` |
| Sampel dipakai aktif (`PID 11200`, `16:41`, 1 Jan 2027) | 17,29 MB | 0,609 s total (delta 0 ms / 3 dtk) | `WS 36,99 MB`, `PrivBytes 62,82 MB` |
| Sampel dipakai aktif (`PID 11200`, `16:42`, 1 Jan 2027) | 18,35 MB | 1,547 s total (delta 0 ms / 3 dtk) | `WS 39,19 MB`, `PrivBytes 63,88 MB` |

---

## Pengujian Data Buatan

Pengujian terkontrol dengan jumlah pesan dan kondisi tetap.

### History Sync

| Kondisi | Puncak RAM | Durasi | Target |
|---|---|---|---|
| History sync 20 ribu pesan (data buatan) | 30 MB | 1,8 detik | < 40 MB |

### Chat Rendering

*(CPU dinyatakan per satu logical CPU.)*

| Kondisi | Private WS | CPU | Output ke Terminal |
|---|---|---|---|
| Ornamen bergerak, belum ada chat, 150×45, 12 dtk | 15,1 MB | 38 ms/dtk (~3,8%) | 30 KB/dtk |
| Chat terbuka, 150×45, 12 dtk | 15,3 MB | 30 ms/dtk (~3,0%) | 3 KB/dtk |
| Chat berisi foto, video, dan stiker inline | 17,6 MB | 38 ms/dtk (~3,8%) | 3 KB/dtk |
| Dua keadaan di atas saat jendela tidak aktif | 11,2–13,8 MB | 0 ms | — |
| Logo & judul baru, belum ada chat, 150×45, 12 dtk | 16,1 MB | 57 ms/dtk (~5,7%) | 39 KB/dtk |
| Chat grup dengan foto pengirim | 16,0 MB | 25 ms/dtk (~2,5%) | 5 KB/dtk |
| Chat berisi media dengan gelembung baru | 18,3 MB | 43 ms/dtk (~4,3%) | 5 KB/dtk |
| Halaman Setelan | 16,0 MB | 35 ms/dtk (~3,5%) | 5 KB/dtk |

### Media Rendering

| Kondisi | Private WS | CPU | Keterangan |
|---|---|---|---|
| Foto terbuka lalu diam | 10,3 MB | 0 ms | — |
| Video 480×848, blok warna, 10 fps, 8 dtk | 11,5 MB | 0,53 s | `ffmpeg` terpisah: ~44 MB, ~0,2 s CPU/dtk (~20% satu logical CPU) |
| Video 480×848, Sixel, 15 fps, 8 dtk (gambar uji ramai) | 16,4 MB | 1,17 s | sekitar 2 MB/dtk ke terminal |

### Terminal Output

- Sekali muat ulang layar saat ada pesan baru: ~3,4 ms, digabung paling sering tiap 100 ms.
- Baris dengan emoji ditulis ulang penuh oleh renderer saat berubah; memisahkan ornamen bergerak dari baris media menurunkan output dari `49 KB/dtk` menjadi `3 KB/dtk`.

---

## Pengujian CLI

| Perintah | Private WS | Waktu selesai |
|---|---|---|
| `wa search` satu kata | 9,9 MB | 49 ms |
| `wa search a -n 100000` (sengaja ekstrem) | 25,8 MB | 213 ms |
| `wa chats` | 4,3 MB | 39 ms |
| `wa read` | 5,0 MB | 36 ms |

---

## Pemantauan Jangka Panjang

*(Akun asli, 1 Januari 2027, build terdahulu `wa.exe`.)*

### `--lite` — ±26 menit (`PID 7520`)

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

### FULL — 1 jam (build `dab6b18`, 12 putaran tiap 5 menit)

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

Pada seluruh sampel di atas, tidak ada proses `ffmpeg` atau `ffplay` yang tertinggal aktif setelah pemutaran/pengolahan selesai.

---

## Temuan dan Optimasi

- Tanpa pelepasan memori, TUI diam di 21–23 MB setelah mengirim pesan karena runtime Go menahan memori bebas. `debug.FreeOSMemory()` setelah jeda idle (5 detik di FULL, 2 detik di `--lite`) atau saat kehilangan fokus (`BlurMsg`) menurunkannya kembali ke ~17 MB pada dataset 31 Des 2026.
- `GOGC=50` hanya menurunkan 21,2 MB ke 18,7 MB namun memicu GC hampir tiga kali lebih sering, sehingga tetap memakai nilai bawaan.
- Ornamen bergerak pada baris berisi emoji menyebabkan baris ditulis ulang 8 kali per detik (`49 KB/dtk`); menghentikan gerak pada baris tersebut menurunkannya menjadi `3 KB/dtk`.
- `palettegen` tanpa `trim=end_frame=1` membaca seluruh video (2,3 dtk untuk video 14 dtk); dengan `trim=end_frame=1` turun menjadi 0,16 dtk.
- Video Sixel lewat `tea.Image` menghabiskan 8,5 dtk CPU untuk video 8 dtk dan 39 MB RAM (10 fps). Penulis Sixel palet tetap membutuhkan 2–4 ms per frame dibanding 36–74 ms di library. Foto tetap memakai `tea.Image` (~0,4 dtk CPU sekali gambar).

---

## Keterbatasan Pengujian

- TUI belum diuji berjalan seharian penuh (24 jam+).
- Puncak history sync baru diukur dengan data buatan, belum dengan akun asli berskala besar.
- Pemantauan 1 jam pada akun asli dilakukan selama penggunaan interaktif biasa, bukan skenario otomatis yang bisa diulang identik.
- Pengujian baru dilakukan di Windows 11.
