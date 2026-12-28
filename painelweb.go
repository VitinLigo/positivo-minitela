package main

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"time"

	"minitela/proto"
)

//go:embed ui
var arquivosUI embed.FS

// Vista é tudo o que a janela de configuração mostra.
type Vista struct {
	Config      Config       `json:"config"`
	Paginas     []string     `json:"paginas"`
	Pagina      uint32       `json:"pagina"`
	Tema        string       `json:"tema"`
	Atual       bool         `json:"atual"`
	Fabrica     bool         `json:"fabrica"`
	Situacao    string       `json:"situacao"`
	Conectado   bool         `json:"conectado"`
	Pausado     bool         `json:"pausado"`
	Gravando    bool         `json:"gravando"`
	Inicio      bool         `json:"inicio"`
	Estado      vistaPC      `json:"estado"`
	Musica      vistaMusic   `json:"musica"`
	Previsao    *Previsao    `json:"previsao"`
	Spotify     vistaSpotify `json:"spotify"`
	Versao      vistaVersao  `json:"versao"`
	Crono       vistaCrono   `json:"crono"`
	Quadro      *vistaTexto  `json:"quadro"` // conteúdo da tela de texto, para a prévia
	Relogio     int          `json:"relogio"`
	Carregando  bool         `json:"carregando"`
	Aviso       uint32       `json:"aviso"`
	ImagemAgora string       `json:"imagem_agora"`
	Pendentes   bool         `json:"pendentes"` // há imagens que ainda não foram gravadas
	AgendaOK    string       `json:"agenda_ok"`
	MensagemOK  string       `json:"mensagem_ok"`

	Linhas [3]string              `json:"linhas"`
	Malha  []string               `json:"malha"`
	Nome   [3]string              `json:"nome"`
	Autor  string                 `json:"autor"`
	Fila   []string               `json:"fila"` // vazia quando não há lista
	Cor    string                 `json:"cor"`
	Barras [proto.NBarras]float64 `json:"barras"`
}

type vistaTexto struct {
	Cabeca  uint32       `json:"cabeca"`
	Linhas  []vistaLinha `json:"linhas"`
	Extenso [4]string    `json:"extenso"`
}

type vistaLinha struct {
	Texto string `json:"t"`
	Apoio bool   `json:"a"`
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
	v.Crono, v.Relogio, v.Aviso, v.Carregando = e.Crono, c.Relogio, avisoDe(e, c), e.Carregando
	v.Pendentes = imagensPendentes(c)
}

// preencheTela completa a prévia com o que está na tela agora.
func (v *Vista) preencheTela(e Estado, c Config, agora time.Time) {
	if versaoTema(c.Tema) < 5 {
		return
	}
	switch paginaDaTela(v.Pagina, e, c) {
	case pgTexto:
		p := textoDaTela(v.Pagina, e, c, agora)
		q := &vistaTexto{Cabeca: p.cabeca, Extenso: p.extenso}
		for _, l := range p.linhas {
			q.Linhas = append(q.Linhas, vistaLinha{l.s, l.apoio})
		}
		v.Quadro = q
	case pgImagens:
		n := int(quadroImagem(c.Gravadas, c.SegsImagem, e.Aberto))
		for _, g := range c.Gravadas {
			if n >= g.Inicio && n < g.Inicio+g.N {
				v.ImagemAgora = g.ID
			}
		}
	}
}

func imagensPendentes(c Config) bool {
	return !slices.EqualFunc(c.Imagens, c.Gravadas, func(i Imagem, g Gravada) bool { return i.ID == g.ID })
}

type painelWeb struct {
	url   string
	chave string
	vista func() Vista
	muda  func([]byte) error
	acao  func(acao, valor string) error
	poe   func(nome string, b []byte) error // imagem nova
	pega  func(id string) ([]byte, error)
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
	m.Handle("POST /ui/api/imagem", api(func(r *http.Request) error {
		b, err := io.ReadAll(io.LimitReader(r.Body, maxArquivo+1))
		if err != nil {
			return err
		}
		if len(b) > maxArquivo {
			return errors.New("Este arquivo passa de 25 MB.")
		}
		return p.poe(r.URL.Query().Get("nome"), b)
	}))
	m.HandleFunc("GET /ui/api/imagem/{id}", func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Chave")), []byte(p.chave)) != 1 {
			http.Error(w, "sem permissão", http.StatusForbidden)
			return
		}
		b, err := p.pega(r.PathValue("id"))
		if err != nil {
			http.Error(w, "imagem não encontrada", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write(b)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host { // impede que um site aponte um nome para este endereço
			http.Error(w, "endereço recusado", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' blob:; style-src 'unsafe-inline'; script-src 'unsafe-inline'; frame-ancestors 'none'")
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
		Relogio     *int    `json:"modelo_do_relogio"`
		Lembretes   *string `json:"lembretes"`
		AgendaLink  *string `json:"agenda"`
		SegsImagem  *int    `json:"segundos_por_imagem"`
		Animacoes   *bool   `json:"animacoes"`
		Avisos      *bool   `json:"avisos"`
		Guia        *bool   `json:"guia_visto"`
		ApagaFora   *bool   `json:"apagar_ao_sair"`
		SemUso      *int    `json:"minutos_sem_uso"`
	}
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	if n.AgendaLink != nil && *n.AgendaLink != "" {
		l, err := linkAgenda(*n.AgendaLink)
		if err != nil {
			return err
		}
		n.AgendaLink = &l
	}
	poe(&c.AgendaLink, n.AgendaLink)
	poe(&c.Relogio, n.Relogio)
	poe(&c.Lembretes, n.Lembretes)
	poe(&c.SegsImagem, n.SegsImagem)
	poe(&c.Animacoes, n.Animacoes)
	poe(&c.Avisos, n.Avisos)
	poe(&c.Guia, n.Guia)
	poe(&c.ApagaFora, n.ApagaFora)
	poe(&c.MinutosSemUso, n.SemUso)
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
	temaAtual     = "proprio6"
	pagMusica     = 2
	pagMusicaFila = 5 // a mesma, com as próximas ao lado; o app escolhe sozinho
)

func nomesPaginas(tema string) []string {
	switch tema {
	case temaAtual:
		return nomesTelas
	case "proprio5":
		return nomesTelas[:telaCalendario-1]
	case "proprio4":
		return nomesTelas[:4]
	case "fabrica":
		return []string{"Mensagem", "Painel (CPU, GPU e música)", "Monitor", "Clima", "Imagem 1", "Imagem 2", "Imagem 3"}
	}
	return []string{"Sistema", "Música", "Relógio", "Clima", "Imagem 1", "Imagem 2", "Imagem 3"}
}
