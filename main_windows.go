// Positivo Minitela by @VitinLigo_: app não oficial para a minitela do Positivo Vision R15M.
package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	_ "embed"

	"fyne.io/systray"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"minitela/proto"
)

//go:embed icone.ico
var iconeApp []byte

const (
	nome       = "Positivo Minitela"
	titulo     = nome + " by @VitinLigo_"
	nomeAntigo = "Minha Minitela" // até a versão 0.4
)

func itoa(n uint32) string { return strconv.FormatUint(uint64(n), 10) }

type app struct {
	viuJanela, viuCapa sync.Once
	web                painelWeb
	janela             janelaConfig
	spotify            *spotify
	novidade           *atualizador
	climaJa            chan struct{}
	dizer              string
	ligado             bool
	cfg                *Guarda
	dir                string
	musica             leitorMusica
	mu                 sync.Mutex
	estado             Estado
	acorda             chan struct{}
	sair               chan struct{}
	saiu               chan struct{}
	inicio             time.Time
	pausado            bool
	pedido             string // tema a gravar
	gravando           bool
	atualiza           func()
	som                espectro
	animando           atomic.Bool
	temaMudou          func()
	status             func(string)
	itemNovo           *systray.MenuItem
	fim                func()
}

func (a *app) cutuca() {
	select {
	case a.acorda <- struct{}{}:
	default:
	}
}

func (a *app) muda(f func(*Estado)) {
	a.mu.Lock()
	f(&a.estado)
	a.mu.Unlock()
}

func (a *app) coleta() {
	cpu, gpu, calor := &medidorCPU{}, novaGPU(), novoTermometro()
	for i := 0; ; i++ {
		c, g, r, b := cpu.Le(), gpu.Le(), memoria(), bateria()
		tc, tg := calor.Le()
		a.muda(func(e *Estado) { e.CPU, e.GPU, e.RAM, e.Bateria, e.TempCPU, e.TempGPU = c, g, r, b, tc, tg })
		if i%10 == 0 {
			w, t := wifi(), bluetooth()
			a.muda(func(e *Estado) { e.Wifi, e.Bluetooth = w, t })
		}
		if i == 5 {
			a.mu.Lock()
			e := a.estado
			a.mu.Unlock()
			log.Printf("sensores: CPU %d, GPU %d, RAM %d, bateria %d, wifi %t, bluetooth %t, música %t, clima %t",
				e.CPU, e.GPU, e.RAM, e.Bateria, e.Wifi != "", e.Bluetooth != "", e.Musica.Titulo != "", e.Previsao != nil)
		}
		for range 2 {
			m := a.musica.Le()
			var fila []Faixa
			if ehSpotify(m) {
				fila = a.spotify.Fila(m.Titulo)
			}
			a.muda(func(e *Estado) { e.Musica, e.Fila = m, fila })
			if len(m.Capa) > 0 {
				a.viuCapa.Do(func() {
					log.Printf("capa da música recebida: tom %d", TomCapa(m.Capa))
				})
			}
			time.Sleep(time.Second)
		}
	}
}

func (a *app) clima() {
	oficial := filepath.Join(os.Getenv("LOCALAPPDATA"), pastaOficial, `Minitela\weather_data.txt`)
	for {
		espera := 20 * time.Minute
		if c := a.cfg.Le(); c.Clima {
			cidade, pais := c.Cidade, ""
			if cidade == "" {
				cidade, pais = cidadeOficial(oficial)
			}
			if cidade == "" {
				log.Print("clima: preencha \"cidade\" no arquivo de configuração")
			} else if p, err := buscaClima(cidade, pais); err != nil {
				log.Printf("clima: %v", err)
				espera = 5 * time.Minute
			} else {
				a.muda(func(e *Estado) { e.Previsao = p })
			}
		}
		select {
		case <-time.After(espera):
		case <-a.climaJa:
		}
	}
}

