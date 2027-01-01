package tui

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Yenvys/tianshi/internal/store"
)

// inGroup membuka detail grup Keluarga, berisi kita, Budi, dan Ani.
func inGroup(t *testing.T, admin bool) *fake {
	t.Helper()
	f := start(t, 100, 50)
	f.detail = store.About{
		Text: "Rapat\x1b[31m tiap Jumat\nJangan telat", Created: time.Date(2024, 1, 3, 12, 0, 0, 0, time.Local), Count: 3,
		Admin: admin, CanRename: admin, CanAdd: admin,
		Members: []store.Member{{JID: ani, Addr: "9@lid"}, {JID: budi, Addr: "8@lid", Admin: true, Owner: true}, {JID: gw, Addr: "7@lid", Admin: admin}},
	}
	f.click("Keluarga", tea.MouseLeft)
	f.click("Keluarga", tea.MouseLeft) // sekarang yang kena judul di atas chat
	return f
}

func TestDetailGrup(t *testing.T) {
	f := inGroup(t, true)
	f.want("detail", true, "Kembali", "Deskripsi", "Rapat[31m tiap Jumat", "Jangan telat", "dibuat 3 Jan 2024", "3 anggota", "~Ani")
	for who, role := range map[string]string{"Anda": "admin", "Budi": "pembuat"} {
		if _, y := f.atPane(who + " "); !strings.Contains(strings.Split(f.screen(), "\n")[y], role) {
			t.Errorf("%s bukan %s\n%s", who, role, f.screen())
		}
	}
	f.want("isi chat tertutup", false, "Ketik pesan")
	_, me := f.atPane("Anda ")
	_, first := f.atPane("Budi ")
	if _, last := f.atPane("~Ani "); me > first || first > last {
		t.Fatalf("urutan anggota: gw %d, admin %d, biasa %d", me, first, last)
	}

	// Selama halaman ini terbuka, pesan baru belum terlihat, jadi belum dibaca.
	n := len(f.read)
	f.DB.Save(store.Message{Chat: grup, Sender: ani, ID: "G2", TS: time.Now().Unix(), Kind: "text", Text: "baru datang"})
	f.do(reloadMsg{})
	if len(f.read) != n {
		t.Fatal("ditandai dibaca padahal tertutup halaman detail")
	}
	f.click("Kembali", tea.MouseLeft)
	f.want("kembali ke chat", true, "baru datang", "Ketik pesan")
	if len(f.read) != n+1 {
		t.Fatal("tidak ditandai dibaca setelah kelihatan")
	}

	f.keys("d")
	f.want("lewat keyboard", true, "3 anggota")
	f.tap("~Ani ")
	f.want("chat pribadinya", true, "halo dari arsip", "Ketik pesan")
	f.want("chat pribadinya", false, "3 anggota")
	if f.chat != ani {
		t.Fatalf("yang terbuka %q", f.chat)
	}
}

func TestDetailChatPribadi(t *testing.T) {
	f := start(t, 100, 40)
	f.detail = store.About{Text: "lagi sibuk"}
	f.click("Budi", tea.MouseLeft)
	f.keys("d")
	f.want("detail", true, "+62811", "Info", "lagi sibuk")
	f.want("bukan grup", false, "anggota", "Keluar dari grup", "dibuat")
	f.detail.Text = ""
	f.keys("esc", "d")
	f.want("tanpa info", true, "Tidak tersedia atau disembunyikan")
	f.keys("esc", "i", "halo", "enter")
	f.wantSent(budi + "|halo|")
}

func TestDetailGagalAtauTelat(t *testing.T) {
	f := start(t, 100, 24)
	f.err = errors.New("tidak bisa tersambung")
	f.click("Budi", tea.MouseLeft)
	f.keys("d")
	f.want("gagal", true, "tidak bisa tersambung", "pesan ke-249")

	f.err = nil
	_, cmd := f.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})
	f.want("menunggu", true, "Mengambil detail")
	f.click("Keluarga", tea.MouseLeft)
	f.detail.Text = "info grup"
	f.keys("d")
	f.detail.Text = "info Budi"
	f.run(cmd) // jawaban untuk Budi datang setelah pindah ke grup
	f.want("tidak tertukar", true, "info grup")
	f.want("tidak tertukar", false, "info Budi")
}

func TestGantiNamaGrup(t *testing.T) {
	f := inGroup(t, true)
	f.click("Ubah nama", tea.MouseLeft)
	f.want("nama lama sudah terisi", true, "Nama baru: Keluarga")
	f.keys(" Besar", "enter")
	f.want("ditanya dulu", true, "Ubah menjadi Keluarga Besar", "Batal")
	f.keys("enter") // yang tersorot Batal
	f.wantDid()
	f.want("masih bisa diperbaiki", true, "Nama baru: Keluarga Besar")
	f.keys("enter")
	f.click("Ubah menjadi Keluarga Besar", tea.MouseLeft)
	f.wantDid("rename " + grup + " Keluarga Besar")
	f.want("judul ikut", true, "Keluarga Besar", "3 anggota", "Nama grup diperbarui")
	if f.asked != 3 { // buka grup (jumlah anggota) + buka detail + setelah ganti nama
		t.Fatalf("detail diambil %d kali, mau 3", f.asked)
	}

	f.click("Ubah nama", tea.MouseLeft)
	f.query.SetValue("   ")
	f.keys("enter", "esc")
	f.want("nama kosong tidak dikirim", false, "Batal")
	f.want("Esc cuma menutup isian", true, "3 anggota")
	f.wantDid()
}

