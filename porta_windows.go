package main

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	errSemTela = errors.New("minitela não encontrada no USB")
	errOcupada = errors.New("porta ocupada: feche o app oficial da minitela")
)

// achaPorta procura só o USB 0324:0324, para nunca escrever em outro aparelho.
func achaPorta() (string, error) {
	vivas := map[string]bool{}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DEVICEMAP\SERIALCOMM`, registry.QUERY_VALUE); err == nil {
		nomes, _ := k.ReadValueNames(-1)
		for _, n := range nomes {
			if v, _, err := k.GetStringValue(n); err == nil {
				vivas[strings.ToUpper(v)] = true
			}
		}
		k.Close()
	}
	const usb = `SYSTEM\CurrentControlSet\Enum\USB`
	raiz, err := registry.OpenKey(registry.LOCAL_MACHINE, usb, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return "", err
	}
	defer raiz.Close()
	ids, _ := raiz.ReadSubKeyNames(-1)
	for _, id := range ids {
		if !strings.HasPrefix(strings.ToUpper(id), "VID_0324&PID_0324") {
			continue
		}
		k, err := registry.OpenKey(raiz, id, registry.ENUMERATE_SUB_KEYS)
		if err != nil {
			continue
		}
		inst, _ := k.ReadSubKeyNames(-1)
		k.Close()
		for _, i := range inst {
			p, err := registry.OpenKey(raiz, id+`\`+i+`\Device Parameters`, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			nome, _, err := p.GetStringValue("PortName")
			p.Close()
			if err == nil && vivas[strings.ToUpper(nome)] {
				return nome, nil
			}
		}
	}
	return "", errSemTela
}

type serial struct{ h windows.Handle }

func abrePorta(nome string) (*serial, error) {
	p, err := windows.UTF16PtrFromString(`\\.\` + nome)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
			return nil, errOcupada
		}
		return nil, fmt.Errorf("abrir %s: %w", nome, err)
	}
	var d windows.DCB
	if err = windows.GetCommState(h, &d); err == nil {
		d.BaudRate, d.ByteSize, d.Parity, d.StopBits = 115200, 8, 0, 0
		d.Flags = 1 | 1<<4 | 1<<12 // binário, DTR e RTS ligados, sem controle de fluxo
		if err = windows.SetCommState(h, &d); err == nil {
			// Leitura volta na hora com o que houver.
			err = windows.SetCommTimeouts(h, &windows.CommTimeouts{ReadIntervalTimeout: 0xFFFFFFFF, WriteTotalTimeoutConstant: 2000})
		}
	}
	if err != nil {
		windows.CloseHandle(h)
		return nil, fmt.Errorf("configurar %s: %w", nome, err)
	}
	time.Sleep(1300 * time.Millisecond) // a tela reinicia quando a porta abre
	return &serial{h}, nil
}

func (s *serial) Read(p []byte) (int, error) {
	var n uint32
	err := windows.ReadFile(s.h, p, &n, nil)
	return int(n), err
}

func (s *serial) Write(p []byte) (int, error) {
	var n uint32
	err := windows.WriteFile(s.h, p, &n, nil)
	if err == nil && int(n) != len(p) {
		err = errors.New("escrita incompleta na porta")
	}
	return int(n), err
}

func (s *serial) Close() error { return windows.CloseHandle(s.h) }
