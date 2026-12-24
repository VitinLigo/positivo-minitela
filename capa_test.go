package main

import (
	"testing"

	"minitela/proto"
)

func lisa(r, g, b byte) []byte {
	px := make([]byte, ladoCapa*ladoCapa*3)
	for i := 0; i < len(px); i += 3 {
		px[i], px[i+1], px[i+2] = b, g, r
	}
	return px
}

func TestCoresCapa(t *testing.T) {
	for _, c := range []struct {
		nome string
		px   []byte
		tom  int
	}{
		{"vermelha", lisa(230, 20, 20), 0}, {"verde", lisa(20, 220, 20), 5}, {"azul", lisa(20, 20, 220), 11},
		{"cinza", lisa(120, 120, 120), tomBranco}, {"preta", lisa(0, 0, 0), tomBranco}, {"rosa clara", lisa(255, 190, 190), 16},
	} {
		m, tom := CoresCapa(c.px, 4, 1, 25), TomCapa(c.px)
		if tom != c.tom {
			t.Errorf("%s: tom %d, queria %d", c.nome, tom, c.tom)
		}
		for _, v := range m {
			if v != m[0] || v >= proto.NCores || len(m) != 81 {
				t.Errorf("%s: malha %v", c.nome, m)
				break
			}
		}
	}
	if m := CoresCapa(lisa(230, 20, 20), 3, 1, 0); len(m) != 25 || m[0]/25 < 3 || m[0]%25 != 0 {
		t.Errorf("vermelho virou %d", m[0])
	}
	// Metade azul em cima, metade laranja embaixo: menos desfoque, mais contraste.
	px := append(lisa(10, 30, 200)[:ladoCapa*ladoCapa*3/2], lisa(250, 140, 0)[:ladoCapa*ladoCapa*3/2]...)
	azul := func(desfoque, linha int) float64 {
		return corCapa(4, CoresCapa(px, 4, 1, desfoque)[linha*9+4])[2]
	}
	if azul(0, 0) < 80 || azul(0, 8) > 60 || azul(0, 3) <= azul(100, 3) {
		t.Error("a malha não segue a capa", azul(0, 0), azul(0, 8), azul(0, 3), azul(100, 3))
	}
	for i := range uint32(proto.NCores) {
		if indice(4, corCapa(4, i)) != i {
			t.Error("a paleta tem cor repetida", i)
		}
	}
	if c := TomRGB(0); c.R != 255 || c.G != 82 || c.B != 82 {
		t.Errorf("tom 0: %v", c)
	}
}
