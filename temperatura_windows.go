package main

import (
	"fmt"
	"log"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// termometro lê as temperaturas que o Windows e o driver da AMD entregam sem
// precisar de administrador. -1 = não disponível.
type termometro struct {
	ctx      uintptr
	adap     int32
	dados    *windows.LazyProc
	zona     uintptr
	consulta uintptr
	avisou   bool
}

type leituraADL struct {
	tam      int32
	sensores [256]struct{ tem, valor int32 }
}

func novoTermometro() *termometro {
	t := &termometro{adap: -1}
	adl := windows.NewLazySystemDLL("atiadlxx.dll")
	if adl.Load() == nil {
		reserva := windows.NewCallback(func(n uintptr) uintptr {
			p, _ := windows.LocalAlloc(windows.LPTR, uint32(n))
			return p
		})
		cria, qtd, dados := adl.NewProc("ADL2_Main_Control_Create"), adl.NewProc("ADL2_Adapter_NumberOfAdapters_Get"), adl.NewProc("ADL2_New_QueryPMLogData_Get")
		if cria.Find() == nil && qtd.Find() == nil && dados.Find() == nil {
			if r, _, _ := cria.Call(reserva, 1, uintptr(unsafe.Pointer(&t.ctx))); int32(r) == 0 {
				var n int32
				qtd.Call(t.ctx, uintptr(unsafe.Pointer(&n)))
				t.dados = dados
				for i := range n {
					if l := t.le(i); l != nil {
						t.adap = i
						break
					}
				}
			}
		}
	}
	if pdh.Load() == nil {
		if r, _, _ := pdh.NewProc("PdhOpenQueryW").Call(0, 0, uintptr(unsafe.Pointer(&t.consulta))); r == 0 {
			c, _ := windows.UTF16PtrFromString(`\Thermal Zone Information(*)\Temperature`)
			if r, _, _ := pdh.NewProc("PdhAddEnglishCounterW").Call(t.consulta, uintptr(unsafe.Pointer(c)), 0, uintptr(unsafe.Pointer(&t.zona))); r != 0 {
				t.zona = 0
			}
		}
	}
	return t
}

func (t *termometro) le(i int32) *leituraADL {
	l := &leituraADL{}
	if r, _, _ := t.dados.Call(t.ctx, uintptr(i), uintptr(unsafe.Pointer(l))); int32(r) != 0 {
		return nil
	}
	for _, s := range l.sensores {
		if s.tem != 0 {
			return l
		}
	}
	return nil
}

func graus(v int32) int {
	if v > 1000 { // alguns drivers respondem em milésimos
		v /= 1000
	}
	if v < 5 || v > 120 {
		return -1
	}
	return int(v)
}

// Le devolve a temperatura do processador e a da placa de vídeo.
func (t *termometro) Le() (cpu, gpu int) {
	cpu, gpu = -1, -1
	var diz []string
	if t.adap >= 0 {
		if l := t.le(t.adap); l != nil {
			pega := func(ids ...int) int {
				for _, i := range ids {
					if s := l.sensores[i]; s.tem != 0 && graus(s.valor) > 0 {
						return graus(s.valor)
					}
				}
				return -1
			}
			// Índices do SDK da AMD: 32 CPU, 29 SoC, 28 GFX, 8 borda, 27 ponto quente.
			cpu, gpu = pega(32), pega(28, 8, 27, 29)
			for i, s := range l.sensores {
				if s.tem != 0 && !t.avisou {
					diz = append(diz, fmt.Sprintf("%d=%d", i, s.valor))
				}
			}
		}
	}
	zona := t.zonaTermica()
	if cpu < 0 {
		cpu = zona
	}
	if !t.avisou {
		t.avisou = true
		log.Printf("temperaturas: processador %d, vídeo %d, zona térmica %d; sensores AMD: %s", cpu, gpu, zona, strings.Join(diz, " "))
	}
	return cpu, gpu
}

// zonaTermica usa o sensor que a placa-mãe informa ao Windows, em kelvin.
func (t *termometro) zonaTermica() int {
	if t.zona == 0 {
		return -1
	}
	if r, _, _ := pdh.NewProc("PdhCollectQueryData").Call(t.consulta); r != 0 {
		return -1
	}
	maior := -1
	for _, i := range contadores(t.zona) {
		maior = max(maior, graus(int32(i.valor-273)))
	}
	return maior
}
