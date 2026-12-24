package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A fila vem dos arquivos do próprio Spotify (spotify_local.go), sem cadastro.
// Quem quiser a fila também no modo aleatório pode, por conta própria, autorizar
// a API oficial. A autorização usa PKCE, que dispensa senha no programa.
const (
	portaSpotify  = "127.0.0.1:43821"
	voltaSpotify  = "http://" + portaSpotify + "/spotify"
	siteSpotify   = "https://developer.spotify.com/dashboard"
	escopoSpotify = "user-read-playback-state"
	NFila         = 3
)

type Faixa struct{ Nome, Artista string }

type spotify struct {
	arquivo       string
	fecha, abre   func([]byte) ([]byte, error) // protege a autorização no disco
	contas, dados string

	mu       sync.Mutex
	id       string
	renova   string
	acesso   string
	vence    time.Time
	fila     []Faixa
	aviso    string
	login    *http.Server
	falouErr string
	local    *filaLocal
}

type vistaSpotify struct {
	Ligado    bool   `json:"ligado"`
	Esperando bool   `json:"esperando"`
	ID        string `json:"id"`
	Aviso     string `json:"aviso"`
	Volta     string `json:"volta"`
}

func novoSpotify(arquivo string, fecha, abre func([]byte) ([]byte, error)) *spotify {
	s := &spotify{arquivo: arquivo, fecha: fecha, abre: abre, local: novaFilaLocal(os.Getenv("LOCALAPPDATA")), contas: "https://accounts.spotify.com", dados: "https://api.spotify.com"}
	var g struct {
		ID    string `json:"client_id"`
		Chave []byte `json:"autorizacao"`
	}
	if b, err := os.ReadFile(arquivo); err == nil && json.Unmarshal(b, &g) == nil {
		s.id = g.ID
		if len(g.Chave) > 0 {
			if c, err := abre(g.Chave); err == nil {
				s.renova = string(c)
			}
		}
	}
	return s
}

// salva guarda a autorização cifrada pelo Windows. Chamar com mu travado.
func (s *spotify) salva() {
	g := map[string]any{"client_id": s.id}
	if s.renova != "" {
		if c, err := s.fecha([]byte(s.renova)); err == nil {
			g["autorizacao"] = c
		}
	}
	b, _ := json.Marshal(g)
	os.WriteFile(s.arquivo, b, 0o600)
}

func (s *spotify) Vista() vistaSpotify {
	s.mu.Lock()
	defer s.mu.Unlock()
	return vistaSpotify{s.renova != "", s.login != nil, s.id, s.aviso, voltaSpotify}
}

func (s *spotify) Ligado() bool { return s.Vista().Ligado }

// Fila devolve as próximas músicas, sem a que já começou a tocar.
func (s *spotify) Fila(tocando string) []Faixa {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.fila) > 0 && s.fila[0].Nome == tocando {
		return s.fila[1:]
	}
	return s.fila
}

func (s *spotify) Esquece() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.renova, s.acesso, s.fila, s.aviso = "", "", nil, ""
	s.salva()
}

