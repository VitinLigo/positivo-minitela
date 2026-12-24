package main

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
)

var (
	user32         = windows.NewLazySystemDLL("user32.dll")
	eventoAbrir, _ = windows.UTF16PtrFromString("MinhaMinitelaR15MAbrir")
)

// A janela roda em um processo à parte: fechar a janela não mexe na minitela.
type janelaConfig struct {
	mu  sync.Mutex
	cmd *exec.Cmd
	url string
}

func (j *janelaConfig) abre() {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.cmd != nil {
		t, _ := windows.UTF16PtrFromString(titulo)
		if h, _, _ := user32.NewProc("FindWindowW").Call(0, uintptr(unsafe.Pointer(t))); h != 0 {
			user32.NewProc("ShowWindow").Call(h, 9)
			user32.NewProc("SetForegroundWindow").Call(h)
		}
		return
	}
	eu, err := os.Executable()
	if err != nil {
		return
	}
	c := exec.Command(eu, "--janela")
	c.Env = append(os.Environ(), "MINITELA_URL="+j.url)
	if err := c.Start(); err != nil {
		log.Printf("janela: %v", err)
		return
	}
	j.cmd = c
	go func() {
		err := c.Wait()
		j.mu.Lock()
		j.cmd = nil
		j.mu.Unlock()
		if err != nil {
			// Sem o componente WebView2, a mesma tela abre no navegador.
			log.Printf("janela: %v; abrindo no navegador", err)
			u, _ := windows.UTF16PtrFromString(j.url)
			windows.ShellExecute(0, nil, u, nil, nil, windows.SW_SHOWNORMAL)
		}
	}()
}

func (j *janelaConfig) fecha() {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.cmd != nil {
		j.cmd.Process.Kill()
	}
}

func mostraJanela() {
	runtime.LockOSThread()
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		DataPath:      filepath.Join(os.Getenv("LOCALAPPDATA"), "PositivoMinitela", "janela"),
		AutoFocus:     true,
		WindowOptions: webview2.WindowOptions{Title: titulo, Width: 980, Height: 720, IconId: 1, Center: true},
	})
	if w == nil {
		os.Exit(3)
	}
	defer w.Destroy()
	w.SetSize(780, 560, webview2.HintMin)
	w.Navigate(os.Getenv("MINITELA_URL"))
	w.Run()
}

// chamaAberto pede para a cópia que já está rodando mostrar a janela.
func chamaAberto() {
	if h, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, eventoAbrir); err == nil {
		windows.SetEvent(h)
		windows.CloseHandle(h)
	}
}

func ouveChamado(abre func()) {
	h, err := windows.CreateEvent(nil, 0, 0, eventoAbrir)
	if err != nil && err != syscall.Errno(windows.ERROR_ALREADY_EXISTS) {
		return
	}
	for {
		if r, err := windows.WaitForSingleObject(h, windows.INFINITE); err != nil || r != windows.WAIT_OBJECT_0 {
			return
		}
		abre()
	}
}
