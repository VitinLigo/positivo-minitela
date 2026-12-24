package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func painelTeste(c *Config) *painelWeb {
	px := lisa(230, 90, 30)
	for i := range px[:1500] {
		px[i] = byte([]int{120, 30, 90}[i%3])
	}
	d := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	pag := uint32(1)
	fila := []Faixa{{"Próxima música", "Primeiro nome"}, {"Outra canção da fila", "Segundo nome"}, {"Curta", "Terceiro nome"}}
	p, nova := &painelWeb{chave: "segredo"}, "1.1.0"
	p.vista = func() Vista {
		v := Vista{Pagina: pag, Situacao: "Conectado à minitela", Conectado: true, Fabrica: true}
		v.preenche(Estado{CPU: 23, GPU: 47, RAM: 65, Bateria: 82, TempCPU: 52, TempGPU: 47,
			Musica: Musica{Titulo: "Nome da música em duas linhas", Artista: "Nome do artista", Tocando: true, Pos: 80, Dur: 200, Capa: px, Fonte: "Spotify.exe"}, Fila: fila,
			Previsao: &Previsao{Cidade: "São Paulo", Agora: 26, Icone: 1, Dias: []Dia{{d, 25, 37, 1}, {d.AddDate(0, 0, 1), 25, 38, 0}, {d.AddDate(0, 0, 2), 22, 29, 3}}}}, *c)
		s := &espectro{}
		s.Barras(time.Now())
		v.Barras = s.Alturas()
		v.Spotify, v.Versao = vistaSpotify{Volta: voltaSpotify}, vistaVersao{Atual: versao, Nova: nova}
		return v
	}
	p.muda = c.aplica
	p.acao = func(a, _ string) error {
		if a == "fila" {
			fila = nil
		}
		if a == "depois" {
			nova = ""
		}
		pag = proxima(c.RodizioPags, pag, map[string]int{"vai": 1, "volta": -1}[a])
		return nil
	}
	return p
}

func TestPainelWeb(t *testing.T) {
	c := padrao()
	c.Tema = temaAtual
	h := painelTeste(&c).rotas("127.0.0.1:1")
	pede := func(metodo, rota, corpo, chave, host string) (int, string) {
		r := httptest.NewRequest(metodo, rota, strings.NewReader(corpo))
		r.Host = host
		r.Header.Set("X-Chave", chave)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		b, _ := io.ReadAll(w.Body)
		return w.Code, string(b)
	}
	const eu = "127.0.0.1:1"
	if n, b := pede("GET", "/ui/api/estado", "", "segredo", eu); n != 200 || !strings.Contains(b, `"linhas":["Nome da música em","duas linhas"`) {
		t.Error(n, b)
	}
	for _, x := range [][2]string{{"", eu}, {"errada", eu}, {"segredo", "site.example"}} {
		if n, _ := pede("POST", "/ui/api/config", `{"brilho":10}`, x[0], x[1]); n != http.StatusForbidden {
			t.Errorf("%v: %d", x, n)
		}
	}
	if n, b := pede("POST", "/ui/api/config", `{"brilho":900,"brilho_da_capa":1,"tema":"fabrica","gravar_tema":"fabrica","paginas_do_rodizio":[3,9]}`, "segredo", eu); n != 200 {
		t.Error(n, b)
	}
	if c.Brilho != 100 || c.BrilhoCapa != 30 || c.Tema != temaAtual || c.GravarTema != "" || len(c.RodizioPags) != 1 {
		t.Errorf("%+v", c)
	}
	if n, _ := pede("POST", "/ui/api/config", `{`, "segredo", eu); n != 400 {
		t.Error(n)
	}
	if n, _ := pede("GET", "/ui/", "", "", eu); n != 200 {
		t.Error(n)
	}
}

func TestTemperaturaTexto(t *testing.T) {
	if temperatura(-1) != " " || temperatura(52) != "52°" {
		t.Error("temperatura")
	}
}

// Para ver a janela com dados de exemplo: MINITELA_DEMO=1 go test -run Demo -timeout 0
func TestDemo(t *testing.T) {
	if os.Getenv("MINITELA_DEMO") == "" {
		t.Skip()
	}
	c := padrao()
	c.Tema, c.Pagina, c.RodizioPags = temaAtual, 1, []int{1, 2, 3, 4}
	p := painelTeste(&c)
	http.ListenAndServe("127.0.0.1:8099", p.rotas("127.0.0.1:8099"))
}
