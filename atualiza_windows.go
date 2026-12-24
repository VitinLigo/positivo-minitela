package main

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"os"
	"os/exec"
	"time"

	"encoding/binary"

	"fyne.io/systray"
)

// vigiaNovidade procura uma versão nova ao abrir e a cada seis horas.
func (a *app) vigiaNovidade() {
	time.Sleep(20 * time.Second)
	for ; ; time.Sleep(6 * time.Hour) {
		if err := a.novidade.procura(); err != nil {
			log.Printf("atualização: %v", err)
		}
		a.marcaNovidade()
	}
}

// marcaNovidade põe ou tira o ponto vermelho do ícone.
func (a *app) marcaNovidade() {
	if v := a.novidade.Vista(a.cfg.Le().Adiada); v.Nova != "" {
		systray.SetIcon(iconeComPonto(iconeApp))
		systray.SetTooltip(titulo + ": há uma versão nova")
		a.itemNovo.SetTitle("Atualizar para a versão " + v.Nova + "...")
		a.itemNovo.Show()
	} else {
		systray.SetIcon(iconeApp)
		systray.SetTooltip(titulo)
		a.itemNovo.Hide()
	}
}

func (a *app) atualizaApp() error {
	u := a.novidade
	u.mu.Lock()
	ocupado := u.baixando
	u.baixando = true
	u.mu.Unlock()
	if ocupado {
		return nil
	}
	u.diz("Baixando a versão nova")
	go func() {
		err := a.trocaPrograma()
		u.mu.Lock()
		u.baixando = false
		u.mu.Unlock()
		if err != nil {
			log.Printf("atualização: %v", err)
			u.diz("Não deu para atualizar: " + err.Error())
			return
		}
		a.fim()
	}()
	return nil
}

// trocaPrograma põe o arquivo novo no lugar deste e o abre. O antigo fica com
// outro nome até a próxima abertura, porque o Windows não apaga um programa aberto.
func (a *app) trocaPrograma() error {
	b, err := a.novidade.baixa()
	if err != nil {
		return err
	}
	a.mu.Lock()
	ocupado := a.gravando || a.pedido != ""
	a.mu.Unlock()
	if ocupado {
		return errors.New("espere a gravação do visual terminar")
	}
	eu, err := os.Executable()
	if err != nil {
		return err
	}
	novo, velho := eu+".novo", eu+".antigo"
	if err := os.WriteFile(novo, b, 0o700); err != nil {
		return errors.New("sem permissão para gravar na pasta do programa")
	}
	os.Remove(velho)
	if err := os.Rename(eu, velho); err != nil {
		os.Remove(novo)
		return errors.New("sem permissão para trocar o programa")
	}
	err = os.Rename(novo, eu)
	if err == nil {
		err = exec.Command(eu, "--atualizado").Start()
	}
	if err != nil {
		os.Remove(eu)
		os.Rename(velho, eu)
		return errors.New("o Windows não abriu a versão nova")
	}
	return nil
}

func limpaAntigo() {
	if eu, err := os.Executable(); err == nil {
		go func() {
			time.Sleep(10 * time.Second) // a versão anterior ainda pode estar saindo
			os.Remove(eu + ".antigo")
		}()
	}
}

// iconeComPonto desenha um ponto vermelho sobre a maior imagem até 48 px do ícone.
func iconeComPonto(ico []byte) []byte {
	var base image.Image
	n := int(binary.LittleEndian.Uint16(ico[4:]))
	for i := range n {
		e := ico[6+16*i:]
		tam, pos := binary.LittleEndian.Uint32(e[8:]), binary.LittleEndian.Uint32(e[12:])
		m, err := png.Decode(bytes.NewReader(ico[pos : pos+tam]))
		if err == nil && m.Bounds().Dx() <= 48 && (base == nil || m.Bounds().Dx() > base.Bounds().Dx()) {
			base = m
		}
	}
	if base == nil {
		return ico
	}
	l := base.Bounds().Dx()
	im := image.NewNRGBA(image.Rect(0, 0, l, l))
	draw.Draw(im, im.Bounds(), base, base.Bounds().Min, draw.Src)
	r := float64(l) * .23
	c := float64(l) - r - .5
	for y := range l {
		for x := range l {
			d := (float64(x)-c)*(float64(x)-c) + (float64(y)-(r-.5))*(float64(y)-(r-.5))
			if d <= r*r {
				im.SetNRGBA(x, y, color.NRGBA{255, 59, 48, 255})
			} else if d <= (r+1.5)*(r+1.5) {
				im.SetNRGBA(x, y, color.NRGBA{}) // separa o ponto do desenho
			}
		}
	}
	var p bytes.Buffer
	if png.Encode(&p, im) != nil {
		return ico
	}
	s := []byte{0, 0, 1, 0, 1, 0, byte(l), byte(l), 0, 0, 1, 0, 32, 0}
	s = binary.LittleEndian.AppendUint32(s, uint32(p.Len()))
	s = binary.LittleEndian.AppendUint32(s, 22)
	return append(s, p.Bytes()...)
}
