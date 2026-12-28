package main

import (
	"os"
	"testing"
	"time"

	"minitela/proto"
)

type mudo struct {
	regs map[uint16]bool
	resp []byte
}

func (m *mudo) Close() error               { return nil }
func (m *mudo) Read(p []byte) (int, error) { n := copy(p, m.resp); m.resp = m.resp[n:]; return n, nil }
func (m *mudo) Write(q []byte) (int, error) {
	m.regs[uint16(q[7])<<8|uint16(q[8])] = true
	m.resp = append(m.resp, 'A', 'H', 0x80, 3, 0, 0xD0, q[6], 0, 0, 'M', 'I')
	return len(q), nil
}

func TestEnviaProprio(t *testing.T) {
	m := &mudo{regs: map[uint16]bool{}}
	tela := proto.Nova(m)
	tela.Tema = 4
	d := time.Date(2026, 12, 24, 17, 42, 0, 0, time.Local)
	e := Estado{CPU: 101, GPU: -1, RAM: 88, Bateria: 30, Musica: Musica{Titulo: "Uma música com nome bem comprido demais", Tocando: true, Pos: 500, Dur: 200}, Fila: []Faixa{{"Curta", "Alguém"}, {"Uma outra canção", "Alguém"}},
		Previsao: &Previsao{Cidade: "São José do Rio Preto", Agora: 26, Dias: []Dia{{d, 20, 30, 0}, {d, 20, 30, 3}, {d, 20, 30, 7}}}}
	if err := enviaProprio(tela, e, func() Config { c := padrao(); c.Tema = "proprio4"; return c }(), 2, d); err != nil {
		t.Fatal(err)
	}
	for _, r := range []uint16{2, 1080, 1081, 1108, 1109, 1200, 1216, 1280, 1300, 1308, 1310, 1313, 2012, 2013, 1082, 2014, 2015, 2016, 2017, 2018, 1100, 1102, 1103, 1104, 2003, 2027, 1110, 2032} {
		if !m.regs[r] {
			t.Errorf("faltou %d", r)
		}
	}
	if m.regs[1090] || m.regs[1083] {
		t.Error("escreveu campo que só existe no tema de fábrica")
	}
}

func TestQuebra(t *testing.T) {
	for _, s := range []string{"curta", "Uma música com nome bem comprido demais", "Supercalifragilisticexpialidocious"} {
		a, b := quebra(s, 17)
		if a == "" || len([]rune(a)) > 17 || len([]rune(b)) > 17 {
			t.Errorf("%q %q", a, b)
		}
	}
}

func TestAlgarismos(t *testing.T) {
	for v, quer := range map[int][3]uint32{26: {10, 2, 6}, 5: {10, 10, 5}, -3: {10, 11, 3}, -12: {11, 1, 2}} {
		if r := algarismos(v); r != quer {
			t.Error(v, r)
		}
	}
}

func TestLinhas(t *testing.T) {
	for s, quer := range map[string][3]string{
		"Curta": {"", "", "Curta"}, "Shape of You": {"", "Shape of", "You"}, "Uma música com nome bem comprido demais": {"Uma música", "com nome", "bem compri."},
	} {
		if r := linhasNome(s); r != quer {
			t.Errorf("%q: %q", s, r)
		}
	}
	f := linhasFila([]Faixa{{"Curta", "A"}, {"Blinding Lights", "The Weeknd"}, {"x", "y"}, {"sobra", "z"}})
	if f != [9]string{"", "Curta", "A", "Blinding", "Lights", "The Weeknd", "", "x", "y"} {
		t.Errorf("%q", f)
	}
}

func TestTrocaTema(t *testing.T) {
	c := padrao()
	c.trocaTema(temaAtual)
	if c.Pagina != 1 || len(c.RodizioPags) != 8 {
		t.Error(c)
	}
	c.Tema, c.Pagina, c.RodizioPags = "proprio3", 4, []int{2, 4}
	c.trocaTema(temaAtual)
	if c.Pagina != 4 || len(c.RodizioPags) != 6 {
		t.Error(c)
	}
}

// Acima de 4 MB o visual invadiria a região dos GIFs do app oficial (0x08500000).
func TestTamanhoDoVisual(t *testing.T) {
	if i, err := os.Stat("temas/tema-proprio.acf"); err != nil || i.Size() > 4<<20 {
		t.Error(i, err)
	}
}
