package proto

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"
)

type memoria struct {
	flash    []byte
	end, tam uint32
	saida    []byte
	ordem    []uint16
	falha    bool // perde a primeira resposta de cada 50 blocos
	n        int
}

func (m *memoria) Close() error { return nil }
func (m *memoria) Read(p []byte) (int, error) {
	n := copy(p, m.saida)
	m.saida = m.saida[n:]
	return n, nil
}
func (m *memoria) resp(cmd uint16, c ...byte) {
	q := quadroCmd(cmd+0x40, c)
	q[2] |= 0x80
	m.saida = append(m.saida, q...)
}
func (m *memoria) Write(q []byte) (int, error) {
	cmd := binary.BigEndian.Uint16(q[4:])
	c := q[6 : len(q)-4]
	if len(m.ordem) == 0 || m.ordem[len(m.ordem)-1] != cmd {
		m.ordem = append(m.ordem, cmd)
	}
	z := []byte{0, 0, 0, 0}
	ff := []byte{255, 255, 255, 255}
	switch cmd {
	case 0x80:
		m.resp(cmd, 0, 0, 4, 0)
	case 0x85:
		m.resp(cmd, append([]byte{0x20}, make([]byte, 20)...)...)
	case 0x71, 0x8F:
		m.resp(cmd, z...)
	case 0x81:
		m.end, m.tam = binary.BigEndian.Uint32(c), binary.BigEndian.Uint32(c[4:])
		m.flash = make([]byte, m.tam)
		m.resp(cmd, append([]byte{0, 0, 4, 0}, ff...)...)
		m.resp(cmd, append([]byte{0, 0, 4, 0}, z...)...)
	case 0x82:
		copy(m.flash[binary.BigEndian.Uint32(c):], c[4:])
		m.n++
		if m.falha && m.n == 50 {
			break
		}
		if m.falha && m.n == 80 {
			m.resp(cmd, 0, 0, 0, 1) // recusa: precisa reenviar
			break
		}
		if m.falha && m.n == 90 {
			m.resp(cmd, ff...)
		}
		m.resp(cmd, z...)
	}
	return len(q), nil
}

func TestGravaTemas(t *testing.T) {
	for _, nome := range []string{"proprio", "fabrica"} {
		b, err := os.ReadFile("../temas/tema-" + nome + ".acf")
		if os.IsNotExist(err) && nome == "fabrica" {
			continue // o visual de fábrica é da Positivo e não vem no repositório
		}
		if err != nil {
			t.Fatal(err)
		}
		m := &memoria{falha: nome == "proprio"}
		if err := Nova(m).GravaTema(b, func(int) {}); err != nil {
			t.Fatal(nome, err)
		}
		if m.end != 0x08100000 || !bytes.Equal(m.flash, b) {
			t.Fatal(nome, "a memória ficou diferente do tema")
		}
		if want := []uint16{0x80, 0x85, 0x71, 0x81, 0x82, 0x8F}; len(m.ordem) != len(want) {
			t.Fatalf("%x", m.ordem)
		}
		// Qualquer byte trocado precisa ser recusado antes de tocar na tela.
		for _, i := range []int{0, 5, len(b) / 2, len(b) - 3000, len(b) - 5} {
			r := bytes.Clone(b)
			r[i] ^= 1
			m := &memoria{}
			if Nova(m).GravaTema(r, func(int) {}) == nil || len(m.ordem) != 0 {
				t.Errorf("aceitou tema corrompido em %d", i)
			}
		}
	}
}
