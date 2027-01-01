package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/Yenvys/tianshi/internal/store"
)

// save menyimpan pesan yang baru masuk, seperti yang dilakukan sync.
func (f *fake) save(msgs ...store.Message) {
	f.t.Helper()
	for i, x := range msgs {
		if x.TS == 0 {
			x.TS = time.Now().Unix() + int64(i)
		}
		if err := f.DB.Save(x); err != nil {
			f.t.Fatal(err)
		}
	}
	f.do(reloadMsg{})
}

func TestTandaFormat(t *testing.T) {
	for in, want := range map[string]string{
		"*tebal* _miring_ ~coret~ `kode`": "<b>tebal</b> <i>miring</i> <s>coret</s> <c>kode</c>",
		"*_dua_ gaya*":                    "<bi>dua</bi><b> gaya</b>",
		"~*_tiga_*~":                      "<bis>tiga</bis>",
		"(*tebal*), _miring_!":            "(<b>tebal</b>), <i>miring</i>!",
		"2*3*4 dan nama_file_ini":         "2*3*4 dan nama_file_ini",
		"* bukan * juga *bukan *":         "* bukan * juga *bukan *",
		"*putus\ndi sini*":                "*putus\ndi sini*",
		"`*apa adanya*`":                  "<c>*apa adanya*</c>",
		"**dobel**":                       "*<b>dobel</b>*",
		"*":                               "*",
		"****":                            "****",
		"*\x0e@Budi_Ani*\x0f*":            "<bt>@Budi_Ani*</bt>",
		"halo \x0e@Budi\x0f!":             "halo <t>@Budi</t>!",
	} {
		got := ""
		for _, r := range runs(in, 0) {
			if tag := r.look.String(); tag != "" {
				r.text = "<" + tag + ">" + r.text + "</" + tag + ">"
			}
			got += r.text
		}
		if got != want {
			t.Errorf("%q\n dapat %q\n mau   %q", in, got, want)
		}
	}
	if got := unmark("> *Promo* _hari ini_\n```x := 1```\n- satu\n\x0e@Budi\x0f"); got != "Promo hari ini\nx := 1\n• satu\n@Budi" {
		t.Errorf("tanpa tanda: %q", got)
	}
}

// Pesan ini dari orang lain, jadi tidak boleh membuat layarnya macet.
func TestTandaFormatPanjang(t *testing.T) {
	began := time.Now()
	for _, s := range []string{"*a ", "_*~a ", "`", "*a_", "```", "> *_"} {
		runs(strings.Repeat(s, 65536/len(s)), 0)
		unmark(strings.Repeat(s, 65536/len(s)))
	}
	if d := time.Since(began); d > 2*time.Second {
		t.Fatalf("butuh %v", d)
	}
}

func TestFormatDiGelembung(t *testing.T) {
	f := start(t, 100, 40)
	copied := ""
	f.copy = func(s string) error { copied = s; return nil }
	f.save(store.Message{Chat: ani, Sender: ani, ID: "F1", Kind: "text", Text: "*Jadwal* besok\n> kata _Budi_ kemarin\n> jam delapan\n- bawa ~air~ minum\n* bawa bekal\n1. kumpul\n```\nfunc main() {\n    *p*\n}\n```\nselesai"})
	f.visit(ani)
	f.want("isi", true, "Jadwal besok", "▎ kata Budi kemarin", "▎ jam delapan", "• bawa air minum", "• bawa bekal", "1. kumpul", "func main() {", "    *p*", "selesai")
	f.want("tandanya hilang", false, "*Jadwal*", "_Budi_", "~air~", "```", "> kata")
	for word, code := range map[string]string{"Jadwal": "1", "Budi": "3", "air": "9"} {
		found := false
		for _, l := range f.lines {
			before, _, ok := strings.Cut(l.text, word)
			at := strings.LastIndex(before, "\x1b[")
			found = found || ok && at >= 0 && strings.Contains(";"+strings.TrimSuffix(before[at+2:], "m")+";", ";"+code+";")
		}
		if !found {
			t.Errorf("%s tidak bergaya %s", word, code)
		}
	}
	// Di daftar dan kutipan cukup isinya, tapi yang disalin tetap dengan tandanya.
	f.setFolder(rowArsip)
	f.want("daftar", true, "Jadwal besok ka…")
	f.menu("Jadwal", "Salin")
	if !strings.HasPrefix(copied, "*Jadwal* besok\n> kata _Budi_") {
		t.Errorf("disalin %q", copied)
	}
}

func TestFormatBarisPanjang(t *testing.T) {
	f := start(t, 80, 40)
	f.save(store.Message{Chat: ani, Sender: ani, ID: "F1", Kind: "text", Text: "> " + strings.Repeat("kutipan ", 30) + "\n- " + strings.Repeat("daftar ", 30) + "\n*" + strings.Repeat("tebal ", 30) + "akhir*"})
	f.visit(ani)
	quoted, hanging := 0, 0
	for _, l := range f.lines {
		s := ansi.Strip(l.text)
		if strings.Contains(s, "kutipan") {
			if quoted++; !strings.Contains(s, "▎ kutipan") {
				t.Errorf("lanjutan kutipan tanpa garis: %q", s)
			}
		}
		if strings.Contains(s, "daftar") && !strings.Contains(s, "•") {
			if hanging++; !strings.Contains(s, "  daftar") {
				t.Errorf("lanjutan daftar tidak menjorok: %q", s)
			}
		}
		if strings.Contains(s, "tebal") && !strings.Contains(l.text, "\x1b[1") {
			t.Errorf("lanjutannya tidak tebal: %q", l.text)
		}
		if ansi.StringWidth(l.text) > f.paneW()-1 {
			t.Errorf("kepanjangan: %q", s)
		}
	}
	if quoted < 2 || hanging < 1 {
		t.Fatalf("kutipan %d baris, lanjutan daftar %d baris", quoted, hanging)
	}
}
