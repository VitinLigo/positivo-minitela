package main

import (
	"log"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// vigiaAusencia apaga a minitela quando a pessoa bloqueia, suspende ou desliga o
// computador, ou fica muito tempo sem usá-lo, e acende de novo na volta.
func (a *app) vigiaAusencia() {
	go a.vigiaOcioso()
	runtime.LockOSThread()
	const (
		msgFimPergunta = 0x0011 // WM_QUERYENDSESSION
		msgFim         = 0x0016 // WM_ENDSESSION
		msgEnergia     = 0x0218 // WM_POWERBROADCAST
		msgSessao      = 0x02B1 // WM_WTSSESSION_CHANGE
	)
	padrao := user32.NewProc("DefWindowProcW")
	trata := syscall.NewCallback(func(h, msg, w, l uintptr) uintptr {
		switch uint32(msg) {
		case msgFimPergunta:
			return 1
		case msgFim:
			if w != 0 {
				a.sai("desligando")
				a.esperaApagar()
			}
			return 0
		case msgEnergia:
			switch w {
			case 4: // vai suspender
				a.sai("suspenso")
				a.esperaApagar()
			case 7, 18: // voltou
				a.volta("suspenso")
			}
			return 1
		case msgSessao:
			switch w {
			case 7:
				a.sai("bloqueado")
			case 8:
				a.volta("bloqueado")
				a.volta("suspenso")
			}
			return 0
		}
		r, _, _ := padrao.Call(h, msg, w, l)
		return r
	})
	classe, _ := windows.UTF16PtrFromString("PositivoMinitelaAusencia")
	k := struct {
		tam, estilo              uint32
		trata                    uintptr
		extraClasse, extraJanela int32
		modulo, icone, seta, fun uintptr
		menu, nome               *uint16
		iconeMenor               uintptr
	}{trata: trata, nome: classe}
	k.tam = uint32(unsafe.Sizeof(k))
	if r, _, err := user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&k))); r == 0 {
		log.Printf("ausência: %v", err)
		return
	}
	// Uma janela comum que nunca aparece: as só de mensagens não recebem estes avisos.
	h, _, err := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(classe)), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	if h == 0 {
		log.Printf("ausência: %v", err)
		return
	}
	windows.NewLazySystemDLL("wtsapi32.dll").NewProc("WTSRegisterSessionNotification").Call(h, 0)
	var m struct {
		janela uintptr
		msg    uint32
		w, l   uintptr
		hora   uint32
		x, y   int32
		_      uint32
	}
	pega, despacha := user32.NewProc("GetMessageW"), user32.NewProc("DispatchMessageW")
	for {
		if r, _, _ := pega.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			return
		}
		despacha.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (a *app) vigiaOcioso() {
	for ; ; time.Sleep(time.Second) {
		a.mu.Lock()
		tocando := a.estado.Musica.Tocando
		a.mu.Unlock()
		if c := a.cfg.Le(); c.MinutosSemUso > 0 && !tocando && !telaEmUso() && semUso() >= time.Duration(c.MinutosSemUso)*time.Minute {
			a.sai("sem uso")
		} else {
			a.volta("sem uso")
		}
	}
}

// semUso diz há quanto tempo ninguém mexe no teclado nem no mouse.
func semUso() time.Duration {
	var u struct{ tam, quando uint32 }
	u.tam = uint32(unsafe.Sizeof(u))
	if r, _, _ := user32.NewProc("GetLastInputInfo").Call(uintptr(unsafe.Pointer(&u))); r == 0 {
		return 0
	}
	agora, _, _ := kernel.NewProc("GetTickCount").Call()
	return time.Duration(uint32(agora)-u.quando) * time.Millisecond
}

// telaEmUso diz se algum programa pede a tela acesa, como um vídeo ou uma chamada.
func telaEmUso() bool {
	var estado uint32
	r, _, _ := windows.NewLazySystemDLL("powrprof.dll").NewProc("CallNtPowerInformation").Call(16, 0, 0, uintptr(unsafe.Pointer(&estado)), 4)
	return r == 0 && estado&2 != 0
}

func (a *app) sai(motivo string) {
	if a.cfg.Le().ApagaFora && a.fora.muda(motivo, true) {
		a.cutuca()
	}
}

func (a *app) volta(motivo string) {
	if a.fora.muda(motivo, false) {
		a.cutuca()
	}
}

// esperaApagar segura o desligamento por um instante, até a tela escurecer.
func (a *app) esperaApagar() {
	for fim := time.Now().Add(1500 * time.Millisecond); time.Now().Before(fim) && !a.fora.Escura(); {
		time.Sleep(20 * time.Millisecond)
	}
}
