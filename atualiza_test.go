package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMaisNova(t *testing.T) {
	for _, c := range []struct {
		a, b string
		quer bool
	}{{"v1.0.1", "1.0.0", true}, {"1.10.0", "1.9.9", true}, {"v1.0.0", "1.0.0", false}, {"0.9.9", "1.0.0", false}, {"beta", "1.0.0", false}, {"2.0", "1.0.0", false}} {
		if maisNova(c.a, c.b) != c.quer {
			t.Error(c)
		}
	}
}

func TestAtualizador(t *testing.T) {
	prog := []byte("MZ programa")
	h := sha256.Sum256(prog)
	soma, link := hex.EncodeToString(h[:]), "https://github.com/"+repositorio+"/releases/download/v9.0.0/"+arqPrograma
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/exe" {
			w.Write(prog)
			return
		}
		fmt.Fprintf(w, `{"tag_name":"v9.0.0","assets":[{"name":%q,"digest":"sha256:%s","browser_download_url":%q}]}`, arqPrograma, soma, link)
	}))
	defer s.Close()
	u := &atualizador{site: s.URL}
	if err := u.procura(); err != nil || u.Vista("").Nova != "9.0.0" || u.Vista("9.0.0").Nova != "" {
		t.Fatal(err, u.Vista(""))
	}
	u.link = s.URL + "/exe"
	if b, err := u.baixa(); err != nil || string(b) != string(prog) {
		t.Error(err)
	}
	u.soma = "00"
	if _, err := u.baixa(); err == nil {
		t.Error("aceitou um arquivo trocado")
	}
	link = "https://exemplo.com/" + arqPrograma
	if u.procura(); u.Vista("").Nova != "" {
		t.Error("aceitou um endereço de fora do repositório")
	}
}