func conecta(tema string) (*proto.Tela, error) {
	n, err := achaPorta()
	if err != nil {
		return nil, err
	}
	s, err := abrePorta(n)
	if err != nil {
		return nil, err
	}
	t := proto.Nova(s)
	t.Tema = versaoTema(tema)
	// Primeiro só lê. Se a tela não responder, nada é escrito nela.
	var v uint32
	for range 3 {
		if v, err = t.Le(proto.Pagina); err == nil {
			log.Printf("conectado em %s, página atual %d", n, v)
			return t, nil
		}
	}
	t.Fecha()
	return nil, fmt.Errorf("%s: %w", n, err)
}

func (a *app) roda() {
	defer close(a.saiu)
	var tela *proto.Tela
	var completo time.Time
	ultimo := ""
	diz := func(s string) {
		if s != ultimo {
			ultimo = s
			log.Print(s)
			a.status(s)
			a.mu.Lock()
			a.dizer = s
			a.mu.Unlock()
		}
	}
	for {
		a.mu.Lock()
		pausado, e, pedido := a.pausado, a.estado, a.pedido
		a.pedido = ""
		a.gravando = pedido != ""
		a.mu.Unlock()
		if pedido != "" {
			if tela != nil {
				tela.Fecha()
				tela = nil
			}
			a.gravaTema(pedido, diz)
			a.mu.Lock()
			a.gravando = false
			a.mu.Unlock()
			continue
		}
		espera := time.Second
		if pausado {
			if tela != nil {
				tela.Fecha()
				tela = nil
			}
			diz("Pausado: a porta está livre para o app oficial")
			a.poeLigado(false)
		} else {
			var err error
			if tela == nil {
				tela, err = conecta(a.cfg.Le().Tema)
				completo = time.Now()
			}
			if err == nil {
				if time.Since(completo) > time.Minute {
					tela.Esquece()
					completo = time.Now()
				}
				c := a.cfg.Le()
				pag := paginaAtual(c, time.Since(a.inicio))
				err = envia(tela, e, c, pag, time.Now())
				a.animando.Store(tela.Tema > 0 && pag == pagMusica && e.Musica.Tocando)
				if err == nil && a.animando.Load() {
					espera = 0
					err = a.anima(tela)
				}
			}
			if err == nil {
				diz("Conectado à minitela")
				a.poeLigado(true)
			} else {
				a.animando.Store(false)
				a.poeLigado(false)
				if tela != nil {
					tela.Fecha()
					tela = nil
				}
				if errors.Is(err, proto.ErrSemResposta) {
					diz("A minitela não respondeu; se continuar, desligue e ligue o notebook")
				} else {
					diz("Sem conexão: " + err.Error())
				}
				espera = 10 * time.Second
			}
		}
		select {
		case <-a.sair:
			if tela != nil {
				tela.Fecha()
			}
			return
		case <-a.acorda:
		case <-time.After(espera):
		}
	}
}

// anima mexe as barrinhas da música por um segundo ou até algo mudar.
func (a *app) anima(t *proto.Tela) error {
	passo := time.NewTicker(80 * time.Millisecond)
	defer passo.Stop()
	a.mu.Lock()
	m := a.estado.Musica
	a.mu.Unlock()
	_, tom := coresMusica(m, a.cfg.Le())
	for fim := time.Now().Add(time.Second); time.Now().Before(fim); {
		select {
		case <-a.sair:
			return nil
		case <-a.acorda:
			return nil
		case <-passo.C:
			if err := t.Barras(a.som.Barras(time.Now()), tom); err != nil {
				return err
			}
		}
	}
	return nil
}

func (a *app) poeLigado(v bool) {
	a.mu.Lock()
	a.ligado = v
	a.mu.Unlock()
}

