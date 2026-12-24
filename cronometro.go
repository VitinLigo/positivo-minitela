package main

import (
	"sync"
	"time"
)

// cronometro conta para cima ou, com um alvo, de trás para a frente.
type cronometro struct {
	mu      sync.Mutex
	alvo    time.Duration // 0 = contar para cima
	juntado time.Duration
	desde   time.Time // zero = parado
	avisou  bool
}

type vistaCrono struct {
	Alvo    int  `json:"alvo"`  // segundos
	Conta   int  `json:"conta"` // segundos a mostrar
	Andando bool `json:"andando"`
	Acabou  bool `json:"acabou"`
}

func (c *cronometro) passado(agora time.Time) time.Duration {
	if c.desde.IsZero() {
		return c.juntado
	}
	return c.juntado + agora.Sub(c.desde)
}

func (c *cronometro) Vista(agora time.Time) vistaCrono {
	c.mu.Lock()
	defer c.mu.Unlock()
	p := c.passado(agora)
	v := vistaCrono{Alvo: int(c.alvo / time.Second), Andando: !c.desde.IsZero()}
	if c.alvo == 0 {
		v.Conta = int(p / time.Second)
		return v
	}
	falta := c.alvo - p
	if falta <= 0 {
		v.Acabou, v.Andando = true, false
		return v
	}
	v.Conta = int((falta + time.Second - 1) / time.Second) // só mostra zero no fim
	return v
}

// Alterna começa, pausa ou, depois do fim, recomeça.
func (c *cronometro) Alterna(agora time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case c.alvo > 0 && c.passado(agora) >= c.alvo:
		c.juntado, c.desde, c.avisou = 0, agora, false
	case c.desde.IsZero():
		c.desde = agora
	default:
		c.juntado, c.desde = c.passado(agora), time.Time{}
	}
}

// Prepara zera e escolhe o tempo.
func (c *cronometro) Prepara(alvo time.Duration) {
	c.mu.Lock()
	c.alvo, c.juntado, c.desde, c.avisou = min(max(alvo, 0), 99*time.Minute), 0, time.Time{}, false
	c.mu.Unlock()
}

// Toca devolve verdadeiro uma vez só, quando o tempo acaba.
func (c *cronometro) Toca(agora time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.avisou || c.alvo == 0 || c.desde.IsZero() || c.passado(agora) < c.alvo {
		return false
	}
	c.avisou, c.juntado, c.desde = true, c.alvo, time.Time{}
	return true
}
