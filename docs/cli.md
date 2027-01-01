# Referensi CLI

Perintah dijalankan melalui binary `tianshi.exe` (Windows). Nama `tianshi` untuk Linux/macOS masih berupa rencana dan belum diimplementasikan.

## Daftar Perintah

| Perintah | Fungsi | Koneksi ke WhatsApp? |
|---|---|---|
| `tianshi [--lite] [--debug]` | Buka TUI layar penuh; menawarkan kode pairing atau scan QR jika belum login (`--lite` hanya di perintah utama) | ya |
| `tianshi login [--phone 62...]` | Tautkan perangkat lewat QR code atau kode pairing | ya |
| `tianshi logout` | Cabut perangkat dari akun, hapus sesi dan riwayat lokal setelah konfirmasi (chat di HP tidak tersentuh) | ya |
| `tianshi send <tujuan> <teks>` | Kirim pesan teks (`-` membaca isi pesan dari stdin) | ya / titip via IPC |
| `tianshi sync [--follow]` | Tarik pesan baru, atau tetap tersambung hingga `Ctrl+C` | ya |
| `tianshi chats [--json]` | Tampilkan daftar chat | tidak |
| `tianshi read <chat> [-n 50] [--json]` | Tampilkan pesan terakhir di satu chat | tidak |
| `tianshi search <kata> [--chat x] [-n 50] [--json]` | Cari pesan di riwayat lokal (SQLite FTS5) | tidak |
| `tianshi status [--json]` | Tampilkan status login, pemegang koneksi, ukuran database, dan RAM | tidak |

Flag global `--debug` tersedia di semua perintah untuk menampilkan log koneksi.

## Mode `--lite`

`tianshi --lite` menonaktifkan fitur visual yang lebih berat:
- Tidak meminta dukungan gambar Sixel ke terminal.
- Mematikan foto profil, media inline, wallpaper, kompas, dan animasi.
- Header diringkas menjadi 1 baris bertanda `[lite]` dengan judul jendela `Tianshi Lite`.
- Timer idle untuk melepas memori tak terpakai dipercepat dari 5 detik menjadi 2 detik.
- Kartu teks, dokumen, polling, pesan suara/audio, dan penanda `[foto]` / `[stiker]` / `[stiker bersuara]` tetap tersedia dan bisa dibuka dari menu pesan.

## Format Output `--json` & Scripting

Perintah baca (`chats`, `read`, `search`, `status`) mendukung `--json` yang mencetak satu objek JSON per baris (JSON Lines):

```powershell
.\bin\tianshi.exe chats --json
.\bin\tianshi.exe read "Budi" -n 20 --json
.\bin\tianshi.exe search "invoice" --chat "Budi" -n 20 --json
.\bin\tianshi.exe status --json
```

Mengirim teks lewat stdin:

```powershell
"Halo dari terminal" | .\bin\tianshi.exe send 62812xxxx -
```

Catatan keamanan pengiriman:
- `tianshi send` tidak pernah menebak jika nama kontak cocok dengan lebih dari satu entri; program akan menampilkan daftar yang cocok dan keluar dengan error.
- Nama tampilan buatan pengirim sendiri ditandai `~` dan ditolak oleh `tianshi send` (harus memakai nomor) agar tidak salah kirim.
- Jika TUI atau `tianshi sync --follow` sedang memegang koneksi, `tianshi send` menitipkan pengiriman lewat Unix domain socket lokal (`tianshi.sock`).