func (a *app) vista() Vista {
	a.viuJanela.Do(func() { log.Print("janela de configuração aberta") })
	c := a.cfg.Le()
	a.mu.Lock()
	e := a.estado
	v := Vista{Situacao: a.dizer, Conectado: a.ligado, Pausado: a.pausado, Gravando: a.gravando || a.pedido != ""}
	a.mu.Unlock()
	if v.Situacao == "" {
		v.Situacao = "Procurando a minitela"
	}
	v.preenche(e, c)
	v.Spotify, v.Versao = a.spotify.Vista(), a.novidade.Vista(c.Adiada)
	v.Pagina, v.Inicio = paginaAtual(c, time.Since(a.inicio)), iniciaComWindows()
	_, err := os.Stat(arquivoFabrica())
	v.Fabrica = err == nil
	v.Barras = a.som.Alturas()
	return v
}

func (a *app) mudaConfig(b []byte) error {
	antes := a.cfg.Le()
	var err error
	a.cfg.Muda(func(c *Config) { err = c.aplica(b) })
	if d := a.cfg.Le(); d.Cidade != antes.Cidade || d.Clima != antes.Clima {
		select {
		case a.climaJa <- struct{}{}:
		default:
		}
	}
	a.menuAtualiza()
	return err
}

// menuAtualiza acerta as marcas do menu, que pode ainda não ter sido montado.
func (a *app) menuAtualiza() {
	if a.atualiza != nil {
		a.atualiza()
	}
}

func (a *app) acao(q, valor string) error {
	switch q {
	case "vai":
		a.passa(1)
	case "volta":
		a.passa(-1)
	case "inicio":
		return defineInicio(!iniciaComWindows())
	case "pausa":
		a.mu.Lock()
		a.pausado = !a.pausado
		a.mu.Unlock()
		a.cutuca()
	case "pasta":
		return escondido("explorer.exe", a.dir).Start()
	case "spotify":
		u, err := a.spotify.Conecta(valor)
		if err != nil {
			return err
		}
		return abreSite(u)
	case "spotify-site":
		return abreSite(siteSpotify)
	case "spotify-sair":
		a.spotify.Esquece()
	case "tiktok":
		return abreSite("https://www.tiktok.com/@vitinligo_")
	case "github":
		return abreSite("https://github.com/" + repositorio)
	case "procurar":
		a.cfg.Muda(func(c *Config) { c.Adiada = "" })
		a.novidade.procura()
		a.marcaNovidade()
	case "depois":
		a.cfg.Muda(func(c *Config) { c.Adiada = a.novidade.Vista("").Nova })
		a.marcaNovidade()
	case "atualizar":
		return a.atualizaApp()
	case "gravar":
		a.grava(temaAtual)
	default:
		return errors.New("ação desconhecida")
	}
	return nil
}

// botao passa para a próxima página, como no app oficial.
func (a *app) botao() { a.passa(1) }

func (a *app) passa(passo int) {
	a.cfg.Muda(func(c *Config) {
		c.Pagina = proxima(c.RodizioPags, paginaAtual(*c, time.Since(a.inicio)), passo)
		c.Rodizio = false
	})
	a.menuAtualiza()
}

// pastaOficial guarda os dados do app da Positivo.
const pastaOficial = `Packages\PositivoInformticaS.A.PositivoMinitela_6yhrh9dmgepzj\LocalState`

const chaveInicio = `Software\Microsoft\Windows\CurrentVersion\Run`

func iniciaComWindows() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, chaveInicio, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(nome)
	return err == nil
}

