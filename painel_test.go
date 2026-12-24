package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"

	"minitela/proto"
)

type fita struct {
	ordem []uint16
	txt   map[uint16]string
	num   map[uint16]uint32
	saida []byte
}

func (f *fita) Close() error { return nil }
func (f *fita) Read(p []byte) (int, error) {
	n := copy(p, f.saida)
	f.saida = f.saida[n:]
	return n, nil
}
func (f *fita) Write(p []byte) (int, error) {
	c := p[6 : len(p)-4]
	id := binary.BigEndian.Uint16(c[1:])
	f.ordem = append(f.ordem, id)
	if c[0] == 0xD0 {
		f.txt[id] = string(c[5:])
	} else {
		f.num[id] = binary.BigEndian.Uint32(c[3:])
	}
	f.saida = append(f.saida, 'A', 'H', 0x80, 8, 0, 0xD0, 0x20, c[1], c[2], 0, 0, 0, 0, 0, 'M', 'I')
	return len(p), nil
}

func TestEnvia(t *testing.T) {
	f := &fita{txt: map[uint16]string{}, num: map[uint16]uint32{}}
	tela := proto.Nova(f)
	d := time.Date(2026, 12, 24, 14, 5, 0, 0, time.UTC)
	e := Estado{CPU: 23, GPU: -1, RAM: 45, Bateria: 100, Wifi: "Casa",
		Musica:   Musica{Titulo: "Uma música com um nome comprido demais", Artista: "Çá", Tocando: true},
		Previsao: &Previsao{"São Paulo", 26, 5, []Dia{{d, 20, 30, 0}, {d.AddDate(0, 0, 1), 21, 31, 3}, {d.AddDate(0, 0, 2), -2, 5, 6}}}}
	if err := envia(tela, e, padrao(), 2, d); err != nil {
		t.Fatal(err)
	}
	quer := map[uint16]string{2006: "24/12 14:05", 1082: "100%", 1083: "Casa", 1085: "Desconectado", 2027: "São Paulo",
		2030: "26°", 2032: "5°", 1119: "Sex 25", 1124: "Sáb 26",
		1090: "CPU 23%  GPU --\nRAM 45%\n\nUma música com um nome compri.\nÇá"}
	for r, v := range quer {
		if f.txt[r] != v {
			t.Errorf("reg %d: %q, queria %q", r, f.txt[r], v)
		}
	}
	if f.num[1150] != 3 || f.num[1115] != 3 || f.num[4] != 0x20261224 || f.num[7] != 75 {
		t.Error(f.num)
	}
	if f.ordem[len(f.ordem)-1] != 2 {
		t.Error("a página deveria ir por último")
	}
	n := len(f.ordem)
	envia(tela, e, padrao(), 2, d)
	if len(f.ordem) != n {
		t.Error("reenviou sem mudança")
	}
}

func TestConfigERodizio(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"brilho":900,"pagina":99,"rodizio":true,"paginas_do_rodizio":[0,3,4]}`), 0o600)
	c := abreConfig(dir).Le()
	if c.Brilho != 100 || c.Pagina != 2 || len(c.RodizioPags) != 2 {
		t.Fatal(c)
	}
	if paginaAtual(c, 0) != 3 || paginaAtual(c, 16*time.Second) != 4 || paginaAtual(c, 31*time.Second) != 3 {
		t.Error("rodízio")
	}
	os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{ruim`), 0o600)
	abreConfig(dir)
	if _, err := os.Stat(filepath.Join(dir, "config.json.com-erro")); err != nil {
		t.Error("perdeu o arquivo com erro")
	}
}

func TestCidadeOficial(t *testing.T) {
	p := filepath.Join(t.TempDir(), "w.txt")
	os.WriteFile(p, []byte("Santos|Brazil|2026-12-24\n2026-12-24|25|37|1\n"), 0o600)
	if c, b := cidadeOficial(p); c != "Santos" || b != "Brazil" {
		t.Error(c, b)
	}
}
