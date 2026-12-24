package proto

import (
	"crypto/md5"
	"encoding/binary"
	"errors"
	"fmt"
	"time"
)

// Única região que este programa grava. As vizinhas guardam o firmware e a
// calibração da tela e não têm cópia de segurança.
const enderecoTema = 0x08100000

const processando = 0xFFFFFFFF

var errRecusou = errors.New("a tela recusou")

func xor(b []byte) uint32 {
	var x uint32
	for i := 0; i+4 <= len(b); i += 4 {
		x ^= binary.LittleEndian.Uint32(b[i:])
	}
	return x
}

// ConfereTema repete as checagens de estrutura do firmware. Um tema que falha
// aqui pode travar a tela.
func ConfereTema(b []byte) error {
	u := binary.LittleEndian.Uint32
	if len(b) < 0x8000 || len(b)%4 != 0 || len(b) > 6436<<10 {
		return errors.New("tema com tamanho inválido")
	}
	s := int(u(b))
	if s <= 0 || s%16384 != 0 || s+284 > len(b) {
		return errors.New("início da configuração inválido")
	}
	if u(b[4:]) != xor(b[:4])^xor(b[8:len(b)-4]) {
		return errors.New("soma do arquivo não confere")
	}
	if u(b[s+32:]) != 0x494d4841 || u(b[s+260:]) != 0x5A010a13 || u(b[s+264:]) != 240<<16|240 || int(u(b[s+36:])) != len(b)-8 {
		return errors.New("cabeçalho do tema inválido")
	}
	n := int(binary.LittleEndian.Uint16(b[s+74:]))
	t := s + 284 + int(binary.LittleEndian.Uint16(b[s+72:]))
	if n < 7 || t+n*56 > len(b) {
		return errors.New("lista de páginas inválida")
	}
	for i := range n {
		p := b[t+i*56:]
		ini, tam := s+int(u(p)), int(u(p[4:]))
		if ini < s || tam < 0 || ini+tam > len(b) || 0xA55A5AA5^xor(b[ini:ini+tam]) != u(p[8:]) {
			return fmt.Errorf("página %d não confere", i+1)
		}
	}
	return nil
}

func (t *Tela) pede(cmd uint16, conteudo []byte, prazo time.Duration, aceita func([]byte) (bool, error)) error {
	if _, err := t.porta.Write(quadroCmd(cmd, conteudo)); err != nil {
		return err
	}
	buf := make([]byte, 2048)
	fim := time.Now().Add(prazo)
	for time.Now().Before(fim) {
		n, err := t.porta.Read(buf)
		if err != nil {
			return err
		}
		for _, r := range t.leitor.Junta(buf[:n]) {
			if r.Cmd != cmd+0x40 {
				continue
			}
			if ok, err := aceita(r.Conteudo); ok || err != nil {
				return err
			}
			fim = time.Now().Add(time.Minute) // a tela avisou que está processando
		}
		if n == 0 {
			time.Sleep(time.Millisecond)
		}
	}
	return ErrSemResposta
}

func (t *Tela) descarta(d time.Duration) error {
	buf := make([]byte, 2048)
	for fim := time.Now().Add(d); time.Now().Before(fim); time.Sleep(time.Millisecond) {
		n, err := t.porta.Read(buf)
		if err != nil {
			return err
		}
		t.leitor.Junta(buf[:n])
	}
	return nil
}

// codigo aceita 0, espera em "processando" e recusa o resto.
func codigo(pos int) func([]byte) (bool, error) {
	return func(c []byte) (bool, error) {
		if len(c) < pos+4 {
			return false, errors.New("resposta curta da tela")
		}
		switch v := binary.BigEndian.Uint32(c[pos:]); v {
		case 0:
			return true, nil
		case processando:
			return false, nil
		default:
			return false, fmt.Errorf("%w (código %#x)", errRecusou, v)
		}
	}
}

// GravaTema segue a mesma sequência do app oficial. Depois dela a tela
// reinicia e a porta precisa ser aberta de novo.
func (t *Tela) GravaTema(tema []byte, progresso func(int)) error {
	if err := ConfereTema(tema); err != nil {
		return err
	}
	tenta := func(cmd uint16, c []byte, aceita func([]byte) (bool, error)) (err error) {
		for i := range 5 {
			err = t.pede(cmd, c, 2*time.Second, aceita)
			if err == nil && i > 0 {
				// Descarta respostas atrasadas, para não valerem pelo próximo bloco.
				return t.descarta(300 * time.Millisecond)
			}
			if err == nil || !errors.Is(err, ErrSemResposta) && !errors.Is(err, errRecusou) {
				return err
			}
		}
		return err
	}
	if err := tenta(0x80, nil, func(c []byte) (bool, error) { return true, nil }); err != nil {
		return fmt.Errorf("início: %w", err)
	}
	var estado byte
	id := md5.Sum(tema)
	igual := false
	if err := tenta(0x85, nil, func(c []byte) (bool, error) {
		if len(c) < 21 {
			return false, errors.New("resposta curta da tela")
		}
		estado, igual = c[0], [16]byte(c[1:17]) == id
		return true, nil
	}); err != nil {
		return fmt.Errorf("estado: %w", err)
	}
	switch estado {
	case 0x10, 0x11:
	case 0x20:
		if igual {
			return nil
		}
		if err := tenta(0x71, []byte{0x10}, codigo(0)); err != nil {
			return fmt.Errorf("modo de gravação: %w", err)
		}
	default:
		return fmt.Errorf("estado desconhecido da tela: %#x", estado)
	}
	pedido := binary.BigEndian.AppendUint32(nil, enderecoTema)
	pedido = binary.BigEndian.AppendUint32(pedido, uint32(len(tema)))
	bloco := 0
	if err := t.pede(0x81, append(pedido, id[:]...), 60*time.Second, func(c []byte) (bool, error) {
		ok, err := codigo(4)(c)
		if ok {
			bloco = int(binary.BigEndian.Uint32(c))
		}
		return ok, err
	}); err != nil {
		return fmt.Errorf("preparar memória: %w", err)
	}
	// A memória já foi apagada: um tamanho estranho não pode interromper aqui.
	if bloco < 16 || bloco > 1024 {
		bloco = 1024
	}
	for i := 0; i < len(tema); i += bloco {
		parte := tema[i:min(i+bloco, len(tema))]
		if err := tenta(0x82, append(binary.BigEndian.AppendUint32(nil, uint32(i)), parte...), codigo(0)); err != nil {
			return fmt.Errorf("gravar em %d: %w", i, err)
		}
		progresso((i + len(parte)) * 100 / len(tema))
	}
	// A tela pode reiniciar antes de responder ao aviso de fim, como o app oficial já prevê.
	t.pede(0x8F, nil, 5*time.Second, codigo(0))
	return nil
}