// trocaInicio passa para o nome novo quem já abria a versão antiga com o Windows.
func trocaInicio() {
	k, err := registry.OpenKey(registry.CURRENT_USER, chaveInicio, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	if _, _, err := k.GetStringValue(nomeAntigo); err == nil && defineInicio(true) == nil {
		k.DeleteValue(nomeAntigo)
	}
}

func defineInicio(liga bool) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, chaveInicio, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !liga {
		return k.DeleteValue(nome)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return k.SetStringValue(nome, `"`+exe+`" --inicio`)
}

func marca(m *systray.MenuItem, v bool) {
	if v {
		m.Check()
	} else {
		m.Uncheck()
	}
}

func (a *app) menu() {
	systray.SetIcon(iconeApp)
	systray.SetTooltip(titulo)
	systray.SetOnTapped(a.janela.abre)
	abrir := systray.AddMenuItem("Abrir configurações", "")
	a.itemNovo = systray.AddMenuItem("", "")
	a.itemNovo.Hide()
	st := systray.AddMenuItem("Procurando a minitela...", "")
	st.Disable()
	a.status = func(s string) { st.SetTitle(s) }
	systray.AddSeparator()

	pags := systray.AddMenuItem("Página", "")
	var itens []*systray.MenuItem
	rodizio := systray.AddMenuItemCheckbox("Trocar de página sozinho", "", a.cfg.Le().Rodizio)
	atualiza := func() {
		c := a.cfg.Le()
		for i, m := range itens {
			marca(m, !c.Rodizio && int(c.Pagina) == i+1)
		}
		marca(rodizio, c.Rodizio)
		a.cutuca()
	}
	for i := range 7 {
		m := pags.AddSubMenuItemCheckbox("", "", false)
		itens = append(itens, m)
		go func() {
			for range m.ClickedCh {
				a.cfg.Muda(func(c *Config) { c.Pagina, c.Rodizio = uint32(i+1), false })
				atualiza()
			}
		}()
	}
	atualiza()
	a.atualiza = atualiza
	a.temaMudou = func() {
		n := nomesPaginas(a.cfg.Le().Tema)
		for i, m := range itens {
			if i < len(n) {
				m.SetTitle(n[i])
				m.Show()
			} else {
				m.Hide()
			}
		}
		atualiza()
	}
	a.temaMudou()

	bri := systray.AddMenuItem("Brilho", "")
	var niveis []*systray.MenuItem
	valores := []uint32{10, 25, 50, 75, 100}
	marcaBrilho := func() {
		for i, m := range niveis {
			marca(m, a.cfg.Le().Brilho == valores[i])
		}
	}
	for _, v := range valores {
		m := bri.AddSubMenuItemCheckbox(fmt.Sprintf("%d%%", v), "", false)
		niveis = append(niveis, m)
		go func() {
			for range m.ClickedCh {
				a.cfg.Muda(func(c *Config) { c.Brilho = v })
				marcaBrilho()
				a.cutuca()
			}
		}()
	}
	marcaBrilho()

	pausa := systray.AddMenuItemCheckbox("Pausar (liberar para o app oficial)", "", false)
	systray.AddSeparator()
	inicio := systray.AddMenuItemCheckbox("Iniciar com o Windows", "", iniciaComWindows())
	temas := systray.AddMenuItem("Visual da minitela", "")
	temaProprio := temas.AddSubMenuItem("Gravar o visual próprio...", "")
	temaFabrica := temas.AddSubMenuItem("Voltar ao visual de fábrica...", "")
	pasta := systray.AddMenuItem("Abrir pasta de configuração", "")
	sair := systray.AddMenuItem("Sair", "")

	a.fim = sync.OnceFunc(func() {
		a.janela.fecha()
		close(a.sair)
		select {
		case <-a.saiu:
		case <-time.After(4 * time.Second):
		}
		systray.Quit()
	})

	go a.musica.roda(log.Printf)
	go a.coleta()
	go a.spotify.roda(a.musica.Le, log.Printf)
	go a.clima()
	go a.vigiaNovidade()
	go a.roda()
	go ouveChamado(a.janela.abre)
	go ouveBotao(a.botao)
	go escuta(&a.som, a.animando.Load)
	go func() {
		for {
			select {
			case <-abrir.ClickedCh:
				a.janela.abre()
			case <-a.itemNovo.ClickedCh:
				a.janela.abre()
			case <-rodizio.ClickedCh:
				a.cfg.Muda(func(c *Config) { c.Rodizio = !c.Rodizio })
				atualiza()
			case <-pausa.ClickedCh:
				a.mu.Lock()
				a.pausado = !a.pausado
				p := a.pausado
				a.mu.Unlock()
				marca(pausa, p)
				a.cutuca()
			case <-inicio.ClickedCh:
				if err := defineInicio(!iniciaComWindows()); err != nil {
					log.Printf("iniciar com o Windows: %v", err)
				}
				marca(inicio, iniciaComWindows())
			case <-temaProprio.ClickedCh:
				a.pedeTema(temaAtual)
			case <-temaFabrica.ClickedCh:
				a.pedeTema("fabrica")
			case <-pasta.ClickedCh:
				escondido("explorer.exe", a.dir).Start()
			case <-sair.ClickedCh:
				a.mu.Lock()
				ocupado := a.gravando || a.pedido != ""
				a.mu.Unlock()
				if ocupado {
					log.Print("sair: espere a gravação do visual terminar")
					continue
				}
				a.fim()
				return
			}
		}
	}()
}

func main() {
	if slices.Contains(os.Args[1:], "--janela") {
		mostraJanela()
		return
	}
	// Só uma cópia por vez, porque a porta aceita um programa só.
	// O nome da trava é o das primeiras versões, para esta reconhecer uma delas aberta.
	h, livre := trava("MinhaMinitelaR15M")
	if !livre && slices.Contains(os.Args[1:], "--atualizado") {
		for i := 0; i < 40 && !livre; i++ { // a versão anterior está saindo
			windows.CloseHandle(h)
			time.Sleep(500 * time.Millisecond)
			h, livre = trava("MinhaMinitelaR15M")
		}
	}
	if !livre {
		windows.CloseHandle(h)
		if !fechaOutraVersao() {
			chamaAberto()
			return
		}
		if _, livre = trava("MinhaMinitelaR15M"); !livre {
			return
		}
	}
	base, err := os.UserConfigDir()
	if err != nil {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "PositivoMinitela")
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		os.Rename(filepath.Join(base, "MinhaMinitela"), dir) // traz as preferências da versão antiga
	}
	// Modo portátil: com um config.json ao lado do programa, tudo fica nessa pasta.
	if exe, err := os.Executable(); err == nil {
		if _, err := os.Stat(filepath.Join(filepath.Dir(exe), "config.json")); err == nil {
			dir = filepath.Dir(exe)
		}
	}
	os.MkdirAll(dir, 0o700)
	arq := filepath.Join(dir, "log.txt")
	modo := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if i, err := os.Stat(arq); err == nil && i.Size() > 1<<20 {
		modo = os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	}
	if f, err := os.OpenFile(arq, modo, 0o600); err == nil {
		log.SetOutput(f)
	}
	a := &app{cfg: abreConfig(dir), dir: dir, inicio: time.Now(), acorda: make(chan struct{}, 1), climaJa: make(chan struct{}, 1),
		sair: make(chan struct{}), saiu: make(chan struct{}), estado: Estado{CPU: -1, GPU: -1, RAM: -1, Bateria: -1, TempCPU: -1, TempGPU: -1}}
	if t := a.cfg.Le().GravarTema; t != "" {
		// Apaga o pedido antes de começar, para nunca repetir a gravação sozinho.
		a.cfg.Muda(func(c *Config) { c.GravarTema = "" })
		if t == temaAtual || t == "fabrica" {
			a.pedido = t
		}
	}
	limpaAntigo()
	trocaInicio()
	log.Printf("versão %s", versao)
	a.novidade = &atualizador{site: "https://api.github.com/repos/" + repositorio + "/releases/latest"}
	a.spotify = novoSpotify(filepath.Join(dir, "spotify.json"), cifra, decifra)
	a.web = painelWeb{vista: a.vista, muda: a.mudaConfig, acao: a.acao}
	if err := a.web.abre(); err != nil {
		log.Printf("janela de configuração: %v", err)
	}
	a.janela.url = a.web.url
	if !slices.Contains(os.Args[1:], "--inicio") {
		a.janela.abre()
	}
	systray.Run(a.menu, nil)
}
