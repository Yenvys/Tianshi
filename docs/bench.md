# Hasil ukur RAM dan CPU

Diukur 31 Desember 2026 di Windows 11 dengan binary rilis (`-ldflags "-s -w"`). RAM adalah *private working set*, angka yang sama dengan kolom Memory di Task Manager. Akun asli: 12 chat berisi pesan, 20 ribu pesan, 298 nama.

| Kondisi | Hasil | Target |
|---|---|---|
| `wa sync --follow`, 10 menit, akun asli | 10,4 MB tertinggi, CPU 61 ms dalam 585 detik | < 15 MB, ~0% |
| `wa` (TUI) baru dibuka lalu diam, akun asli | 14,0 MB | < 20 MB |
| `wa` (TUI) setelah cari, buka chat, dan kirim, lalu diam 30 detik, akun asli | 17,0 MB, CPU 0 ms, 0 byte ditulis ke layar | < 20 MB, ~0% |
| History sync 20 ribu pesan (data buatan) | puncak 30 MB, 1,8 detik | < 40 MB |
| `wa search` satu kata | 9,9 MB, 49 ms | < 20 MB, < 200 ms |
| `wa search a -n 100000` (sengaja ekstrem) | 25,8 MB, 213 ms | - |
| `wa chats` | 4,3 MB, 39 ms | - |
| `wa read` | 5,0 MB, 36 ms | - |
| `wa` (TUI) dengan dukungan gambar dan notifikasi, diam 20 detik, akun asli | 14,7 MB, CPU 0 ms | < 20 MB, ~0% |
| Foto terbuka lalu diam (data buatan) | 10,3 MB, CPU 0 ms | < 20 MB, ~0% |
| Video 480x848 dengan blok warna, 10 gambar per detik, 8 detik (data buatan) | 11,5 MB, CPU 0,53 detik. `ffmpeg` terpisah: 44 MB, sekitar 0,2 detik CPU per detik | - |
| Video 480x848 dengan Sixel, 15 gambar per detik, 8 detik (gambar uji yang ramai) | 16,4 MB, CPU 1,17 detik, sekitar 2 MB per detik ke terminal | - |

Sekali muat ulang layar (ada pesan baru) memakan sekitar 3,4 ms, paling sering tiap 100 ms.

## Temuan

- Tanpa penanganan, TUI diam di 21-23 MB setelah dipakai mengirim, karena Go menahan memori yang sudah tidak dipakai. `debug.FreeOSMemory()` 5 detik setelah kegiatan terakhir menurunkannya ke 17 MB. Timernya mati saat diam, jadi tidak ada biaya CPU.
- `GOGC=50` cuma menurunkan 21,2 MB ke 18,7 MB dan membuat GC jalan hampir tiga kali lebih sering, jadi tidak dipakai.
- Video Sixel lewat `tea.Image` memakan 8,5 detik CPU untuk 8 detik video dan 39 MB, walau cuma 10 gambar per detik. Penulis Sixel sendiri dengan palet tetap butuh 2-4 ms per gambar, dibanding 36-74 ms di library-nya. Foto tetap lewat `tea.Image`, sekali gambar sekitar 0,4 detik CPU.

## Belum diukur

- TUI dipakai seharian penuh.
- Puncak history sync dengan akun asli. Angka di atas memakai data buatan.
