package proto

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func hexa(s string) []byte { b, _ := hex.DecodeString(strings.ReplaceAll(s, " ", "")); return b }

func TestQuadrosConhecidos(t *testing.T) {
	q, err := QuadroNumero(Pagina, 2, 0)
	if err != nil || !bytes.Equal(q, hexa("41 48 00 09 00 90 80 00 02 00 00 00 02 00 00 4D 49")) {
		t.Fatalf("%x %v", q, err)
	}
	q, err = QuadroTexto(Wifi, "Casa", 0)
	if err != nil || !bytes.Equal(q, hexa("41 48 00 0B 00 90 D0 04 3B 00 04 43 61 73 61 00 00 4D 49")) {
		t.Fatalf("%x %v", q, err)
	}
}

func TestRecusas(t *testing.T) {
	for _, f := range []func() ([]byte, error){
		func() ([]byte, error) { return QuadroNumero(1080, 1, 0) },
		func() ([]byte, error) { return QuadroNumero(BateriaTxt, 80, 0) },
		func() ([]byte, error) { return QuadroTexto(Brilho, "x", 0) },
		func() ([]byte, error) { return QuadroNumero(Pagina, 0, 0) },
		func() ([]byte, error) { return QuadroNumero(Pagina, 8, 0) },
		func() ([]byte, error) { return QuadroNumero(BateriaIcone, 4, 0) },
	} {
		if q, err := f(); err == nil {
			t.Errorf("deveria recusar: %x", q)
		}
	}
}

func TestLimpa(t *testing.T) {
	if Limpa("", 10) != " " || Limpa("\x00\r", 10) != " " {
		t.Error("vazio precisa virar espaço")
	}
	if g := Limpa("São “X” 日", 40); g != `São "X" ?` {
		t.Errorf("%q", g)
	}
	for i := 1; i < 12; i++ {
		if g := Limpa("ação é ótima", i); len(g) > i || !utf8.ValidString(g) {
			t.Errorf("%d %q", i, g)
		}
	}
}

// tela simulada: responde em pedaços pequenos, com lixo antes.
type falsa struct {
	regs   map[uint16][]byte
	saida  []byte
	mudo   bool
	quadro int
}

func (f *falsa) Close() error { return nil }
func (f *falsa) Read(p []byte) (int, error) {
	n := min(3, len(f.saida))
	copy(p, f.saida[:n])
	f.saida = f.saida[n:]
	return n, nil
}
func (f *falsa) Write(p []byte) (int, error) {
	f.quadro++
	if f.mudo {
		return len(p), nil
	}
	n := int(binary.BigEndian.Uint16(p[2:]))
	c := p[6 : 4+n]
	id := binary.BigEndian.Uint16(c[1:])
	r := []byte{0x20, c[1], c[2], 0, 0, 0}
	switch c[0] {
	case 0x80:
		f.regs[id] = append([]byte(nil), c[3:]...)
	case 0xD0:
		f.regs[id] = append([]byte(nil), c[5:]...)
	case 0xC0:
		r = append([]byte{0, c[1], c[2]}, f.regs[id]...)
	}
	q := quadro(r)
	q[2] |= 0x80
	q[5] = 0xD0
	f.saida = append(append(f.saida, 0xFF, 'A', 0x01), q...)
	return len(p), nil
}

func TestConversa(t *testing.T) {
	f := &falsa{regs: map[uint16][]byte{}}
	tela := Nova(f)
	if err := tela.Numero(Brilho, 60); err != nil {
		t.Fatal(err)
	}
	if v, err := tela.Le(Brilho); err != nil || v != 60 {
		t.Fatal(v, err)
	}
	if err := tela.Texto(Cidade, ""); err != nil || string(f.regs[2027]) != " " {
		t.Fatal(err, f.regs[2027])
	}
	n := f.quadro
	tela.Numero(Brilho, 60)
	if f.quadro != n {
		t.Error("valor repetido foi reenviado")
	}
	tela.Esquece()
	tela.Numero(Brilho, 60)
	if f.quadro != n+1 {
		t.Error("Esquece não reenviou")
	}
	f.mudo = true
	tela.Prazo = 30 * time.Millisecond
	if err := tela.Numero(Brilho, 10); err != ErrSemResposta {
		t.Error(err)
	}
}