func sorteia() string {
	b := make([]byte, 48)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

var reID = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Conecta prepara a volta da autorização e devolve o endereço a abrir no navegador.
func (s *spotify) Conecta(id string) (string, error) {
	id = strings.ToLower(strings.TrimSpace(id))
	if !reID.MatchString(id) {
		return "", errors.New("O Client ID tem 32 letras e números. Copie de novo do site do Spotify.")
	}
	s.mu.Lock()
	antigo := s.login
	s.login = nil
	s.mu.Unlock()
	if antigo != nil {
		antigo.Close()
	}
	l, err := net.Listen("tcp", portaSpotify)
	if err != nil {
		return "", errors.New("Outro programa está usando a porta 43821 deste computador.")
	}
	verificador, estado := sorteia(), sorteia()
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second}
	encerra := sync.OnceFunc(func() {
		s.mu.Lock()
		if s.login == srv {
			s.login = nil
		}
		s.mu.Unlock()
		go func() {
			time.Sleep(time.Second) // deixa a resposta chegar ao navegador
			srv.Close()
		}()
	})
	srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.Host != portaSpotify || r.URL.Path != "/spotify" || q.Get("state") != estado {
			http.NotFound(w, r)
			return
		}
		msg := "Spotify conectado. Pode fechar esta página."
		if q.Get("code") == "" {
			msg = "A autorização foi cancelada. Pode fechar esta página."
			s.avisa("A autorização foi cancelada.")
		} else if err := s.pede(id, url.Values{"grant_type": {"authorization_code"}, "code": {q.Get("code")}, "redirect_uri": {voltaSpotify}, "code_verifier": {verificador}}); err != nil {
			msg = "Não deu certo: " + err.Error()
			s.avisa("Não deu para conectar: " + err.Error())
		} else {
			s.avisa("")
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Referrer-Policy", "no-referrer")
		io.WriteString(w, msg)
		encerra()
	})
	s.mu.Lock()
	s.login, s.aviso = srv, ""
	if s.id != id {
		s.id, s.renova, s.acesso, s.fila = id, "", "", nil
		s.salva()
	}
	s.mu.Unlock()
	go srv.Serve(l)
	time.AfterFunc(5*time.Minute, encerra)
	h := sha256.Sum256([]byte(verificador))
	return s.contas + "/authorize?" + url.Values{"client_id": {id}, "response_type": {"code"}, "redirect_uri": {voltaSpotify}, "scope": {escopoSpotify},
		"state": {estado}, "code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(h[:])}}.Encode(), nil
}

func (s *spotify) avisa(a string) {
	s.mu.Lock()
	s.aviso = a
	s.mu.Unlock()
}

var errRevogado = errors.New("a autorização venceu")

// pede troca um código ou uma autorização antiga por um acesso de uma hora.
func (s *spotify) pede(id string, v url.Values) error {
	v.Set("client_id", id)
	r, err := web.PostForm(s.contas+"/api/token", v)
	if err != nil {
		return errors.New("sem resposta do Spotify")
	}
	defer r.Body.Close()
	var t struct {
		Acesso string `json:"access_token"`
		Renova string `json:"refresh_token"`
		Dura   int    `json:"expires_in"`
		Erro   string `json:"error"`
	}
	json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&t)
	if t.Erro == "invalid_grant" {
		return errRevogado
	}
	if r.StatusCode != 200 || t.Acesso == "" {
		return fmt.Errorf("o Spotify respondeu %d %s", r.StatusCode, t.Erro)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.id != id {
		return errors.New("o Client ID mudou")
	}
	s.acesso, s.vence = t.Acesso, time.Now().Add(time.Duration(t.Dura)*time.Second-time.Minute)
	if t.Renova != "" && t.Renova != s.renova {
		s.renova = t.Renova
		s.salva()
	}
	return nil
}

