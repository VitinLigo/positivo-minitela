package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSpotify(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	estado, trocas := 200, 0
	falso := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/token" {
			r.ParseForm()
			trocas++
			if r.Form.Get("client_id") != id || (r.Form.Get("code_verifier") == "" && r.Form.Get("refresh_token") != "R1") {
				w.WriteHeader(400)
				io.WriteString(w, `{"error":"invalid_grant"}`)
				return
			}
			io.WriteString(w, `{"access_token":"A","refresh_token":"R1","expires_in":3600}`)
			return
		}
		if r.Header.Get("Authorization") != "Bearer A" {
			t.Error("sem autorização")
		}
		if estado != 200 {
			w.Header().Set("Retry-After", "77")
			w.WriteHeader(estado)
			return
		}
		io.WriteString(w, `{"currently_playing":null,"queue":[{"name":"Um","artists":[{"name":"A"},{"name":"B"}]},{"name":"Dois","show":{"name":"Podcast"}},{"name":"Três"},{"name":"Quatro"},{"name":"Cinco"}]}`)
	}))
	defer falso.Close()
	igual := func(b []byte) ([]byte, error) { return b, nil }
	arq := filepath.Join(t.TempDir(), "spotify.json")
	s := novoSpotify(arq, igual, igual)
	s.contas, s.dados = falso.URL, falso.URL
	if _, err := s.Conecta("errado"); err == nil {
		t.Error("aceitou Client ID errado")
	}
	u, err := s.Conecta(" " + strings.ToUpper(id) + " ")
	if err != nil {
		t.Skip(err)
	}
	p, _ := url.Parse(u)
	volta := func(q string) int {
		r, err := http.Get(voltaSpotify + q)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	if volta("?code=x&state=outro") != 404 || s.Ligado() {
		t.Error("aceitou resposta de outra pessoa")
	}
	if volta("?code=x&state="+url.QueryEscape(p.Query().Get("state"))) != 200 || !s.Ligado() {
		t.Fatal("não conectou", s.Vista())
	}
	if _, err := s.atualiza(); err != nil {
		t.Fatal(err)
	}
	if f := s.Fila("Tocando"); len(f) != 4 || f[0] != (Faixa{"Um", "A, B"}) || f[1].Artista != "Podcast" {
		t.Error(f)
	}
	if f := s.Fila("Um"); len(f) != 3 || f[0].Nome != "Dois" {
		t.Error("a música que já toca continua na fila", f)
	}
	estado = 429
	if d, err := s.atualiza(); err == nil || d != 77*time.Second {
		t.Error(d, err)
	}
	// Ao abrir de novo, a autorização guardada basta.
	estado = 200
	s2 := novoSpotify(arq, igual, igual)
	s2.contas, s2.dados = falso.URL, falso.URL
	if _, err := s2.atualiza(); err != nil || trocas != 2 {
		t.Error(err, trocas)
	}
	s2.renova, s2.acesso = "vencida", ""
	if s2.atualiza(); s2.Ligado() || s2.Vista().Aviso == "" {
		t.Error("não avisou que a autorização venceu")
	}
}