func TestTambahDanKeluarkanAnggota(t *testing.T) {
	f := inGroup(t, true)
	f.click("Tambah anggota", tea.MouseLeft)
	f.keys("tidak ada", "enter")
	f.want("tidak ketemu", true, `tidak ada chat atau kontak "tidak ada"`, "Nama atau nomor:")
	f.query.SetValue("budi")
	f.keys("enter")
	f.want("sudah anggota", true, "Budi sudah menjadi anggota")
	f.query.SetValue("keluarga")
	f.keys("enter")
	f.want("grup bukan orang", true, "merupakan grup")
	f.query.SetValue("62833-0000-000")
	f.keys("enter")
	f.wantDid()
	f.click("Tambah +628330000000", tea.MouseLeft)
	f.wantDid("member " + grup + " 628330000000@s.whatsapp.net true")

	f.menu("~Ani ")
	f.want("menu", true, "Buka chat")
	f.click("Keluarkan dari grup", tea.MouseLeft)
	f.wantDid()
	f.click("Keluarkan ~Ani (+62822)", tea.MouseLeft)
	f.wantDid("member " + grup + " 9@lid false")

	for _, who := range []string{"Anda ", "Budi "} {
		f.menu(who)
		f.want("menu "+who, true, "Buka chat")
		f.want("menu "+who, false, "Keluarkan")
		f.keys("esc")
	}

	// Ditolak server: alasannya kelihatan dan halamannya tetap terbuka.
	f.menu("~Ani ")
	f.click("Keluarkan dari grup", tea.MouseLeft)
	f.err = errors.New("cuma admin yang boleh")
	f.click("Keluarkan ~Ani (+62822)", tea.MouseLeft)
	f.want("ditolak", true, "cuma admin yang boleh", "3 anggota")
}

func TestKeluarGrup(t *testing.T) {
	f := inGroup(t, true)
	f.click("Keluar dari grup", tea.MouseLeft)
	f.keys("enter")
	f.wantDid()
	f.click("Keluar dari grup", tea.MouseLeft)
	f.gone = errors.New("sudah bukan anggota grup ini") // jawaban server setelah kita keluar
	f.click("Ya, keluar dari grup", tea.MouseLeft)
	f.wantDid("leave " + grup)
	f.want("kembali ke riwayat", true, "sudah bukan anggota grup ini", "rapat jam 8")
}

func TestDetailBukanAdmin(t *testing.T) {
	f := inGroup(t, false)
	f.want("bukan admin", false, "Ubah nama", "Tambah anggota")
	f.want("bukan admin", true, "Keluar dari grup")
	f.menu("~Ani ")
	f.want("menu", true, "Buka chat")
	f.want("menu", false, "Keluarkan")
}

func TestDetailLewatKeyboard(t *testing.T) {
	f := inGroup(t, true)
	for i := range 200 {
		f.detail.Members = append(f.detail.Members, store.Member{JID: fmt.Sprintf("6299%03d@s.whatsapp.net", i)})
	}
	f.keys("esc", "d")
	for range 30 {
		f.keys("pgdown")
	}
	f.want("paling bawah", true, "+6299199")
	f.keys("m")
	f.want("menu anggota", true, "Buka chat", "Keluarkan dari grup")
	f.keys("esc", "enter")
	if f.chat != "6299199@s.whatsapp.net" {
		t.Fatalf("yang terbuka %q", f.chat)
	}
	f.want("chat baru yang masih kosong", true, "+6299199", "Ketik pesan")
}

func TestDetailStatusTidakAda(t *testing.T) {
	f := withStories(t)
	f.click("Status", tea.MouseLeft)
	f.click("Budi", tea.MouseLeft)
	f.keys("d")
	f.want("status", true, "liburan", "Status kontak hanya dapat dilihat")
	if f.asked != 0 {
		t.Fatal("status tidak punya detail")
	}
}

func TestUkuranDetail(t *testing.T) {
	for _, size := range [][2]int{{120, 30}, {80, 24}, {60, 20}, {20, 6}, {5, 3}, {1, 1}} {
		f := inGroup(t, true)
		f.detail.Text = strings.Repeat("panjang sekali 😀 ", 40)
		f.do(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		for _, step := range [][]string{{"esc", "d"}, {"j", "j", "pgdown", "m"}, {"esc", "pgup", "enter"}} {
			f.keys(step...)
			lines := strings.Split(f.View().Content, "\n")
			if len(lines) != size[1] {
				t.Fatalf("%v langkah %v: %d baris", size, step, len(lines))
			}
			for _, l := range lines {
				if w := ansi.StringWidth(l); w > size[0] {
					t.Fatalf("%v langkah %v: lebar %d\n%q", size, step, w, ansi.Strip(l))
				}
			}
		}
	}
}
