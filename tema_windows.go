package main

import (
	_ "embed"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"minitela/proto"
)

//go:embed temas/tema-proprio.acf
var temaProprio []byte

// O visual de fábrica pertence à Positivo e não vem neste programa: ele é lido
// do app oficial instalado no computador.
func arquivoFabrica() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), pastaOficial, `Minitela\assets\minipanel\resources\IDE_utils_pt\ACF\Texture.acf`)
}

func leTema(tema string) ([]byte, error) {
	switch tema {
	case temaAtual:
		return temaProprio, nil
	case "fabrica":
		b, err := os.ReadFile(arquivoFabrica())
		if err != nil {
			return nil, errors.New("o app oficial da minitela não está instalado, então não há visual de fábrica para gravar")
		}
		return b, proto.ConfereTema(b)
	}
	return nil, errors.New("visual desconhecido")
}

func (a *app) grava(tema string) {
	a.mu.Lock()
	a.pedido = tema
	a.mu.Unlock()
	a.cutuca()
}

// energiaBaixa evita começar uma gravação que a bateria pode interromper.
func energiaBaixa() bool {
	var s struct {
		ac, flag, pct, sys byte
		vida, total        uint32
	}
	r, _, _ := kernel.NewProc("GetSystemPowerStatus").Call(uintptr(unsafe.Pointer(&s)))
	return r != 0 && s.ac != 1 && s.pct < 20
}

func (a *app) gravaTema(tema string, diz func(string)) {
	if energiaBaixa() {
		diz("Visual não gravado: ligue o notebook na tomada e tente de novo")
		return
	}
	h, _ := trava(travaGravando)
	defer windows.CloseHandle(h)
	b, err := leTema(tema)
	gravadas := []Gravada{}
	if err == nil && tema == temaAtual {
		b, gravadas, err = temaComImagens(b, a.dir, a.cfg.Le().Imagens)
	}
	if err != nil {
		diz("O visual não foi gravado: " + err.Error())
		return
	}
	acordado := kernel.NewProc("SetThreadExecutionState")
	const continuo, sistema = 0x80000000, 1
	runtime.LockOSThread() // o pedido vale por thread
	defer runtime.UnlockOSThread()
	acordado.Call(continuo | sistema)
	defer acordado.Call(continuo)

	// Uma gravação interrompida deixa a tela sem visual, então vale insistir.
	// Se a anterior chegou ao fim, a tela informa isso e nada é regravado.
	for i := range 3 {
		if i > 0 {
			time.Sleep(5 * time.Second)
		}
		if err = a.umaGravacao(b, diz); err == nil {
			break
		}
		log.Printf("gravação do visual, tentativa %d: %v", i+1, err)
	}
	if err != nil {
		diz("O visual não foi gravado: " + err.Error())
		a.mu.Lock()
		a.pausado = true // não escreve em uma tela em estado desconhecido
		a.mu.Unlock()
		return
	}
	a.cfg.Muda(func(c *Config) { c.trocaTema(tema); c.Gravadas = gravadas })
	a.temaMudou()
	diz("Visual gravado; esperando a minitela reiniciar")
	time.Sleep(5 * time.Second)
}

func (a *app) umaGravacao(b []byte, diz func(string)) error {
	n, err := achaPorta()
	if err != nil {
		return err
	}
	s, err := abrePorta(n)
	if err != nil {
		return err
	}
	t := proto.Nova(s)
	defer t.Fecha()
	diz("Gravando o visual: preparando a minitela")
	ultimo := -1
	return t.GravaTema(b, func(p int) {
		if p/10 != ultimo {
			ultimo = p / 10
			diz(fmt.Sprintf("Gravando o visual: %d%%", p))
		}
	})
}