// atualiza busca a fila. O tempo devolvido é uma pausa que o Spotify pediu.
func (s *spotify) atualiza() (time.Duration, error) {
	s.mu.Lock()
	id, renova, acesso, vence := s.id, s.renova, s.acesso, s.vence
	s.mu.Unlock()
	if acesso == "" || time.Now().After(vence) {
		if err := s.pede(id, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {renova}}); err != nil {
			if err == errRevogado {
				s.Esquece()
				s.avisa("A autorização do Spotify venceu. Conecte de novo.")
			}
			return time.Minute, err
		}
		s.mu.Lock()
		acesso = s.acesso
		s.mu.Unlock()
	}
	q, _ := http.NewRequest("GET", s.dados+"/v1/me/player/queue", nil)
	q.Header.Set("Authorization", "Bearer "+acesso)
	r, err := web.Do(q)
	if err != nil {
		return 0, errors.New("sem resposta do Spotify")
	}
	defer r.Body.Close()
	switch r.StatusCode {
	case 200:
	case 401:
		s.mu.Lock()
		s.acesso = ""
		s.mu.Unlock()
		return 0, errors.New("acesso vencido")
	case 403:
		s.avisa("O Spotify recusou. A conta que criou o Client ID precisa ser Premium, e a sua precisa estar na lista de usuários dela.")
		return 5 * time.Minute, errors.New("recusado")
	case 429:
		n, _ := strconv.Atoi(r.Header.Get("Retry-After"))
		return time.Duration(max(n, 30)) * time.Second, errors.New("pedidos demais")
	default:
		return time.Minute, fmt.Errorf("o Spotify respondeu %d", r.StatusCode)
	}
	var f struct {
		Queue []struct {
			Name    string
			Artists []struct{ Name string }
			Show    struct{ Name string }
		}
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&f); err != nil {
		return 0, err
	}
	var fila []Faixa
	for _, x := range f.Queue[:min(len(f.Queue), NFila+1)] {
		var a []string
		for _, y := range x.Artists {
			a = append(a, y.Name)
		}
		if x.Show.Name != "" {
			a = []string{x.Show.Name}
		}
		fila = append(fila, Faixa{x.Name, strings.Join(a, ", ")})
	}
	s.mu.Lock()
	s.fila, s.aviso = fila, ""
	s.mu.Unlock()
	return 0, nil
}

func ehSpotify(m Musica) bool { return strings.Contains(strings.ToLower(m.Fonte), "spotify") }

// roda mantém a fila em dia: pela API, para quem autorizou, ou pelos arquivos do Spotify.
func (s *spotify) roda(musica func() Musica, registra func(string, ...any)) {
	diz := func(txt string) {
		if txt != s.falouErr {
			s.falouErr = txt
			registra("fila do Spotify: %s", txt)
		}
	}
	var proxima, desde time.Time // quando pedir de novo e quando a música mudou
	titulo, marca, novo, castigo := "", "", true, false
	for ; ; time.Sleep(time.Second) {
		m := musica()
		if !ehSpotify(m) {
			novo = true
			continue
		}
		trocou := novo || m.Titulo != titulo
		titulo = m.Titulo
		if !s.Ligado() {
			novo = false
			pasta, agora := s.local.pasta()
			if !trocou && agora == marca && time.Now().Before(proxima) {
				continue
			}
			marca = agora
			fila, err := s.local.Proximas(pasta, titulo)
			if trocou {
				desde = time.Now()
			}
			s.mu.Lock()
			// O arquivo muda pouco depois da música: segura a fila anterior até lá.
			if err != errOutra || time.Since(desde) > 8*time.Second {
				s.fila = fila
			}
			s.aviso = ""
			if err != nil && err != errOutra && err != errSemArq {
				s.aviso = maiuscula(err.Error()) + "."
			}
			s.mu.Unlock()
			proxima = time.Now().Add(time.Minute)
			switch {
			case err == errOutra:
				proxima = time.Now().Add(2 * time.Second)
			case err != nil:
				diz(err.Error())
			default:
				diz("funcionando, sem cadastro")
			}
			castigo = false
			continue
		}
		if trocou {
			novo, marca = false, ""
			if !castigo {
				proxima = time.Now().Add(1500 * time.Millisecond) // o Spotify demora a trocar a fila
			}
		} else if !m.Tocando && !castigo && s.Fila(titulo) != nil {
			continue
		}
		if time.Now().Before(proxima) {
			continue
		}
		pausa, err := s.atualiza()
		if err != nil {
			diz(err.Error())
		} else {
			diz("funcionando")
		}
		castigo = pausa > 0
		proxima = time.Now().Add(max(pausa, 20*time.Second))
	}
}

func maiuscula(s string) string {
	r := []rune(s)
	return strings.ToUpper(string(r[:1])) + string(r[1:])
}
