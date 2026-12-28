package main

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"minitela/proto"
)

func TestTelas5(t *testing.T) {
	d := time.Date(2026, 12, 24, 21, 42, 7, 0, time.Local)
	e := Estado{CPU: 40, GPU: 101, RAM: 60, Bateria: 12, TempCPU: 97, Musica: Musica{Titulo: "Uma música com nome bem comprido demais", Artista: "Alguém", Tocando: true, Pos: 4000, Dur: 3725}, Fila: []Faixa{{"Curta", "Alguém"}},
		Previsao: &Previsao{Cidade: "São José do Rio Preto", Agora: -12, Dias: []Dia{{d, 20, 30, 0}, {d, 20, 30, 3}, {d, 20, 30, 7}}},
		Agenda:   []Compromisso{{"Reunião", d.Add(time.Hour), d.Add(2 * time.Hour), false}}, Mensagens: []Mensagem{{"Fulano 😀", strings.Repeat("palavra ", 60)}, {"Outra", ""}},
		Rede: Rede{1.2e7, 900, 2e11, 5e11}, Crono: vistaCrono{Alvo: 1500, Conta: 7000, Andando: true}}
	c := padrao()
	c.Tema, c.Lembretes, c.AgendaLink = temaAtual, strings.Repeat("Comprar pão\n", 30), "https://exemplo.com"
	c.Gravadas = []Gravada{{"a", 0, 5, 80}, {"b", 5, 1, 0}}
	c.RodizioPags = []int{telaMensagens}
	c.corrige()
	m := &mudo{regs: map[uint16]bool{}}
	tela := proto.Nova(m)
	tela.Tema = 6
	for r := 0; r < nRelogios; r++ {
		c.Relogio = r
		for n := range nomesTelas {
			for _, x := range []Estado{e, {CPU: -1, GPU: -1, RAM: -1, Bateria: -1}} {
				if err := envia5(tela, x, c, uint32(n+1), d); err != nil {
					t.Fatal(nomesTelas[n], err)
				}
				if p, _ := tela.Valor(proto.Pagina); p != paginaDaTela(uint32(n+1), x, c) {
					t.Error(nomesTelas[n], "ficou na página", p)
				}
				if b, _ := tela.Valor(proto.Brilho); b != c.Brilho {
					t.Error(nomesTelas[n], "ficou com brilho", b)
				}
				for _, l := range textoDaTela(uint32(n+1), x, c, d).linhas {
					if len([]rune(l.s)) > letrasLinha {
						t.Errorf("%s: linha comprida %q", nomesTelas[n], l.s)
					}
				}
			}
		}
	}
	for _, r := range []uint16{1330, 1331, 1337, 1340, 1353, 1354, 1360, 1370, 1400, 1448, 1500, 1580, 1365, 1600, 1632, 1650, 1682} {
		if !m.regs[r] {
			t.Errorf("faltou %d", r)
		}
	}
}

func TestCalendario(t *testing.T) {
	for data, quer := range map[string][4]int{ // posições do primeiro dia, do último e de hoje
		"2026-12-27": {5, 2, 32, 28}, "2026-02-01": {9, 0, 27, 0}, "2028-02-29": {9, 2, 30, 30}, "2026-08-31": {6, 6, 36, 36}, "2027-05-31": {4, 6, 36, 36},
	} {
		d, _ := time.ParseInLocation("2006-01-02", data, time.Local)
		titulo, dias, hoje := mesDoCalendario(d)
		if hoje != quer[3] || dias[hoje] != d.Day() || dias[quer[1]] != 1 || slices.Max(dias[:]) != dias[quer[2]] || quer[2] < 41 && dias[quer[2]+1] != 0 {
			t.Error(data, titulo, dias, hoje)
		}
	}
	if titulo, _, _ := mesDoCalendario(time.Date(2027, 1, 1, 0, 0, 0, 0, time.Local)); titulo != "Janeiro 2027" {
		t.Error(titulo)
	}
}

func TestPastaDados(t *testing.T) {
	base := t.TempDir()
	velha := filepath.Join(base, "PositivoMinitela")
	os.Mkdir(velha, 0o700)
	os.WriteFile(filepath.Join(velha, "config.json"), []byte("{}"), 0o600)
	for range 2 {
		if _, err := os.Stat(filepath.Join(pastaDados(base), "config.json")); err != nil {
			t.Fatal("as preferências não vieram junto")
		}
	}
}

func TestLinkNosso(t *testing.T) {
	for l, quer := range map[string]bool{
		siteCodigo + "/releases/download/v1.4.0/LigoMinitela.exe":                                  true,
		"https://github.com/VitinLigo/positivo-minitela/releases/download/v1.3.0/LigoMinitela.exe": true,
		"https://github.com/outro/ligo-minitela/releases/download/v1.4.0/LigoMinitela.exe":         false,
	} {
		if linkNosso(l) != quer {
			t.Error(l)
		}
	}
}

