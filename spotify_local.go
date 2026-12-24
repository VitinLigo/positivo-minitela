package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// O Spotify para Windows salva, na pasta da pessoa, o que está tocando e o que
// ela pôs na fila. A ordem da playlist ou do álbum vem da página pública que o
// Spotify oferece para incorporar em sites. Assim ninguém precisa de cadastro.
//
// Nada disso é documentado pelo Spotify. Qualquer coisa inesperada vira "sem
// fila", nunca uma lista errada. No modo aleatório a ordem não é salva.

type tocaAgora struct {
	contexto, faixa, origem string
	aleatorio, repete       bool
}

var (
	errAleatorio = errors.New("com o modo aleatório ligado, o Spotify não informa a ordem")
	errSemLista  = errors.New("esta lista não é pública ou o Spotify escolhe as músicas na hora")
	errOutra     = errors.New("esperando o Spotify salvar a música atual")
	errSemArq    = errors.New("o Spotify deste computador ainda não salvou o que está tocando")
	errFormato   = errors.New("esta versão do Spotify guarda a fila de um jeito desconhecido")
)

// campos devolve todos os valores de um campo de texto ou mensagem de um protobuf.
func campos(b []byte, num uint64) (achou [][]byte) {
	anda(b, func(n uint64, v []byte, _ uint64) {
		if n == num && v != nil {
			achou = append(achou, v)
		}
	})
	return
}

func anda(b []byte, f func(num uint64, texto []byte, numero uint64)) {
	for len(b) > 0 {
		chave, n := binary.Uvarint(b)
		if n <= 0 {
			return
		}
		b = b[n:]
		pula := 0
		switch chave & 7 {
		case 0:
			v, n := binary.Uvarint(b)
			if n <= 0 {
				return
			}
			f(chave>>3, nil, v)
			pula = n
		case 1:
			pula = 8
		case 5:
			pula = 4
		case 2:
			t, n := binary.Uvarint(b)
			if n <= 0 || t > uint64(len(b)-n) {
				return
			}
			pula = n + int(t)
			f(chave>>3, b[n:pula:pula], 0)
		default:
			return
		}
		if pula > len(b) {
			return
		}
		b = b[pula:]
	}
}

// texto segue um caminho de campos e devolve o primeiro valor.
func texto(b []byte, caminho ...uint64) string {
	for _, n := range caminho {
		c := campos(b, n)
		if len(c) == 0 {
			return ""
		}
		b = c[0]
	}
	return string(b)
}

func lePedido(b []byte) (tocaAgora, bool) {
	t := tocaAgora{contexto: texto(b, 1, 1), faixa: texto(b, 1, 4, 1, 2), origem: texto(b, 1, 4, 1, 4),
		aleatorio: strings.HasPrefix(texto(b, 1, 8, 1, 4), "stable:")}
	return t, strings.HasPrefix(t.contexto, "spotify:") && strings.HasPrefix(t.faixa, "spotify:")
}

// leManuais lista as faixas que a pessoa pôs na fila, menos a que já toca.
func leManuais(b []byte, t tocaAgora) (uris []string) {
	for _, x := range campos(b, 1) {
		if u := texto(x, 2); u != "" {
			uris = append(uris, u)
		}
	}
	if t.origem == "queue" && len(uris) > 0 && uris[0] == t.faixa {
		uris = uris[1:]
	}
	return
}

// ultimaDoContexto acha onde a playlist parou enquanto toca algo da fila.
func ultimaDoContexto(b []byte, contexto string) string {
	for _, x := range campos(b, 1) {
		if texto(x, 2) == contexto && !strings.HasPrefix(texto(x, 3), "q") {
			return texto(x, 1)
		}
	}
	return ""
}

type item struct {
	URI, Nome, Artista string
}

type filaLocal struct {
	pastas []string
	site   string
	listas map[string]listaPublica
	faixas map[string]item
}

type listaPublica struct {
	itens  []item
	quando time.Time
}

