package main

import (
	"log"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// O botão da minitela chega ao Windows como F19 (ou F16, em outro modelo da linha).
var teclasMinitela = map[uintptr]string{0x82: "F19", 0x7F: "F16"}

// segurar é quanto tempo o botão precisa ficar apertado para abrir a janela.
const segurar = 600 * time.Millisecond

// ouveBotao pede ao Windows só essas duas teclas; o resto do teclado não passa por aqui.
// Um toque chama aperto; manter pressionado chama segura.
func ouveBotao(aperto, segura func()) {
	runtime.LockOSThread()
	u := windows.NewLazySystemDLL("user32.dll")
	registra, espera := u.NewProc("RegisterHotKey"), u.NewProc("GetMessageW")
	for vk, n := range teclasMinitela {
		const semRepetir = 0x4000
		if r, _, err := registra.Call(0, vk, semRepetir, vk); r == 0 {
			log.Printf("botão da minitela (%s): %v", n, err)
		}
	}
	var m struct {
		janela    uintptr
		msg       uint32
		w, l      uintptr
		hora      uint32
		x, y      int32
		reservado uint32
	}
	estado := u.NewProc("GetAsyncKeyState")
	apertado := func(vk uintptr) bool {
		r, _, _ := estado.Call(vk)
		return r&0x8000 != 0
	}
	avisos := 6 // só os primeiros toques vão para o registro
	for {
		if r, _, _ := espera.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			return
		}
		if m.msg == 0x0312 { // WM_HOTKEY
			ini := time.Now()
			for apertado(m.w) && time.Since(ini) < segurar {
				time.Sleep(10 * time.Millisecond)
			}
			d := time.Since(ini)
			if avisos > 0 {
				avisos--
				log.Printf("botão da minitela (%s): %d ms", teclasMinitela[m.w], d.Milliseconds())
			}
			if d < segurar {
				aperto()
				continue
			}
			segura()
			for apertado(m.w) && time.Since(ini) < 10*time.Second {
				time.Sleep(20 * time.Millisecond)
			}
		}
	}
}
