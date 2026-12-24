package proto

import (
	"slices"
	"testing"
)

func TestBarras(t *testing.T) {
	q := QuadroBarras([NBarras]uint32{0: 5, 15: 99}, 2)
	r := (&Leitor{}).Junta(q)
	if len(r) != 1 || r[0].Cmd != 0x90 || len(r[0].Conteudo) != 1+6*NBarras || r[0].Conteudo[0] != 0x8F {
		t.Fatalf("% x", q)
	}
	if c := r[0].Conteudo; c[6] != 31 || c[len(c)-1] != 38 {
		t.Errorf("valores errados: % x", c)
	}
	vistos := map[Reg]bool{}
	for _, b := range slices.Concat(barras[:], capa3[:], capa4[:], []Reg{Fila1, Fila1 + 8, Nome1, Nome1 + 2, NomeArtista, Grau1, Grau1 + 2}) {
		_, a := oficial[b]
		_, p := proprio[b]
		if _, n := proprio3[b]; n || a || p || vistos[b] {
			t.Errorf("registrador %d repetido", b)
		}
		vistos[b] = true
	}
}
