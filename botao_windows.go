package main

import (
	"log"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// O botão da minitela chega ao Windows como F19 (ou F16, em outro modelo da linha).
var teclasMinitela = map[uintptr]string{0x82: "F19", 0x7F: "F16"}

// ouveBotao pede ao Windows só essas duas teclas; o resto do teclado não passa por aqui.
func ouveBotao(aperto func()) {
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
	primeiro := true
	for {
		if r, _, _ := espera.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			return
		}
		if m.msg == 0x0312 { // WM_HOTKEY
			if primeiro {
				log.Printf("botão da minitela funcionando (%s)", teclasMinitela[m.w])
				primeiro = false
			}
			aperto()
		}
	}
}