func TestTrocaAutomaticaContinua(t *testing.T) {
	c := padrao()
	c.Tema, c.Rodizio, c.RodizioSegs, c.RodizioPags = temaAtual, true, 10, []int{1, 2, 3, 4}
	agora := time.Now()
	for _, tela := range []uint32{1, 3, 4} {
		giro, ok := inicioDoGiro(c, tela, agora)
		seguinte := tela%4 + 1
		if !ok || paginaAtual(c, agora.Sub(giro)) != tela || paginaAtual(c, agora.Add(9*time.Second).Sub(giro)) != tela || paginaAtual(c, agora.Add(11*time.Second).Sub(giro)) != seguinte {
			t.Error("a troca não continuou da tela", tela)
		}
	}
	d := c
	d.RodizioSegs = 20
	e := c
	e.Rodizio = false
	if !trocaMudou(c, d) || !trocaMudou(e, c) || trocaMudou(c, c) {
		t.Error("não percebeu a mudança na troca")
	}
	if _, ok := inicioDoGiro(c, telaAgenda, agora); ok {
		t.Error("aceitou uma tela fora da troca")
	}
}

func TestCarga(t *testing.T) {
	for ms, quer := range map[int]uint32{0: 2, 750: 11, 1500: 20, 1900: 20, 2100: 2, 2200: 2} {
		if v := carga(11, time.Duration(ms)*time.Millisecond); v != quer {
			t.Errorf("%d ms: %d, e não %d", ms, v, quer)
		}
	}
	if carga(100, time.Second) != 20 {
		t.Error("bateria cheia")
	}
}

func TestExtenso(t *testing.T) {
	for hm, quer := range map[string]string{"17:42": "Dezessete|e quarenta|e dois", "00:00": "Meia-noite|em ponto|", "12:15": "Meio-dia|e quinze|", "21:30": "Vinte e uma|e trinta|"} {
		h, _ := time.Parse("15:04", hm)
		p := textoDaTela(telaRelogio, Estado{}, Config{}, h)
		if g := strings.Join(p.extenso[:3], "|"); g != quer {
			t.Errorf("%s: %q", hm, g)
		}
	}
}

func TestQuadroImagem(t *testing.T) {
	g := []Gravada{{"a", 0, 4, 100}, {"b", 4, 1, 0}}
	for ms, quer := range map[int]uint32{0: 0, 150: 1, 399: 3, 400: 0, 10000: 4, 15000: 4, 20100: 1} {
		if q := quadroImagem(g, 10, time.Duration(ms)*time.Millisecond); q != quer {
			t.Errorf("%d ms: %d, e não %d", ms, q, quer)
		}
	}
}

func TestImagens(t *testing.T) {
	dir := t.TempDir()
	var b bytes.Buffer
	foto := image.NewRGBA(image.Rect(0, 0, 300, 200))
	for i := range 300 * 200 {
		foto.Set(i%300, i/300, color.RGBA{uint8(i % 300 * 255 / 299), uint8(i / 300 * 255 / 199), 90, 255})
	}
	png.Encode(&b, foto)
	f, err := guardaImagem(dir, "foto.png", b.Bytes())
	if err != nil || f.GIF {
		t.Fatal(f, err)
	}
	b.Reset()
	g := &gif.GIF{}
	for i := range 30 {
		q := image.NewPaletted(image.Rect(0, 0, 64, 64), color.Palette{color.Black, color.RGBA{uint8(i * 8), 200, 40, 255}})
		for k := range q.Pix {
			q.Pix[k] = 1
		}
		g.Image, g.Delay = append(g.Image, q), append(g.Delay, 5)
	}
	gif.EncodeAll(&b, g)
	a, err := guardaImagem(dir, "x.gif", b.Bytes())
	if err != nil || !a.GIF {
		t.Fatal(a, err)
	}
	novo, gr, err := temaComImagens(temaProprio5(t), dir, []Imagem{f, a})
	if err != nil {
		t.Fatal(err)
	}
	if gr[0].N != 1 || gr[1].Inicio != 1 || gr[1].N != proto.NImagens-1 || gr[1].Ms != 1500/(proto.NImagens-1) {
		t.Errorf("%+v", gr)
	}
	base := temaProprio5(t)
	lugar, _ := proto.LugarImagens(base)
	if len(novo) != len(base) || !bytes.Equal(novo[8:lugar], base[8:lugar]) || !bytes.Equal(novo[lugar+proto.NImagens*proto.BytesImagem:], base[lugar+proto.NImagens*proto.BytesImagem:]) {
		t.Error("mudou algo além dos pixels das imagens")
	}
	if p := os.Getenv("MINITELA_ACF"); p != "" {
		os.WriteFile(p, novo, 0o600)
	}
	if _, err := guardaImagem(dir, "x", []byte("não é imagem")); err == nil {
		t.Error("aceitou um arquivo qualquer")
	}
	if _, err := leImagem(dir, "../config.json"); err == nil {
		t.Error("leu fora da pasta de imagens")
	}
}

func TestReparte(t *testing.T) {
	soma := 0
	for _, n := range reparte([]Imagem{{GIF: true}, {}, {GIF: true}, {GIF: true}}) {
		soma += n
	}
	if soma != proto.NImagens {
		t.Error(soma)
	}
}

func temaProprio5(t *testing.T) []byte {
	b, err := os.ReadFile("temas/tema-proprio.acf")
	if err != nil {
		t.Fatal(err)
	}
	return b
}
