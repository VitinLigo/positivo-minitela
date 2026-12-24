package main

import (
	"math"
	"testing"
	"time"

	"minitela/proto"
)

func TestEspectro(t *testing.T) {
	som := func(f, volume float64) [proto.NBarras]uint32 {
		s := &espectro{}
		a := make([]float64, janela)
		for i := range a {
			a[i] = volume * math.Sin(2*math.Pi*f*float64(i)/48000)
		}
		s.Junta(a, 48000)
		return s.Barras(time.Now())
	}
	maior := func(b [proto.NBarras]uint32) (m int) {
		for i := range b {
			if b[i] > b[m] {
				m = i
			}
		}
		return
	}
	if g, a := maior(som(100, 0.5)), maior(som(8000, 0.5)); g > 3 || a < 12 {
		t.Errorf("grave na barra %d, agudo na barra %d", g, a)
	}
	if b := som(1000, 0.01); b[maior(b)] < proto.MaxBarra/2 {
		t.Errorf("volume baixo quase não mexe: %v", b)
	}
	if b := som(1000, 0); b[maior(b)] != 0 {
		t.Errorf("silêncio não zerou: %v", b)
	}
	s := &espectro{}
	d := time.Now()
	if s.Barras(d) == s.Barras(d.Add(400*time.Millisecond)) {
		t.Error("sem captura, as barras ficaram paradas")
	}
}