func novaFilaLocal(local string) *filaLocal {
	f := &filaLocal{site: "https://open.spotify.com/embed/", listas: map[string]listaPublica{}, faixas: map[string]item{}}
	for _, p := range []string{"Spotify", `Packages\SpotifyAB.SpotifyMusic_zpdnekdrzrea0\LocalState\Spotify`} {
		p = filepath.Join(local, filepath.FromSlash(strings.ReplaceAll(p, `\`, "/")))
		f.pastas = append(f.pastas, filepath.Join(p, "Users"), filepath.Join(p, "PersistentCache", "Users"))
	}
	return f
}

const arqPedido = "list_player_play_request"

// pasta devolve a conta usada por último e uma marca que muda quando ela salva algo.
func (f *filaLocal) pasta() (melhor, marca string) {
	var quando time.Time
	for _, p := range f.pastas {
		contas, _ := os.ReadDir(p)
		for _, c := range contas {
			d := filepath.Join(p, c.Name())
			if i, err := os.Stat(filepath.Join(d, arqPedido)); err == nil && i.ModTime().After(quando) {
				melhor, quando = d, i.ModTime()
			}
		}
	}
	if melhor != "" {
		marca = quando.String()
		if i, err := os.Stat(filepath.Join(melhor, "list_player_queue_operations")); err == nil {
			marca += i.ModTime().String()
		}
	}
	return
}

func leArq(pasta, nome string) []byte {
	a, err := os.Open(filepath.Join(pasta, nome))
	if err != nil {
		return nil
	}
	defer a.Close()
	b, _ := io.ReadAll(io.LimitReader(a, 4<<20))
	return b
}

// Proximas devolve as próximas músicas, desde que o Spotify esteja mesmo em "titulo".
func (f *filaLocal) Proximas(pasta, titulo string) ([]Faixa, error) {
	if pasta == "" {
		return nil, errSemArq
	}
	t, ok := lePedido(leArq(pasta, arqPedido))
	if !ok {
		return nil, errFormato
	}
	t.repete = false
	anda(leArq(pasta, "list_player_playback_settings"), func(n uint64, b []byte, v uint64) {
		if n == 5 && b == nil {
			t.repete = v == 1
		}
	})
	lista, erroLista := f.lista(t.contexto, t.faixa)
	acha := func(uri string) (item, error) {
		if i := slices.IndexFunc(lista, func(x item) bool { return x.URI == uri }); i >= 0 {
			return lista[i], nil
		}
		return f.faixa(uri)
	}
	atual, err := acha(t.faixa)
	if err != nil {
		return nil, err
	}
	if !mesmoNome(atual.Nome, titulo) {
		return nil, errOutra
	}
	var fila []Faixa
	for _, u := range leManuais(leArq(pasta, "list_player_queue_operations"), t) {
		if len(fila) == NFila {
			return fila, nil
		}
		x, err := acha(u)
		if err != nil {
			return fila, err
		}
		fila = append(fila, Faixa{x.Nome, x.Artista})
	}
	if len(fila) == NFila {
		return fila, nil
	}
	switch {
	case t.aleatorio:
		return fila, errAleatorio
	case t.origem == "autoplay":
		return fila, errSemLista
	case erroLista != nil:
		return fila, erroLista
	}
	ponto := t.faixa
	if t.origem == "queue" {
		ponto = ultimaDoContexto(leArq(pasta, "list_player_play_history"), t.contexto)
	}
	i := slices.IndexFunc(lista, func(x item) bool { return x.URI == ponto })
	if i < 0 {
		return fila, errSemLista
	}
	resto := slices.Clone(lista[i+1:])
	if t.repete && len(lista) < 100 { // a página pública para na faixa 100
		resto = append(resto, lista[:i+1]...)
	}
	for _, x := range resto[:min(len(resto), NFila-len(fila))] {
		fila = append(fila, Faixa{x.Nome, x.Artista})
	}
	return fila, nil
}

func mesmoNome(a, b string) bool {
	return strings.EqualFold(strings.Join(strings.Fields(a), " "), strings.Join(strings.Fields(b), " "))
}

var reURI = regexp.MustCompile(`^spotify:(playlist|album|track):([0-9A-Za-z]{22})$`)

func (f *filaLocal) lista(contexto, faixa string) ([]item, error) {
	m := reURI.FindStringSubmatch(contexto)
	if m == nil || m[1] == "track" {
		return nil, errSemLista
	}
	l, tem := f.listas[contexto]
	idade := time.Since(l.quando)
	falta := !slices.ContainsFunc(l.itens, func(x item) bool { return x.URI == faixa })
	if !tem || idade > 30*time.Minute || falta && idade > time.Minute {
		e, err := f.busca(m[1], m[2])
		if err != nil {
			return nil, err
		}
		l = listaPublica{quando: time.Now()}
		for _, x := range e.TrackList {
			l.itens = append(l.itens, item{x.URI, x.Title, x.Subtitle})
		}
		if len(f.listas) > 20 {
			clear(f.listas)
		}
		f.listas[contexto] = l
	}
	if len(l.itens) == 0 {
		return nil, errSemLista
	}
	return l.itens, nil
}

func (f *filaLocal) faixa(uri string) (item, error) {
	if x, ok := f.faixas[uri]; ok {
		return x, nil
	}
	m := reURI.FindStringSubmatch(uri)
	if m == nil || m[1] != "track" {
		return item{}, errSemLista
	}
	e, err := f.busca(m[1], m[2])
	if err != nil {
		return item{}, err
	}
	x := item{uri, e.Title, e.Subtitle}
	if x.Nome == "" {
		x.Nome = e.Name
	}
	if len(e.Artists) > 0 {
		var a []string
		for _, y := range e.Artists {
			a = append(a, y.Name)
		}
		x.Artista = strings.Join(a, ", ")
	}
	if x.Nome == "" {
		return x, errFormato
	}
	if len(f.faixas) > 200 {
		clear(f.faixas)
	}
	f.faixas[uri] = x
	return x, nil
}

type paginaSpotify struct {
	Name, Title, Subtitle string
	Artists               []struct{ Name string }
	TrackList             []struct{ URI, Title, Subtitle string }
}

var reDados = regexp.MustCompile(`(?s)<script id="__NEXT_DATA__"[^>]*>(.*?)</script>`)

func (f *filaLocal) busca(tipo, id string) (paginaSpotify, error) {
	var p struct {
		Props struct {
			PageProps struct {
				Status int
				State  struct {
					Data struct{ Entity paginaSpotify }
				}
			}
		}
	}
	q, _ := http.NewRequest("GET", f.site+tipo+"/"+id, nil)
	q.Header.Set("User-Agent", "Mozilla/5.0")
	r, err := web.Do(q)
	if err != nil {
		return paginaSpotify{}, errors.New("sem resposta do Spotify")
	}
	defer r.Body.Close()
	if r.StatusCode == 404 {
		return paginaSpotify{}, errSemLista
	}
	if r.StatusCode != 200 {
		return paginaSpotify{}, fmt.Errorf("o Spotify respondeu %d", r.StatusCode)
	}
	b, _ := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	d := reDados.FindSubmatch(b)
	if d == nil || json.Unmarshal(d[1], &p) != nil {
		return paginaSpotify{}, errFormato
	}
	if s := p.Props.PageProps.Status; s != 0 && s != 200 {
		return paginaSpotify{}, errSemLista
	}
	return p.Props.PageProps.State.Data.Entity, nil
}
