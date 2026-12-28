package main

import (
	_ "embed"
	"encoding/json"
	"image/color"
	"math"

	"minitela/proto"
)

const ladoCapa = 32 // o leitor de música entrega a capa reduzida a 32x32, em BGR

// A capa desfocada é uma malha de cores: 5x5 em cinco níveis por canal na
// terceira versão do visual, e 9x9 em uma paleta própria a partir da quarta.
var (
	niveis3 = [5]float64{0, 24, 56, 98, 150}
	//go:embed tema/paleta.json
	paletaJSON []byte
	//go:embed tema/paleta5.json
	paleta5JSON []byte
	paletas     = map[int]paleta{4: lePaleta(paletaJSON, proto.NCores), 5: lePaleta(paleta5JSON, proto.NCores5), 6: lePaleta(paleta5JSON, proto.NCores5)}
	// Sem capa, um degradê discreto de cinza para preto.
	capaPadrao = [2][3]float64{{52, 52, 62}, {4, 4, 6}}
)

// paleta são as cores gravadas no visual, também em Oklab para comparar.
type paleta struct{ rgb, lab [][3]float64 }

func lePaleta(b []byte, n int) (p paleta) {
	if err := json.Unmarshal(b, &p.rgb); err != nil || len(p.rgb) != n {
		panic("paleta da capa inválida")
	}
	for _, c := range p.rgb {
		p.lab = append(p.lab, lab(c))
	}
	return
}

const tomBranco = proto.NTons - 1

// TomRGB repete as cores de destaque gravadas no visual (ver tema/tema.py).
func TomRGB(t int) color.RGBA {
	switch {
	case t < 16:
		return hsv(float64(t)/16, .68)
	case t < 24:
		return hsv(float64(t-16)/8, .32)
	}
	return color.RGBA{255, 255, 255, 255}
}

func hsv(h, s float64) color.RGBA {
	c := func(n float64) uint8 {
		k := math.Mod(n+h*6, 6)
		return uint8(math.Round(255 * (1 - s*max(0, min(k, 4-k, 1)))))
	}
	return color.RGBA{c(5), c(3), c(1), 255}
}

// lab leva a cor para o espaço Oklab, onde distância é diferença percebida.
func lab(c [3]float64) [3]float64 {
	for i, v := range c {
		if v /= 255; v <= .04045 {
			c[i] = v / 12.92
		} else {
			c[i] = math.Pow((v+.055)/1.055, 2.4)
		}
	}
	l := math.Cbrt(.4122*c[0] + .5363*c[1] + .0514*c[2])
	m := math.Cbrt(.2119*c[0] + .6807*c[1] + .1074*c[2])
	s := math.Cbrt(.0883*c[0] + .2817*c[1] + .63*c[2])
	return [3]float64{.2105*l + .7936*m - .0041*s, 1.978*l - 2.4286*m + .4506*s, .0259*l + .7828*m - .8087*s}
}

// indice acha a cor gravada no visual mais parecida com c.
func indice(tema int, c [3]float64) (n uint32) {
	if tema < 4 {
		for _, v := range c {
			k := 0
			for i, x := range niveis3 {
				if math.Abs(x-v) < math.Abs(niveis3[k]-v) {
					k = i
				}
			}
			n = n*5 + uint32(k)
		}
		return
	}
	q, menor := lab(c), math.Inf(1)
	for i, p := range paletas[tema].lab {
		if d := (p[0]-q[0])*(p[0]-q[0]) + (p[1]-q[1])*(p[1]-q[1]) + (p[2]-q[2])*(p[2]-q[2]); d < menor {
			n, menor = uint32(i), d
		}
	}
	return
}

// corCapa é o contrário de indice.
func corCapa(tema int, n uint32) [3]float64 {
	if tema < 4 {
		return [3]float64{niveis3[n/25%5], niveis3[n/5%5], niveis3[n%5]}
	}
	p := paletas[tema].rgb
	return p[int(n)%len(p)]
}

// CoresCapa resume a capa nos pontos da malha. brilho vai de 0 a 1 e escurece o
// fundo; desfoque vai de 0 a 100.
func CoresCapa(px []byte, tema int, brilho float64, desfoque int) []uint32 {
	n := 9
	if tema < 4 {
		n = 5
	}
	malha := make([]uint32, n*n)
	sigma := 1.2 + float64(desfoque)/100*4.8
	for i := range malha {
		var soma [3]float64
		if len(px) != ladoCapa*ladoCapa*3 {
			t := float64(i/n) / float64(n-1)
			for c := range soma {
				soma[c] = (capaPadrao[0][c]*(1-t) + capaPadrao[1][c]*t) * brilho
			}
			malha[i] = indice(tema, soma)
			continue
		}
		passo := float64(ladoCapa-1) / float64(n-1)
		cx, cy := float64(i%n)*passo, float64(i/n)*passo
		peso := 0.0
		for p := 0; p < ladoCapa*ladoCapa; p++ {
			dx, dy := float64(p%ladoCapa)-cx, float64(p/ladoCapa)-cy
			w := math.Exp(-(dx*dx + dy*dy) / (2 * sigma * sigma))
			peso += w
			for c := range soma {
				soma[c] += w * float64(px[p*3+2-c])
			}
		}
		for c := range soma {
			soma[c] = math.Pow(soma[c]/peso/255, 1.05) * 150 * brilho
		}
		malha[i] = indice(tema, soma)
	}
	return malha
}

// TomCapa acha a cor que mais aparece, contando mais os pontos coloridos e
// claros do que os cinzas.
func TomCapa(px []byte) int {
	if len(px) != ladoCapa*ladoCapa*3 {
		return tomBranco
	}
	var hist, sat [48]float64
	total := 0.0
	for p := 0; p < len(px); p += 3 {
		b, g, r := float64(px[p])/255, float64(px[p+1])/255, float64(px[p+2])/255
		alto, baixo := max(r, g, b), min(r, g, b)
		if d := alto - baixo; d > 0.12 && alto > 0.15 {
			h := 0.0
			switch alto {
			case r:
				h = math.Mod((g-b)/d+6, 6)
			case g:
				h = (b-r)/d + 2
			default:
				h = (r-g)/d + 4
			}
			k := int(h*8+.5) % 48
			hist[k] += d
			sat[k] += d * d / alto
			total += d
		}
	}
	if total < 0.03*ladoCapa*ladoCapa {
		return tomBranco // capa em preto e branco
	}
	melhor, valor := 0, 0.0
	for k := range hist {
		v := 0.0
		for d, w := range [5]float64{.4, .8, 1, .8, .4} {
			v += w * hist[(k+d+46)%48]
		}
		if v > valor {
			melhor, valor = k, v
		}
	}
	if s := sat[melhor] / max(hist[melhor], 1e-9); hist[melhor] > 0 && s < 0.35 {
		return 16 + (melhor+3)/6%8
	}
	return (melhor + 1) / 3 % 16
}
