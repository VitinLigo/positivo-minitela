package main

import (
	"math"
	"math/cmplx"
	"sync"
	"time"

	"minitela/proto"
)

const janela = 2048 // amostras por análise

// espectro transforma o som que o computador está tocando na altura das barrinhas.
// O som é usado só na hora: nada é gravado nem enviado.
type espectro struct {
	mu    sync.Mutex
	fita  [janela]float64
	pos   int
	taxa  float64
	pico  float64
	nivel [proto.NBarras]float64
	vivo  time.Time // última vez que chegou som do sistema
}

func (s *espectro) Junta(amostras []float64, taxa float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.taxa, s.vivo = taxa, time.Now()
	for _, a := range amostras {
		s.fita[s.pos] = a
		s.pos = (s.pos + 1) % janela
	}
}

// Barras devolve as alturas de agora. Sem captura de som, faz um movimento simples.
func (s *espectro) Barras(agora time.Time) [proto.NBarras]uint32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	var alvo [proto.NBarras]float64
	if agora.Sub(s.vivo) < 500*time.Millisecond && s.taxa > 0 {
		alvo = s.bandas()
	} else {
		t := float64(agora.UnixMilli()) / 1000
		for i := range alvo {
			x := float64(i)
			alvo[i] = 0.5 + 0.28*math.Sin(t*5.1+x*0.9) + 0.2*math.Sin(t*8.3-x*1.7)
		}
	}
	var out [proto.NBarras]uint32
	for i, a := range alvo {
		// Sobe rápido e desce devagar, como um medidor de som.
		s.nivel[i] = max(a, s.nivel[i]*0.72)
		out[i] = uint32(math.Round(min(max(s.nivel[i], 0), 1) * proto.MaxBarra))
	}
	return out
}

func (s *espectro) bandas() (r [proto.NBarras]float64) {
	x := make([]complex128, janela)
	for i := range x {
		h := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/janela)
		x[i] = complex(s.fita[(s.pos+i)%janela]*h, 0)
	}
	fft(x)
	const grave, agudo = 60.0, 12000.0
	maior := 0.0
	for b := range r {
		f0 := grave * math.Pow(agudo/grave, float64(b)/proto.NBarras)
		f1 := grave * math.Pow(agudo/grave, float64(b+1)/proto.NBarras)
		i0 := max(1, int(f0*janela/s.taxa))
		i1 := min(janela/2, max(i0+1, int(f1*janela/s.taxa)))
		for i := i0; i < i1; i++ {
			r[b] = max(r[b], cmplx.Abs(x[i]))
		}
		r[b] *= math.Sqrt(f0 / grave) // os agudos têm menos energia
		maior = max(maior, r[b])
	}
	// O pico se ajusta sozinho, para funcionar com volume baixo ou alto.
	s.pico = max(maior, s.pico*0.985, 0.02)
	for b := range r {
		db := 20 * math.Log10(r[b]/s.pico+1e-9)
		r[b] = min(max(1+db/36, 0), 1)
	}
	return r
}

func fft(x []complex128) {
	n := len(x)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}
	for t := 2; t <= n; t <<= 1 {
		w := cmplx.Rect(1, -2*math.Pi/float64(t))
		for i := 0; i < n; i += t {
			f := complex(1, 0)
			for k := i; k < i+t/2; k++ {
				a, b := x[k], x[k+t/2]*f
				x[k], x[k+t/2] = a+b, a-b
				f *= w
			}
		}
	}
}

// Alturas devolve a última leitura das barrinhas, para a prévia na janela.
func (s *espectro) Alturas() (r [proto.NBarras]float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, v := range s.nivel {
		r[i] = math.Round(v*proto.MaxBarra*10) / 10
	}
	return r
}

// Baixa faz as barrinhas descerem aos poucos quando a música para.
func (s *espectro) Baixa() (r [proto.NBarras]uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.nivel {
		if s.nivel[i] *= .72; s.nivel[i] < .05 {
			s.nivel[i] = 0
		}
		r[i] = uint32(math.Round(min(max(s.nivel[i], 0), 1) * proto.MaxBarra))
	}
	return
}
