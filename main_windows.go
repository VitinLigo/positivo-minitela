// Ligo Minitela by @VitinLigo_: app independente para a minitela do Positivo Vision R15M.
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
	nome   = "Ligo Minitela"
	titulo = nome + " by @VitinLigo_"
)

// nomesAntigos são os que o app usou até as versões 1.2 e 0.4.
var nomesAntigos = []string{"Positivo Minitela", "Minha Minitela"}

func itoa(n uint32) string { return strconv.FormatUint(uint64(n), 10) }

type app struct {
	viuJanela, viuCapa sync.Once
	web                painelWeb
	janela             janelaConfig
	spotify            *spotify
	novidade           *atualizador
	fora               ausencia
	crono              cronometro
	agendaJa           chan struct{}
	agendaOK           string
	mensagemOK         string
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
	inicio, giro       time.Time // giro conta o tempo da troca automática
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
	var rede *medidorRede
	for i := 0; ; i++ {
		c, g, r := cpu.Le(), gpu.Le(), memoria()
		b, tomada, carrega := bateria()
		tc, tg := calor.Le()
		a.muda(func(e *Estado) {
			e.CPU, e.GPU, e.RAM, e.Bateria, e.TempCPU, e.TempGPU, e.NaTomada, e.Carregando = c, g, r, b, tc, tg, tomada, carrega
		})
		if slices.Contains(a.cfg.Le().RodizioPags, telaRede) {
			if rede == nil {
				rede = novaRede()
			}
			n := rede.Le()
			a.muda(func(e *Estado) { e.Rede = n })
		}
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
	for {
		espera := 20 * time.Minute
		if c := a.cfg.Le(); c.Clima {
			if c.Cidade == "" {
				a.muda(func(e *Estado) { e.Previsao = nil })
			} else if p, err := buscaClima(c.Cidade); err != nil {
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

func (a *app) agenda() {
	for {
		espera := 10 * time.Minute
		link := a.cfg.Le().AgendaLink
		var l []Compromisso
		situacao, lida := "", false
		if link != "" {
			x, err := buscaAgenda(link, time.Now())
			if err != nil {
				log.Printf("agenda: %v", err)
				situacao, espera = "Não consegui abrir: "+err.Error()+".", 2*time.Minute
			} else {
				l, lida, situacao = x, true, fmt.Sprintf("Ligada, com %d compromissos nos próximos 7 dias", len(x))
			}
		}
		a.muda(func(e *Estado) {
			if lida || link == "" {
				e.Agenda = l
			}
			e.AgendaLida = lida || e.AgendaLida && link != ""
		})
		a.mu.Lock()
		a.agendaOK = situacao
		a.mu.Unlock()
		select {
		case <-time.After(espera):
		case <-a.agendaJa:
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
				pag := paginaAtual(c, a.desdeGiro())
				fora := c.ApagaFora && a.fora.Fora()
				if fora {
					c.Brilho = 0
				}
				if a.crono.Toca(time.Now()) {
					log.Print("cronômetro: o tempo acabou")
					user32.NewProc("MessageBeep").Call(0x40)
				}
				e.Crono, e.Aberto = a.crono.Vista(time.Now()), time.Since(a.inicio)
				err = envia(tela, e, c, pag, time.Now())
				a.fora.poeEscura(fora && err == nil)
				a.animando.Store(!fora && tela.Tema > 0 && pag == pagMusica && e.Musica.Tocando)
				if err == nil && !fora && tela.Tema >= 5 {
					if pag == pagMusica && !e.Musica.Tocando {
						err = a.para(tela, c, e.Musica)
					} else if pag == telaSistema && e.Carregando && c.Animacoes && versaoTema(c.Tema) >= 5 {
						espera = 0
						err = a.repete(func() error { return tela.Numero(proto.BatCarga, carga(e.Bateria, time.Since(a.inicio))) })
					} else if pag == telaImagens && len(c.Gravadas) > 0 {
						espera = 0
						err = a.repete(func() error {
							return tela.Numero(proto.Imagem, quadroImagem(c.Gravadas, c.SegsImagem, time.Since(a.inicio)))
						})
					}
				}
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

// para faz as barrinhas descerem até o fim quando a música é pausada.
func (a *app) para(t *proto.Tela, c Config, m Musica) error {
	_, tom := coresMusica(m, c)
	for c.Animacoes {
		v := a.som.Baixa()
		if v == [proto.NBarras]uint32{} {
			break
		}
		if err := t.Barras(v, tom); err != nil {
			return err
		}
		time.Sleep(45 * time.Millisecond)
	}
	return t.Barras([proto.NBarras]uint32{}, tom)
}

// repete anima uma parte da tela por um segundo ou até algo mudar.
func (a *app) repete(f func() error) error {
	passo := time.NewTicker(30 * time.Millisecond)
	defer passo.Stop()
	for fim := time.Now().Add(time.Second); time.Now().Before(fim); {
		select {
		case <-a.sair:
			return nil
		case <-a.acorda:
			return nil
		case <-passo.C:
			if err := f(); err != nil {
				return err
			}
		}
	}
	return nil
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
	e.Crono, e.Aberto = a.crono.Vista(time.Now()), time.Since(a.inicio)
	v := Vista{AgendaOK: a.agendaOK, MensagemOK: a.mensagemOK, Situacao: a.dizer, Conectado: a.ligado, Pausado: a.pausado, Gravando: a.gravando || a.pedido != ""}
	a.mu.Unlock()
	if v.Situacao == "" {
		v.Situacao = "Procurando a minitela"
	}
	v.preenche(e, c)
	v.Spotify, v.Versao = a.spotify.Vista(), a.novidade.Vista(c.Adiada)
	v.Pagina, v.Inicio = paginaAtual(c, a.desdeGiro()), iniciaComWindows()
	v.preencheTela(e, c, time.Now())
	_, err := os.Stat(arquivoFabrica())
	v.Fabrica = err == nil
	v.Barras = a.som.Alturas()
	return v
}

func (a *app) mudaConfig(b []byte) error {
	antes := a.cfg.Le()
	tela := paginaAtual(antes, a.desdeGiro())
	var err error
	a.cfg.Muda(func(c *Config) { err = c.aplica(b) })
	if d := a.cfg.Le(); trocaMudou(antes, d) {
		// Ligar, desligar ou ajustar a troca não muda a tela que está à vista.
		a.cfg.Muda(func(c *Config) { c.Pagina = tela })
		t, ok := inicioDoGiro(d, tela, time.Now())
		if !ok {
			t = time.Now() // ela saiu da troca, que recomeça pela primeira
		}
		a.mu.Lock()
		a.giro = t
		a.mu.Unlock()
	}
	if d := a.cfg.Le(); d.Cidade != antes.Cidade || d.Clima != antes.Clima {
		select {
		case a.climaJa <- struct{}{}:
		default:
		}
	}
	if a.cfg.Le().AgendaLink != antes.AgendaLink {
		a.muda(func(e *Estado) { e.Agenda, e.AgendaLida = nil, false })
		select {
		case a.agendaJa <- struct{}{}:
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
		a.menuAtualiza()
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
		return abreSite(siteAntigo) // o GitHub leva deste endereço ao atual
	case "procurar":
		a.cfg.Muda(func(c *Config) { c.Adiada = "" })
		a.novidade.procura()
		a.marcaNovidade()
	case "depois":
		a.cfg.Muda(func(c *Config) { c.Adiada = a.novidade.Vista("").Nova })
		a.marcaNovidade()
	case "atualizar":
		return a.atualizaApp()
	case "tela":
		n, err := strconv.Atoi(valor)
		if err != nil {
			return errors.New("tela desconhecida")
		}
		a.mostra(uint32(max(n, 1)))
	case "crono":
		a.crono.Alterna(time.Now())
		a.cutuca()
	case "crono-zera":
		a.crono.Prepara(time.Duration(a.crono.Vista(time.Now()).Alvo) * time.Second)
		a.cutuca()
	case "crono-tempo":
		n, err := strconv.Atoi(valor)
		if err != nil {
			return errors.New("tempo inválido")
		}
		a.crono.Prepara(time.Duration(min(max(n, 0), 99)) * time.Minute)
		a.cutuca()
	case "imagem-tira":
		if p, err := arquivoImagem(a.dir, valor); err != nil {
			return err
		} else {
			a.cfg.Muda(func(c *Config) {
				c.Imagens = slices.DeleteFunc(slices.Clone(c.Imagens), func(i Imagem) bool { return i.ID == valor })
			})
			os.Remove(p)
		}
	case "fabrica":
		a.grava("fabrica")
	case "gravar":
		a.grava(temaAtual)
	default:
		return errors.New("ação desconhecida")
	}
	return nil
}

func (a *app) novaImagem(nome string, b []byte) error {
	if len(a.cfg.Le().Imagens) >= maxImagens {
		return fmt.Errorf("Cabem até %d imagens. Tire uma para pôr outra.", maxImagens)
	}
	i, err := guardaImagem(a.dir, nome, b)
	if err != nil {
		return err
	}
	a.cfg.Muda(func(c *Config) { c.Imagens = append(slices.Clone(c.Imagens), i) })
	return nil
}

// botao passa para a próxima página, como no app oficial.
func (a *app) botao() { a.passa(1) }

func (a *app) passa(passo int) {
	c := a.cfg.Le()
	a.mostra(proxima(telasPossiveis(c), paginaAtual(c, a.desdeGiro()), passo))
}

// mostra vai para uma tela. Com a troca automática ligada, ela continua dali.
func (a *app) mostra(tela uint32) {
	a.cfg.Muda(func(c *Config) {
		c.Pagina = tela
		if !c.Rodizio {
			return
		}
		if t, ok := inicioDoGiro(*c, tela, time.Now()); ok {
			a.mu.Lock()
			a.giro = t
			a.mu.Unlock()
		} else {
			c.Rodizio = false // a tela escolhida não faz parte da troca
		}
	})
	a.menuAtualiza()
}

// desdeGiro é há quanto tempo a troca automática começou.
func (a *app) desdeGiro() time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	return time.Since(a.giro)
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
	for _, antigo := range nomesAntigos {
		if _, _, err := k.GetStringValue(antigo); err == nil && defineInicio(true) == nil {
			k.DeleteValue(antigo)
		}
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

	pausa := systray.AddMenuItemCheckbox("Pausar (liberar para o app oficial)", "", false)
	sair := systray.AddMenuItem("Sair", "")
	a.atualiza = func() {
		a.mu.Lock()
		p := a.pausado
		a.mu.Unlock()
		marca(pausa, p)
		a.cutuca()
	}
	a.temaMudou = a.atualiza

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
	go a.agenda()
	go a.leMensagens(log.Printf)
	go a.vigiaNovidade()
	go a.vigiaAusencia()
	go a.roda()
	go ouveChamado(a.janela.abre)
	go ouveBotao(a.botao, a.janela.abre)
	go escuta(&a.som, a.animando.Load)
	go func() {
		for {
			select {
			case <-abrir.ClickedCh:
				a.janela.abre()
			case <-a.itemNovo.ClickedCh:
				a.janela.abre()
			case <-pausa.ClickedCh:
				a.mu.Lock()
				a.pausado = !a.pausado
				a.mu.Unlock()
				a.atualiza()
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
	dir := pastaDados(base)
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
	a := &app{cfg: abreConfig(dir), dir: dir, inicio: time.Now(), giro: time.Now(), acorda: make(chan struct{}, 1), climaJa: make(chan struct{}, 1), agendaJa: make(chan struct{}, 1),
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
	a.novidade = &atualizador{site: siteVersao}
	a.spotify = novoSpotify(filepath.Join(dir, "spotify.json"), cifra, decifra)
	a.web = painelWeb{vista: a.vista, muda: a.mudaConfig, acao: a.acao, poe: a.novaImagem, pega: func(id string) ([]byte, error) { return leImagem(a.dir, id) }}
	if err := a.web.abre(); err != nil {
		log.Printf("janela de configuração: %v", err)
	}
	a.janela.url = a.web.url
	if !slices.Contains(os.Args[1:], "--inicio") {
		a.janela.abre()
	}
	systray.Run(a.menu, nil)
}
