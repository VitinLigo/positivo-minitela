package proto

import (
	"encoding/binary"
	"errors"
	"image"
	"math"
)

// As figuras das imagens têm 160x160 na memória e a tela as mostra com 240x240.
const (
	LadoImagem  = 160
	BytesImagem = LadoImagem * LadoImagem // um byte por ponto, em blocos de 4x4
)

// LugarImagens acha, no visual, onde começam os pixels das imagens da pessoa.
func LugarImagens(b []byte) (int, error) {
	if err := ConfereTema(b); err != nil {
		return 0, err
	}
	s := int(binary.LittleEndian.Uint32(b))
	lugar, n := 0, 0
	for o := s; o+48 <= len(b); o += 4 {
		// Registro de figura: tamanho de cada uma, endereço, ..., largura e altura.
		if binary.LittleEndian.Uint32(b[o:]) == BytesImagem && binary.LittleEndian.Uint32(b[o+16:]) == LadoImagem<<16|LadoImagem {
			lugar = int(binary.LittleEndian.Uint32(b[o+4:]))
			n++
		}
	}
	if n != 1 || lugar < 16 || lugar+NImagens*BytesImagem > s {
		return 0, errors.New("este visual não tem lugar para imagens")
	}
	return lugar, nil
}

// AcertaSoma refaz a soma do arquivo depois de trocar pixels.
func AcertaSoma(b []byte) {
	binary.LittleEndian.PutUint32(b[4:], xor(b[:4])^xor(b[8:len(b)-4]))
}

func meio(a, b, w int) int { return a + (b-a)*(w+w/8)/16 }

// CodificaImagem escreve a imagem no formato da tela: cada bloco de 4x4 pontos
// guarda duas cores e, para cada ponto, um peso de 0 a 15 entre elas.
// O formato foi documentado em github.com/caio-imperial/minitela-r15 (MIT).
func CodificaImagem(saida []byte, m *image.RGBA) {
	clear(saida)
	for i := range len(saida) / 16 {
		x, y := i%(LadoImagem/4)*4, i/(LadoImagem/4)*4
		var px [16][3]int
		for k := range px {
			c := m.RGBAAt(x+k%4, y+k/4)
			px[k] = [3]int{int(c.R), int(c.G), int(c.B)}
		}
		bloco(saida[i*16:][:16], px)
	}
}

// extremos escolhe as duas cores do bloco: os pontos mais distantes ao longo da
// direção em que as cores mais variam.
func extremos(px [16][3]int) (a, b [3]int) {
	var m [3]float64
	for _, p := range px {
		for c := range m {
			m[c] += float64(p[c]) / 16
		}
	}
	var cov [3][3]float64
	for _, p := range px {
		for i := range 3 {
			for j := range 3 {
				cov[i][j] += (float64(p[i]) - m[i]) * (float64(p[j]) - m[j])
			}
		}
	}
	d := [3]float64{1, 1.1, .9}
	for range 8 {
		var n [3]float64
		maior := 0.0
		for i := range 3 {
			for j := range 3 {
				n[i] += cov[i][j] * d[j]
			}
			maior = max(maior, math.Abs(n[i]))
		}
		if maior == 0 {
			break
		}
		for i := range 3 {
			d[i] = n[i] / maior
		}
	}
	norma := d[0]*d[0] + d[1]*d[1] + d[2]*d[2]
	menor, maior := math.Inf(1), math.Inf(-1)
	for _, p := range px {
		t := 0.0
		for c := range 3 {
			t += (float64(p[c]) - m[c]) * d[c]
		}
		menor, maior = min(menor, t/norma), max(maior, t/norma)
	}
	for c := range 3 {
		a[c] = int(math.Round(min(max(m[c]+menor*d[c], 0), 255)))
		b[c] = int(math.Round(min(max(m[c]+maior*d[c], 0), 255)))
	}
	return
}

func bloco(saida []byte, px [16][3]int) {
	a, b := extremos(px)
	pesos := func(a, b [3]int) (w [16]int, erro int) {
		for k, p := range px {
			limite := 16
			if k == 15 {
				limite = 8 // o último peso só tem 3 bits
			}
			melhor := math.MaxInt
			for v := range limite {
				e := 0
				for c := range 3 {
					d := meio(a[c], b[c], v) - p[c]
					e += d * d
				}
				if e < melhor {
					melhor, w[k] = e, v
				}
			}
			erro += melhor
		}
		return
	}
	w, e := pesos(a, b)
	if w2, e2 := pesos(b, a); e2 < e {
		a, b, w = b, a, w2
	}
	pos := 1 // os dados começam no segundo bit do bloco; o primeiro fica em zero
	poe := func(v, n int) {
		for k := range n {
			if v>>k&1 == 1 {
				saida[pos>>3] |= 1 << (pos & 7)
			}
			pos++
		}
	}
	for c := range 3 {
		poe(a[c], 8)
		poe(b[c], 8)
	}
	poe(255, 8)
	poe(255, 8)
	for k, v := range w {
		if k == 15 {
			poe(v, 3)
		} else {
			poe(v, 4)
		}
	}
}
