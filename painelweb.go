package main

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"minitela/proto"
)

//go:embed ui
var arquivosUI embed.FS

// Vista é tudo o que a janela de configuração mostra.
type Vista struct {
	Config    Config       `json:"config"`
	Paginas   []string     `json:"paginas"`
	Pagina    uint32       `json:"pagina"`
	Tema      string       `json:"tema"`
	Atual     bool         `json:"atual"`
	Fabrica   bool         `json:"fabrica"`
	Situacao  string       `json:"situacao"`
	Conectado bool         `json:"conectado"`
	Pausado   bool         `json:"pausado"`
	Gravando  bool         `json:"gravando"`
	Inicio    bool         `json:"inicio"`
	Estado    vistaPC      `json:"estado"`
	Musica    vistaMusic   `json:"musica"`
	Previsao  *Previsao    `json:"previsao"`
	Spotify   vistaSpotify `json:"spotify"`
	Versao    vistaVersao  `json:"versao"`

	Linhas [3]string              `json:"linhas"`
	Malha  []string               `json:"malha"`
	Nome   [3]string              `json:"nome"`
	Autor  string                 `json:"autor"`
	Fila   []string               `json:"fila"` // vazia quando não há lista
	Cor    string                 `json:"cor"`
	Barras [proto.NBarras]float64 `json:"barras"`
}

type vistaPC struct{ CPU, GPU, RAM, Bateria, TempCPU, TempGPU int }

type vistaMusic struct {
	Tocando bool `json:"p"`
	Pos     int  `json:"s"`
	Dur     int  `json:"d"`
}

// preenche calcula as partes que dependem só do estado e da configuração.
func (v *Vista) preenche(e Estado, c Config) {
	v.Config, v.Tema, v.Atual = c, c.Tema, c.Tema == temaAtual
	v.Paginas = nomesPaginas(c.Tema)
	v.Estado = vistaPC{e.CPU, e.GPU, e.RAM, e.Bateria, e.TempCPU, e.TempGPU}
	if c.Clima {
		v.Previsao = e.Previsao
	}
	m := e.Musica
	if m.Titulo == "" {
		m = Musica{Titulo: "Nada tocando"}
	}
	v.Musica = vistaMusic{m.Tocando, m.Pos, m.Dur}
	v.Linhas[0], v.Linhas[1] = quebra(proto.Limpa(m.Titulo, 200), 19)
	v.Linhas[2] = corta(proto.Limpa(m.Artista, 200), 29)
	malha, tom := coresMusica(m, c)
	cor := TomRGB(tom)
	for _, n := range malha {
		k := corCapa(versaoTema(c.Tema), n)
		v.Malha = append(v.Malha, fmt.Sprintf("#%02x%02x%02x", int(k[0]), int(k[1]), int(k[2])))
	}
	v.Nome, v.Autor = linhasNome(m.Titulo), corta(proto.Limpa(m.Artista, 200), 14)
	if len(e.Fila) > 0 {
		f := linhasFila(e.Fila)
		v.Fila = f[:]
	}
	v.Cor = fmt.Sprintf("#%02x%02x%02x", cor.R, cor.G, cor.B)
}

type painelWeb struct {
	url   string
	chave string
	vista func() Vista
	muda  func([]byte) error
	acao  func(acao, valor string) error
}

// abre atende só neste computador, e só quem tem a chave sorteada a cada execução.
func (p *painelWeb) abre() error {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return err
	}
	p.chave = hex.EncodeToString(b)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	p.url = fmt.Sprintf("http://%s/ui/?k=%s", l.Addr(), p.chave)
	s := &http.Server{Handler: p.rotas(l.Addr().String()), ReadHeaderTimeout: 5 * time.Second}
	go s.Serve(l)
	return nil
}

func (p *painelWeb) rotas(host string) http.Handler {
	m := http.NewServeMux()
	m.Handle("GET /ui/", http.FileServerFS(arquivosUI))
	responde := func(w http.ResponseWriter, err error) {
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(p.vista())
	}
	api := func(f func(*http.Request) error) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Chave")), []byte(p.chave)) != 1 {
				http.Error(w, "sem permissão", http.StatusForbidden)
				return
			}
			responde(w, f(r))
		}
	}
	m.Handle("GET /ui/api/estado", api(func(*http.Request) error { return nil }))
	m.Handle("POST /ui/api/config", api(func(r *http.Request) error {
		b, err := io.ReadAll(io.LimitReader(r.Body, 8<<10))
		if err != nil {
			return err
		}
		return p.muda(b)
	}))
	m.Handle("POST /ui/api/acao", api(func(r *http.Request) error {
		var a struct{ Acao, Valor string }
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&a); err != nil {
			return err
		}
		return p.acao(a.Acao, a.Valor)
	}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host { // impede que um site aponte um nome para este endereço
			http.Error(w, "endereço recusado", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; frame-ancestors 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		m.ServeHTTP(w, r)
	})
}

// aplica muda só as preferências que a janela oferece.
func (c *Config) aplica(b []byte) error {
	var n struct {
		Cidade      *string `json:"cidade"`
		Brilho      *uint32 `json:"brilho"`
		Rodizio     *bool   `json:"rodizio"`
		RodizioPags []int   `json:"paginas_do_rodizio"`
		RodizioSegs *int    `json:"segundos_por_pagina"`
		CapaFundo   *bool   `json:"capa_no_fundo"`
		Desfoque    *int    `json:"desfoque_da_capa"`
		BrilhoCapa  *int    `json:"brilho_da_capa"`
		Clima       *bool   `json:"clima"`
	}
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	poe(&c.Cidade, n.Cidade)
	poe(&c.Brilho, n.Brilho)
	poe(&c.Rodizio, n.Rodizio)
	poe(&c.RodizioSegs, n.RodizioSegs)
	poe(&c.CapaFundo, n.CapaFundo)
	poe(&c.Desfoque, n.Desfoque)
	poe(&c.BrilhoCapa, n.BrilhoCapa)
	poe(&c.Clima, n.Clima)
	if len(n.RodizioPags) > 0 {
		c.RodizioPags = n.RodizioPags
	}
	c.corrige()
	return nil
}

func poe[T any](d, s *T) {
	if s != nil {
		*d = *s
	}
}

const (
	temaAtual     = "proprio4"
	pagMusica     = 2
	pagMusicaFila = 5 // a mesma, com as próximas ao lado; o app escolhe sozinho
)

func nomesPaginas(tema string) []string {
	switch tema {
	case temaAtual:
		return []string{"Sistema", "Música", "Relógio", "Clima"}
	case "fabrica":
		return []string{"Mensagem", "Painel (CPU, GPU e música)", "Monitor", "Clima", "Imagem 1", "Imagem 2", "Imagem 3"}
	}
	return []string{"Sistema", "Música", "Relógio", "Clima", "Imagem 1", "Imagem 2", "Imagem 3"}
}
