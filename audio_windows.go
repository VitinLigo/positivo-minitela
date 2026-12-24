package main

import (
	"fmt"
	"log"
	"math"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ole32     = windows.NewLazySystemDLL("ole32.dll")
	clsEnum   = windows.GUID{Data1: 0xBCDE0395, Data2: 0xE52F, Data3: 0x467C, Data4: [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	iidEnum   = windows.GUID{Data1: 0xA95664D2, Data2: 0x9614, Data3: 0x4F35, Data4: [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}}
	iidClient = windows.GUID{Data1: 0x1CB9AD4C, Data2: 0xDBFA, Data3: 0x4C32, Data4: [8]byte{0xB1, 0x78, 0xC2, 0xF5, 0x68, 0xA7, 0x03, 0xB2}}
	iidCapt   = windows.GUID{Data1: 0xC8ADBD64, Data2: 0xE71E, Data3: 0x48A0, Data4: [8]byte{0xA4, 0xDE, 0x18, 0x5C, 0x39, 0x5C, 0xD3, 0x17}}
	iidFloat  = windows.GUID{Data1: 3, Data3: 0x10, Data4: [8]byte{0x80, 0, 0, 0xAA, 0, 0x38, 0x9B, 0x71}}
)

type objCOM struct{ v *[16]uintptr }

func (o *objCOM) chama(m int, args ...uintptr) error {
	r, _, _ := syscall.SyscallN(o.v[m], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	if int32(r) < 0 {
		return fmt.Errorf("áudio %d: %#x", m, uint32(r))
	}
	return nil
}

func (o *objCOM) solta() { syscall.SyscallN(o.v[2], uintptr(unsafe.Pointer(o))) }

type formato struct {
	tag, canais    uint16
	taxa, bps      uint32
	bloco, bits    uint16
	extra, validos uint16
	mascara        uint32
	sub            windows.GUID
}

var captouSom bool

// escuta lê o som que sai do computador enquanto quer() for verdadeiro.
func escuta(s *espectro, quer func() bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED)
	defer windows.CoUninitialize()
	ultimo := ""
	for {
		if quer() {
			if err := capta(s, quer); err != nil && err.Error() != ultimo {
				ultimo = err.Error()
				log.Printf("som para as barrinhas: %v", err)
			}
		}
		time.Sleep(time.Second)
	}
}

func capta(s *espectro, quer func() bool) error {
	var enum, disp, cli, cap *objCOM
	r, _, _ := ole32.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(&clsEnum)), 0, 23, uintptr(unsafe.Pointer(&iidEnum)), uintptr(unsafe.Pointer(&enum)))
	if int32(r) < 0 || enum == nil {
		return fmt.Errorf("áudio: %#x", uint32(r))
	}
	defer enum.solta()
	if err := enum.chama(4, 0, 0, uintptr(unsafe.Pointer(&disp))); err != nil {
		return err
	}
	defer disp.solta()
	if err := disp.chama(3, uintptr(unsafe.Pointer(&iidClient)), 23, 0, uintptr(unsafe.Pointer(&cli))); err != nil {
		return err
	}
	defer cli.solta()
	var f *formato
	if err := cli.chama(8, uintptr(unsafe.Pointer(&f))); err != nil {
		return err
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(f))
	if f.bits != 32 || f.canais == 0 || !(f.tag == 3 || f.tag == 0xFFFE && f.sub == iidFloat) {
		return fmt.Errorf("formato de áudio %d/%d não suportado", f.tag, f.bits)
	}
	const compartilhado, retorno, meioSegundo = 0, 0x20000, 5000000
	if err := cli.chama(3, compartilhado, retorno, meioSegundo, 0, uintptr(unsafe.Pointer(f)), 0); err != nil {
		return err
	}
	if err := cli.chama(14, uintptr(unsafe.Pointer(&iidCapt)), uintptr(unsafe.Pointer(&cap))); err != nil {
		return err
	}
	defer cap.solta()
	if err := cli.chama(10); err != nil {
		return err
	}
	defer cli.chama(11)
	inicio, avisou := time.Now(), captouSom
	for quer() {
		// Reabre de vez em quando, para seguir a troca de fone ou caixa de som.
		if time.Since(inicio) > time.Minute {
			return nil
		}
		for {
			var dados *float32
			var n, marcas uint32
			if err := cap.chama(3, uintptr(unsafe.Pointer(&dados)), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&marcas)), 0, 0); err != nil {
				return err
			}
			if n == 0 {
				break
			}
			mono := make([]float64, n)
			if marcas&2 == 0 && dados != nil { // 2 = silêncio
				c := int(f.canais)
				for i, v := range unsafe.Slice(dados, int(n)*c) {
					if v := float64(v); !math.IsNaN(v) && !math.IsInf(v, 0) {
						mono[i/c] += v / float64(c)
					}
				}
			}
			s.Junta(mono, float64(f.taxa))
			if err := cap.chama(4, uintptr(n)); err != nil {
				return err
			}
		}
		if !avisou && time.Since(inicio) > 3*time.Second {
			avisou, captouSom = true, true
			log.Printf("som para as barrinhas: captado, %d Hz, %d canais, alturas %v", f.taxa, f.canais, s.Barras(time.Now()))
		}
		time.Sleep(20 * time.Millisecond)
	}
	return nil
}
