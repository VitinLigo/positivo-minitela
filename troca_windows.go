package main

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const travaGravando = "MinhaMinitelaR15MGravando"

func trava(nome string) (windows.Handle, bool) {
	p, _ := windows.UTF16PtrFromString(nome)
	h, err := windows.CreateMutex(nil, false, p)
	return h, err != windows.ERROR_ALREADY_EXISTS
}

func nossoPrograma(exe string) bool {
	return strings.HasPrefix(exe, "LigoMinitela") || strings.HasPrefix(exe, "PositivoMinitela") || strings.HasPrefix(exe, "MinhaMinitela")
}

// fechaOutraVersao encerra uma cópia deste programa que esteja aberta na mesma
// pasta com outro nome de arquivo. Nunca interrompe a gravação de um visual.
func fechaOutraVersao() bool {
	h, livre := trava(travaGravando)
	windows.CloseHandle(h)
	eu, err := os.Executable()
	if !livre || err != nil {
		return false
	}
	lista, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(lista)
	fechou := false
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(lista, &e); err == nil; err = windows.Process32Next(lista, &e) {
		if e.ProcessID == uint32(os.Getpid()) || !nossoPrograma(windows.UTF16ToString(e.ExeFile[:])) {
			continue
		}
		p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, e.ProcessID)
		if err != nil {
			continue
		}
		buf := make([]uint16, 1024)
		n := uint32(len(buf))
		if windows.QueryFullProcessImageName(p, 0, &buf[0], &n) == nil {
			outro := windows.UTF16ToString(buf[:n])
			if !strings.EqualFold(outro, eu) && strings.EqualFold(filepath.Dir(outro), filepath.Dir(eu)) && windows.TerminateProcess(p, 0) == nil {
				windows.WaitForSingleObject(p, 5000)
				fechou = true
			}
		}
		windows.CloseHandle(p)
	}
	if fechou {
		time.Sleep(time.Second)
		log.Print("a versão anterior foi fechada")
	}
	return fechou
}
