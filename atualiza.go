package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	versao      = "1.3.0"
	arqPrograma = "LigoMinitela.exe"
	// O número do repositório continua o mesmo quando o nome dele muda.
	siteVersao = "https://api.github.com/repositories/1510672296/releases/latest"
	siteCodigo = "https://github.com/VitinLigo/ligo-minitela"
	siteAntigo = "https://github.com/VitinLigo/positivo-minitela"
)

// atualizador procura versões novas nas publicações do GitHub. Só baixa e troca
// o programa quando a pessoa pede.
type atualizador struct {
	site string

	mu               sync.Mutex
	nova, link, soma string
	situacao         string
	baixando         bool
}

type vistaVersao struct {
	Atual    string `json:"atual"`
	Nova     string `json:"nova"` // vazia quando não há aviso a mostrar
	Situacao string `json:"situacao"`
	Baixando bool   `json:"baixando"`
}

func (u *atualizador) Vista(adiada string) vistaVersao {
	u.mu.Lock()
	defer u.mu.Unlock()
	v := vistaVersao{versao, u.nova, u.situacao, u.baixando}
	if v.Nova == adiada {
		v.Nova = ""
	}
	return v
}

func (u *atualizador) diz(s string) {
	u.mu.Lock()
	u.situacao = s
	u.mu.Unlock()
}

// maisNova compara versões como 1.2.10 e v1.3.0. O que não entende não é novidade.
func maisNova(a, b string) bool {
	x, y := numeros(a), numeros(b)
	if x == nil || y == nil {
		return false
	}
	for i := range 3 {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

func numeros(v string) []int {
	p := strings.Split(strings.TrimPrefix(v, "v"), ".")
	if len(p) != 3 {
		return nil
	}
	n := make([]int, 3)
	for i, s := range p {
		var err error
		if n[i], err = strconv.Atoi(s); err != nil || n[i] < 0 {
			return nil
		}
	}
	return n
}

func pedeGitHub(u string) (*http.Response, error) {
	q, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, err
	}
	q.Header.Set("User-Agent", "ligo-minitela/"+versao)
	c := *web
	c.Timeout = 5 * time.Minute
	return c.Do(q)
}

// linkNosso só aceita arquivos publicados neste repositório, com o nome atual ou
// com o que ele tinha até a versão 1.3.
func linkNosso(l string) bool {
	return strings.HasPrefix(l, siteCodigo+"/releases/download/") ||
		strings.HasPrefix(l, siteAntigo+"/releases/download/")
}

func (u *atualizador) procura() error {
	r, err := pedeGitHub(u.site)
	if err != nil {
		u.diz("Sem resposta do GitHub")
		return err
	}
	defer r.Body.Close()
	var p struct {
		Tag    string `json:"tag_name"`
		Assets []struct {
			Name   string
			Digest string
			Link   string `json:"browser_download_url"`
		}
	}
	if r.StatusCode != 200 {
		u.diz("Nenhuma versão publicada foi encontrada")
		return fmt.Errorf("o GitHub respondeu %d", r.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&p); err != nil {
		return err
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.nova, u.link, u.soma, u.situacao = "", "", "", "Esta é a versão mais recente"
	if !maisNova(p.Tag, versao) {
		return nil
	}
	for _, a := range p.Assets {
		soma, ok := strings.CutPrefix(a.Digest, "sha256:")
		if a.Name == arqPrograma && ok && linkNosso(a.Link) {
			u.nova, u.link, u.soma, u.situacao = strings.TrimPrefix(p.Tag, "v"), a.Link, soma, ""
		}
	}
	return nil
}

// baixa devolve o programa novo, depois de conferir a soma informada pelo GitHub.
func (u *atualizador) baixa() ([]byte, error) {
	u.mu.Lock()
	link, soma := u.link, u.soma
	u.mu.Unlock()
	if link == "" {
		return nil, errors.New("não há versão nova")
	}
	r, err := pedeGitHub(link)
	if err != nil {
		return nil, errors.New("o download não terminou")
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("o GitHub respondeu %d", r.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 100<<20))
	if err != nil {
		return nil, errors.New("o download não terminou")
	}
	h := sha256.Sum256(b)
	if !strings.EqualFold(hex.EncodeToString(h[:]), soma) || len(b) < 2 || string(b[:2]) != "MZ" {
		return nil, errors.New("o arquivo baixado veio diferente do publicado")
	}
	return b, nil
}
