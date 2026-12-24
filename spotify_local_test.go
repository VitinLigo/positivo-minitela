package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// msg monta um protobuf só com campos de texto: número, valor, número, valor...
func msg(p ...any) (b []byte) {
	for i := 0; i < len(p); i += 2 {
		b = binary.AppendUvarint(b, uint64(p[i].(int))<<3|2)
		var v []byte
		switch x := p[i+1].(type) {
		case string:
			v = []byte(x)
		case []byte:
			v = x
		}
		b = append(binary.AppendUvarint(b, uint64(len(v))), v...)
	}
	return
}

func uri(tipo string, n int) string { return fmt.Sprintf("spotify:%s:%022d", tipo, n) }

func TestFilaLocal(t *testing.T) {
	falso := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var e string
		switch r.URL.Path {
		case fmt.Sprintf("/playlist/%022d", 1):
			var l []string
			for i := 1; i <= 5; i++ {
				l = append(l, fmt.Sprintf(`{"uri":%q,"title":"Faixa %d","subtitle":"Artista %d"}`, uri("track", i), i, i))
			}
			e = `{"trackList":[` + strings.Join(l, ",") + `]}`
		case fmt.Sprintf("/track/%022d", 77):
			e = `{"name":"Escolhida","artists":[{"name":"A"},{"name":"B"}]}`
		default:
			io.WriteString(w, `<script id="__NEXT_DATA__" type="application/json">{"props":{"pageProps":{"status":404}}}</script>`)
			return
		}
		io.WriteString(w, `<html><script id="__NEXT_DATA__" type="application/json">{"props":{"pageProps":{"state":{"data":{"entity":`+e+`}}}}}</script>`)
	}))
	defer falso.Close()

	base := t.TempDir()
	conta := filepath.Join(base, "Spotify", "Users", "alguem-user")
	os.MkdirAll(conta, 0o700)
	grava := func(nome string, b []byte) { os.WriteFile(filepath.Join(conta, nome), b, 0o600) }
	pedido := func(contexto, faixa, origem, semente string) {
		m := msg(1, contexto, 4, msg(1, msg(1, "aa", 2, faixa, 4, origem)))
		if semente != "" {
			m = append(m, msg(8, msg(1, msg(4, semente)))...)
		}
		grava(arqPedido, msg(1, m))
	}
	f := novaFilaLocal(base)
	f.site = falso.URL + "/"
	confere := func(caso, titulo, quer string, erro error) {
		t.Helper()
		p, _ := f.pasta()
		fila, err := f.Proximas(p, titulo)
		var n []string
		for _, x := range fila {
			n = append(n, x.Nome)
		}
		if g := strings.Join(n, "|"); g != quer || !errors.Is(err, erro) {
			t.Errorf("%s: %q, %v", caso, g, err)
		}
	}
	confere("sem arquivo", "Faixa 1", "", errSemArq)
	lista := uri("playlist", 1)
	pedido(lista, uri("track", 2), "context", "")
	confere("em ordem", "faixa 2", "Faixa 3|Faixa 4|Faixa 5", nil)
	confere("outra música", "Outra", "", errOutra)
	pedido(lista, uri("track", 4), "context", "")
	confere("perto do fim", "Faixa 4", "Faixa 5", nil)
	grava("list_player_playback_settings", []byte{5 << 3, 1})
	confere("repetindo", "Faixa 4", "Faixa 5|Faixa 1|Faixa 2", nil)
	grava("list_player_queue_operations", msg(1, msg(2, uri("track", 77)), 3, msg(1, lista)))
	confere("com fila", "Faixa 4", "Escolhida|Faixa 5|Faixa 1", nil)
	pedido(lista, uri("track", 4), "context", "stable:1234")
	confere("aleatório", "Faixa 4", "Escolhida", errAleatorio)
	pedido(lista, uri("track", 77), "queue", "")
	grava("list_player_play_history", msg(1, msg(1, uri("track", 77), 2, lista, 3, "q0"), 1, msg(1, uri("track", 2), 2, lista, 3, "bb")))
	confere("tocando da fila", "Escolhida", "Faixa 3|Faixa 4|Faixa 5", nil)
	grava("list_player_queue_operations", nil)
	pedido(uri("playlist", 9), uri("track", 77), "context", "")
	confere("lista privada", "Escolhida", "", errSemLista)
	grava(arqPedido, []byte("lixo qualquer"))
	confere("formato novo", "Escolhida", "", errFormato)
}
