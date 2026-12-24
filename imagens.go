package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"regexp"

	"minitela/proto"
)

// Imagem é uma figura ou GIF que a pessoa escolheu.
type Imagem struct {
	ID   string `json:"id"`
	Nome string `json:"nome"`
	GIF  bool   `json:"gif"`
}

// Gravada diz em quais figuras do visual uma imagem ficou.
type Gravada struct {
	ID     string `json:"id"`
	Inicio int    `json:"inicio"`
	N      int    `json:"n"`
	Ms     int    `json:"ms"` // tempo de cada quadro
}

const (
	maxImagens   = 12
	maxArquivo   = 25 << 20
	maxPontos    = 40_000_000
	maxQuadros   = 2000
	pastaImagens = "imagens"
)

var idImagem = regexp.MustCompile(`^[0-9a-f]{16}$`)

func arquivoImagem(dir, id string) (string, error) {
	if !idImagem.MatchString(id) {
		return "", errors.New("imagem desconhecida")
	}
	return filepath.Join(dir, pastaImagens, id), nil
}

// guardaImagem confere e salva uma imagem nova.
func guardaImagem(dir, nome string, b []byte) (Imagem, error) {
	_, _, err := quadros(b, 1)
	if err != nil {
		return Imagem{}, err
	}
	_, tipo, _ := image.DecodeConfig(bytes.NewReader(b))
	x := make([]byte, 8)
	if _, err := rand.Read(x); err != nil {
		return Imagem{}, err
	}
	i := Imagem{ID: hex.EncodeToString(x), Nome: corta(nome, 60), GIF: tipo == "gif"}
	p, _ := arquivoImagem(dir, i.ID)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return Imagem{}, err
	}
	return i, os.WriteFile(p, b, 0o600)
}

// reduz corta a imagem em um quadrado central e a deixa com o lado pedido.
func reduz(m image.Image, lado int) *image.RGBA {
	b := m.Bounds()
	l := min(b.Dx(), b.Dy())
	x0, y0 := b.Min.X+(b.Dx()-l)/2, b.Min.Y+(b.Dy()-l)/2
	r := image.NewRGBA(image.Rect(0, 0, lado, lado))
	for y := range lado {
		for x := range lado {
			ax, bx := x*l/lado, max((x+1)*l/lado, x*l/lado+1)
			ay, by := y*l/lado, max((y+1)*l/lado, y*l/lado+1)
			var s [3]uint64
			n := uint64(0)
			for j := ay; j < by; j++ {
				for i := ax; i < bx; i++ {
					// As cores já vêm multiplicadas pela transparência: o vazio fica preto.
					cr, cg, cb, _ := m.At(x0+i, y0+j).RGBA()
					s[0], s[1], s[2], n = s[0]+uint64(cr), s[1]+uint64(cg), s[2]+uint64(cb), n+1
				}
			}
			r.SetRGBA(x, y, color.RGBA{uint8(s[0] / n >> 8), uint8(s[1] / n >> 8), uint8(s[2] / n >> 8), 255})
		}
	}
	return r
}

// quadros devolve até n quadros da imagem, já no tamanho da tela, e o tempo de cada um.
func quadros(b []byte, n int) ([]*image.RGBA, int, error) {
	invalida := errors.New("Não consegui abrir esta imagem. Use GIF, PNG ou JPG.")
	c, tipo, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, 0, invalida
	}
	if c.Width < 1 || c.Height < 1 || c.Width*c.Height > maxPontos {
		return nil, 0, errors.New("Esta imagem é grande demais.")
	}
	const lado = proto.LadoImagem
	if tipo != "gif" {
		m, _, err := image.Decode(bytes.NewReader(b))
		if err != nil {
			return nil, 0, invalida
		}
		return []*image.RGBA{reduz(m, lado)}, 0, nil
	}
	g, err := gif.DecodeAll(bytes.NewReader(b))
	if err != nil || len(g.Image) == 0 {
		return nil, 0, invalida
	}
	if len(g.Image) > maxQuadros || c.Width*c.Height > maxPontos/4 {
		return nil, 0, errors.New("Este GIF é grande demais.")
	}
	fim, total := make([]int, len(g.Image)), 0
	for i := range g.Image {
		d := g.Delay[i] * 10
		if d < 20 {
			d = 100 // o mesmo que os navegadores fazem
		}
		total += d
		fim[i] = total
	}
	n = min(n, len(g.Image))
	tela := image.NewRGBA(image.Rect(0, 0, c.Width, c.Height))
	var r []*image.RGBA
	for i, q := range g.Image {
		var antes *image.RGBA
		if g.Disposal[i] == gif.DisposalPrevious {
			antes = image.NewRGBA(tela.Rect)
			copy(antes.Pix, tela.Pix)
		}
		draw.Draw(tela, q.Bounds(), q, q.Bounds().Min, draw.Over)
		var pronto *image.RGBA
		for len(r) < n && total*(2*len(r)+1)/(2*n) < fim[i] {
			if pronto == nil {
				pronto = reduz(tela, lado)
			}
			r = append(r, pronto)
		}
		switch g.Disposal[i] {
		case gif.DisposalBackground:
			draw.Draw(tela, q.Bounds(), image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			tela = antes
		}
	}
	return r, total / n, nil
}

// reparte dá uma figura a cada foto e divide o resto entre os GIFs.
func reparte(imgs []Imagem) (r []int) {
	gifs := 0
	for _, i := range imgs {
		if i.GIF {
			gifs++
		}
	}
	sobra := proto.NImagens - len(imgs)
	for _, i := range imgs {
		n := 1
		if i.GIF {
			x := sobra / gifs
			n, sobra, gifs = 1+x, sobra-x, gifs-1
		}
		r = append(r, n)
	}
	return
}

// temaComImagens põe as imagens da pessoa nas figuras reservadas do visual. Só os
// pixels mudam: tamanho, endereços e páginas continuam os do visual testado.
func temaComImagens(base []byte, dir string, imgs []Imagem) ([]byte, []Gravada, error) {
	if len(imgs) > maxImagens {
		imgs = imgs[:maxImagens]
	}
	b := bytes.Clone(base)
	onde, err := proto.LugarImagens(b)
	if err != nil {
		return nil, nil, err
	}
	var g []Gravada
	k := 0
	for i, n := range reparte(imgs) {
		p, err := arquivoImagem(dir, imgs[i].ID)
		if err != nil {
			return nil, nil, err
		}
		x, err := os.ReadFile(p)
		if err != nil {
			return nil, nil, errors.New("não achei a imagem " + imgs[i].Nome)
		}
		q, ms, err := quadros(x, n)
		if err != nil {
			return nil, nil, err
		}
		g = append(g, Gravada{imgs[i].ID, k, len(q), ms})
		for _, m := range q {
			proto.CodificaImagem(b[onde+k*proto.BytesImagem:][:proto.BytesImagem], m)
			k++
		}
	}
	preta := image.NewRGBA(image.Rect(0, 0, proto.LadoImagem, proto.LadoImagem))
	draw.Draw(preta, preta.Rect, image.Black, image.Point{}, draw.Src)
	for ; k < proto.NImagens; k++ {
		proto.CodificaImagem(b[onde+k*proto.BytesImagem:][:proto.BytesImagem], preta)
	}
	proto.AcertaSoma(b)
	return b, g, proto.ConfereTema(b)
}

// leImagem devolve o arquivo guardado, para a janela mostrar.
func leImagem(dir, id string) ([]byte, error) {
	p, err := arquivoImagem(dir, id)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(p)
}
