// Package proto fala o protocolo serial da minitela do Positivo Vision R15M.
//
// O uso normal só escreve registradores (0x0090). A gravação de tema fica em
// grava.go e escreve somente na região do tema.
package proto

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"
)

type Reg uint16

const (
	Pagina       Reg = 2
	DataNum      Reg = 4
	HoraNum      Reg = 5
	Brilho       Reg = 7
	BateriaTxt   Reg = 1082
	Wifi         Reg = 1083
	Bluetooth    Reg = 1085
	Nota         Reg = 1090
	ClimaIcone1  Reg = 1110
	ClimaIcone2  Reg = 1115
	ClimaDia2    Reg = 1119
	ClimaIcone3  Reg = 1120
	ClimaDia3    Reg = 1124
	MsgTitulo    Reg = 1140
	MsgTexto     Reg = 1141
	BateriaIcone Reg = 1150
	Relogio      Reg = 2006
	Cidade       Reg = 2027
	TempHoje     Reg = 2030
	Temp2        Reg = 2031
	Temp3        Reg = 2032

	// Só existem no tema próprio.
	CPUNivel    Reg = 1080
	GPUNivel    Reg = 1081
	Musica1     Reg = 1100
	MusicaBarra Reg = 1102
	Musica2     Reg = 1103
	Artista     Reg = 1104
	MusicaToca  Reg = 2003
	RAMNivel    Reg = 2012
	BatNivel    Reg = 2013
	Hora1       Reg = 2014 // e 2015, 2016, 2017
	DataTxt     Reg = 2018
	CPUTxt      Reg = 2020
	GPUTxt      Reg = 2021
	RAMTxt      Reg = 2022

	// Só a partir da terceira versão.
	CPUTemp Reg = 1108
	GPUTemp Reg = 1109

	// Só a partir da quarta versão, na página da música com a fila ao lado.
	Fila1       Reg = 1300 // até 1308: duas linhas do nome e o artista de cada uma
	Nome1       Reg = 1310 // até 1312
	NomeArtista Reg = 1313
	Grau1       Reg = 1320 // até 1322: algarismos da temperatura; 10 é vazio, 11 é menos

	// Só a partir da quinta versão.
	Aviso    Reg = 1330 // 0 nada, 1 bateria fraca, 2 processador quente
	MusicPos Reg = 1331
	MusicDur Reg = 1332
	DataSem  Reg = 1333
	DataDia  Reg = 1334
	DataMes  Reg = 1335
	HoraTxt  Reg = 1336
	MusicTmp Reg = 1337
	BatCarga Reg = 1338 // parte vazia da barra, animada ao carregar
	BatRaio  Reg = 1339
	Linha1   Reg = 1340 // até 1346, em branco
	Apoio1   Reg = 1347 // até 1353, as mesmas linhas em cinza
	Extenso1 Reg = 1354 // até 1357
	Cabeca   Reg = 1358 // título da página de texto
	Conta1   Reg = 1360 // até 1363: algarismos do cronômetro
	ContaTxt Reg = 1364
	Imagem   Reg = 1370

	// Só a partir da sexta versão.
	CalTitulo Reg = 1365
)

const (
	NLinhas  = 7
	NDias    = 42 // espaços do calendário: seis semanas
	NTracos  = 60 // o anel de segundos
	NImagens = 13 // figuras guardadas no visual para as imagens da pessoa
	MaxToca  = 7  // passos entre o ícone de pausa (0) e o de tocar
)

type def struct {
	max   uint32 // maior valor numérico aceito
	bytes int    // capacidade do texto; 0 = registrador numérico
}

// Só o que existe no tema oficial. Qualquer outro registrador é recusado.
var oficial = map[Reg]def{
	Pagina: {max: 7}, DataNum: {max: 0x99991231}, HoraNum: {max: 0x235959}, Brilho: {max: 100},
	ClimaIcone1: {max: 7}, ClimaIcone2: {max: 7}, ClimaIcone3: {max: 7}, BateriaIcone: {max: 3},
	BateriaTxt: {bytes: 32}, Wifi: {bytes: 32}, Bluetooth: {bytes: 32}, Nota: {bytes: 100},
	ClimaDia2: {bytes: 32}, ClimaDia3: {bytes: 32}, MsgTitulo: {bytes: 36}, MsgTexto: {bytes: 96},
	Relogio: {bytes: 32}, Cidade: {bytes: 32}, TempHoje: {bytes: 32}, Temp2: {bytes: 32}, Temp3: {bytes: 32},
}

var proprio = map[Reg]def{
	CPUNivel: {max: 20}, GPUNivel: {max: 20}, RAMNivel: {max: 20}, BatNivel: {max: 20},
	MusicaBarra: {max: 40}, MusicaToca: {max: 1},
	Hora1: {max: 9}, Hora1 + 1: {max: 9}, Hora1 + 2: {max: 9}, Hora1 + 3: {max: 9},
	Musica1: {bytes: 48}, Musica2: {bytes: 48}, Artista: {bytes: 48}, DataTxt: {bytes: 40},
	CPUTxt: {bytes: 16}, GPUTxt: {bytes: 16}, RAMTxt: {bytes: 16},
}

// As barrinhas da música têm um registrador cada, e só existem na segunda
// versão do tema próprio.
const (
	NBarras  = 16
	MaxBarra = 12
	NTons    = 25  // cores de destaque, a partir da terceira versão
	NCores   = 150 // cores da capa na quarta versão
	NCores5  = 102 // e na quinta
)

var barras = [NBarras]Reg{1086, 1087, 1088, 1089, 1091, 1092, 1093, 1094, 1095, 1096, 1097, 1098, 1099, 1105, 1106, 1107}

// Pontos da capa desfocada: 5x5 na terceira versão e 9x9 na quarta.
var capa3 = [25]Reg{1125, 1126, 1127, 1128, 1129, 1130, 1131, 1132, 1133, 1134, 1135, 1136, 1137, 1138, 1139,
	1111, 1112, 1113, 1114, 1116, 1117, 1118, 1121, 1122, 1123}

var capa4 = func() (r [81]Reg) {
	for i := range r {
		r[i] = Reg(1200 + i)
	}
	return
}()

var capa5 = func() (r [81]Reg) {
	for i := range r {
		r[i] = Reg(1500 + i)
	}
	return
}()

var tracos = func() (r [NTracos]Reg) {
	for i := range r {
		r[i] = Reg(1400 + i)
	}
	return
}()

// O calendário tem dois registradores por espaço: o número e o círculo de hoje.
var diasMes, marcasHoje = func() (d, h [NDias]Reg) {
	for i := range d {
		d[i], h[i] = Reg(1600+i), Reg(1650+i)
	}
	return
}()

// quadroVarios escreve até 16 registradores numéricos em um quadro só.
func quadroVarios(r []Reg, v []uint32) []byte {
	c := []byte{0x80 | byte(len(r)-1)}
	for i := range r {
		c = binary.BigEndian.AppendUint16(c, uint16(r[i]))
		c = binary.BigEndian.AppendUint32(c, v[i])
	}
	return quadro(c)
}

func QuadroBarras(v [NBarras]uint32, tom int) []byte {
	for i := range v {
		v[i] = min(v[i], MaxBarra) + uint32(min(max(tom, 0), NTons-1))*(MaxBarra+1)
	}
	return quadroVarios(barras[:], v[:])
}

var proprio3 = map[Reg]def{CPUTemp: {bytes: 16}, GPUTemp: {bytes: 16}}

var proprio4 = func() map[Reg]def {
	m := map[Reg]def{NomeArtista: {bytes: 48}}
	for i := range Reg(9) {
		m[Fila1+i] = def{bytes: 48}
	}
	for i := range Reg(3) {
		m[Nome1+i] = def{bytes: 48}
		m[Grau1+i] = def{max: 11}
	}
	return m
}()

var proprio5 = func() map[Reg]def {
	m := map[Reg]def{
		MusicaToca: {max: MaxToca}, Aviso: {max: 2}, BatCarga: {max: 20}, BatRaio: {max: 1}, Cabeca: {max: 4}, Imagem: {max: 14}, Pagina: {max: 10},
		MusicPos: {bytes: 16}, MusicDur: {bytes: 16}, MusicTmp: {bytes: 32}, DataSem: {bytes: 32}, DataDia: {bytes: 16}, DataMes: {bytes: 32},
		HoraTxt: {bytes: 16}, ContaTxt: {bytes: 48},
	}
	for i := range Reg(NLinhas) {
		m[Linha1+i], m[Apoio1+i] = def{bytes: 64}, def{bytes: 64}
	}
	for i := range Reg(4) {
		m[Extenso1+i], m[Conta1+i] = def{bytes: 48}, def{max: 9}
	}
	return m
}()

var proprio6 = map[Reg]def{CalTitulo: {bytes: 48}, Pagina: {max: 11}, Imagem: {max: NImagens - 1}}

// regra diz o que se pode escrever em um registrador na versão do tema que está
// na tela: 0 é o de fábrica, 1 em diante são os próprios.
func regra(r Reg, tema int) (def, bool) {
	if d, ok := proprio6[r]; ok && tema >= 6 {
		return d, true
	}
	if d, ok := proprio5[r]; ok && tema >= 5 {
		return d, true
	}
	if d, ok := proprio[r]; ok && tema >= 1 {
		return d, true
	}
	if d, ok := proprio3[r]; ok && tema >= 3 {
		return d, true
	}
	if d, ok := proprio4[r]; ok && tema >= 4 {
		return d, true
	}
	d, ok := oficial[r]
	return d, ok
}

const (
	cmdReg     = 0x0090
	cmdRegResp = 0x00D0
	maxQuadro  = 1048
)

func quadro(conteudo []byte) []byte { return quadroCmd(cmdReg, conteudo) }

func quadroCmd(cmd uint16, conteudo []byte) []byte {
	b := []byte{'A', 'H'}
	b = binary.BigEndian.AppendUint16(b, uint16(len(conteudo)+2))
	b = binary.BigEndian.AppendUint16(b, cmd)
	b = append(b, conteudo...)
	return append(b, 0, 0, 'M', 'I')
}

func QuadroNumero(r Reg, v uint32, tema int) ([]byte, error) {
	d, ok := regra(r, tema)
	if !ok || d.bytes != 0 {
		return nil, fmt.Errorf("registrador %d não é numérico neste tema", r)
	}
	if v > d.max || (r == Pagina && v == 0) {
		return nil, fmt.Errorf("valor %d fora do limite do registrador %d", v, r)
	}
	c := binary.BigEndian.AppendUint16([]byte{0x80}, uint16(r))
	return quadro(binary.BigEndian.AppendUint32(c, v)), nil
}

func QuadroTexto(r Reg, s string, tema int) ([]byte, error) {
	d, ok := regra(r, tema)
	if !ok || d.bytes == 0 {
		return nil, fmt.Errorf("registrador %d não é de texto neste tema", r)
	}
	s = Limpa(s, d.bytes)
	c := binary.BigEndian.AppendUint16([]byte{0xD0}, uint16(r))
	c = binary.BigEndian.AppendUint16(c, uint16(len(s)))
	return quadro(append(c, s...)), nil
}

func quadroLeitura(r Reg) []byte {
	return quadro(binary.BigEndian.AppendUint16([]byte{0xC0}, uint16(r)))
}

var trocas = strings.NewReplacer("“", `"`, "”", `"`, "‘", "'", "’", "'", "–", "-", "—", "-", "…", "...", "\r", "", "\t", " ", "\u00a0", " ")

// Limpa deixa só caracteres que a fonte do tema tem, corta em max bytes sem
// partir um caractere e nunca devolve texto vazio (vazio corrompe a tela).
func Limpa(s string, max int) string {
	var b strings.Builder
	for _, c := range trocas.Replace(s) {
		if c != '\n' && (c < 0x20 || c == 0x7f) {
			continue
		}
		if c > 0x7f && (c < 0xA1 || c > 0xFF) {
			c = '?'
		}
		if b.Len()+utf8.RuneLen(c) > max {
			break
		}
		b.WriteRune(c)
	}
	if strings.TrimSpace(b.String()) == "" {
		return " "
	}
	return b.String()
}

type Resposta struct {
	Cmd      uint16
	Conteudo []byte
}

// Leitor junta os bytes que chegam em pedaços e separa os quadros.
type Leitor struct{ buf []byte }

func (l *Leitor) Junta(p []byte) []Resposta {
	l.buf = append(l.buf, p...)
	var out []Resposta
	for {
		i := strings.Index(string(l.buf), "AH")
		if i < 0 {
			if n := len(l.buf); n > 1 {
				l.buf = l.buf[n-1:]
			}
			return out
		}
		l.buf = l.buf[i:]
		if len(l.buf) < 6 {
			return out
		}
		// O bit 15 do tamanho vem ligado nas respostas.
		n := int(binary.BigEndian.Uint16(l.buf[2:]) & 0x7FFF)
		if n < 2 || n+8 > maxQuadro {
			l.buf = l.buf[2:]
			continue
		}
		if len(l.buf) < n+8 {
			return out
		}
		if l.buf[n+6] != 'M' || l.buf[n+7] != 'I' {
			l.buf = l.buf[2:]
			continue
		}
		out = append(out, Resposta{binary.BigEndian.Uint16(l.buf[4:]), append([]byte(nil), l.buf[6:4+n]...)})
		l.buf = l.buf[n+8:]
	}
}

var ErrSemResposta = errors.New("a minitela não respondeu")

// Tela é uma conexão aberta. Read da porta deve voltar logo com 0 bytes
// quando não há nada para ler.
type Tela struct {
	porta  io.ReadWriteCloser
	leitor Leitor
	ultimo map[Reg]string
	Prazo  time.Duration
	Tema   int // versão do tema que está na tela; 0 é o de fábrica
}

func Nova(p io.ReadWriteCloser) *Tela {
	return &Tela{porta: p, ultimo: map[Reg]string{}, Prazo: 1500 * time.Millisecond}
}

func (t *Tela) Fecha() error { return t.porta.Close() }

// Esquece faz a próxima rodada reenviar tudo.
func (t *Tela) Esquece() { t.ultimo = map[Reg]string{} }

func (t *Tela) troca(q []byte, aceita func([]byte) bool) ([]byte, error) {
	if _, err := t.porta.Write(q); err != nil {
		return nil, err
	}
	buf := make([]byte, 512)
	for fim := time.Now().Add(t.Prazo); time.Now().Before(fim); {
		n, err := t.porta.Read(buf)
		if err != nil {
			return nil, err
		}
		for _, r := range t.leitor.Junta(buf[:n]) {
			if r.Cmd == cmdRegResp && len(r.Conteudo) > 0 && aceita(r.Conteudo) {
				return r.Conteudo, nil
			}
		}
		if n == 0 {
			time.Sleep(5 * time.Millisecond)
		}
	}
	return nil, ErrSemResposta
}

func confirma(c []byte) bool { return true }

func (t *Tela) manda(r Reg, chave string, q []byte, err error) error {
	if err != nil {
		return err
	}
	if t.ultimo[r] == chave {
		return nil
	}
	if _, err := t.troca(q, confirma); err != nil {
		return err
	}
	t.ultimo[r] = chave
	return nil
}

func (t *Tela) Numero(r Reg, v uint32) error {
	q, err := QuadroNumero(r, v, t.Tema)
	return t.manda(r, fmt.Sprint(v), q, err)
}

// Barras muda a altura e a cor de todas as barrinhas de uma vez.
func (t *Tela) Barras(v [NBarras]uint32, tom int) error {
	if t.Tema < 2 {
		return nil
	}
	if t.Tema == 2 {
		tom = 0
	}
	return t.manda(barras[0], fmt.Sprint(v, tom), QuadroBarras(v, tom), nil)
}

// Capa troca as cores do fundo da página de música.
func (t *Tela) Capa(v []uint32) error {
	regs, maior := capa5[:], uint32(NCores5-1)
	switch {
	case t.Tema < 3:
		return nil
	case t.Tema == 3:
		regs, maior = capa3[:], 124
	case t.Tema == 4:
		regs, maior = capa4[:], NCores-1
	}
	if len(v) != len(regs) {
		return fmt.Errorf("a capa tem %d pontos, e não %d", len(v), len(regs))
	}
	return t.grupo(regs, v, maior)
}

// Tracos acende os primeiros n traços do anel na cor pedida (1 rosa, 2 laranja).
func (t *Tela) Tracos(n int, cor uint32) error {
	if t.Tema < 5 {
		return nil
	}
	v := make([]uint32, NTracos)
	for i := range min(max(n, 0), NTracos) {
		v[i] = cor
	}
	return t.grupo(tracos[:], v, 2)
}

// Calendario mostra os primeiros n espaços do mês (0 é vazio) e marca o de hoje.
// Os números vão de 1 a 31, e de 32 a 62 são os mesmos em cinza, para o fim de semana.
func (t *Tela) Calendario(dias [NDias]int, hoje, n int) error {
	if t.Tema < 6 {
		return nil
	}
	v, m := make([]uint32, NDias), make([]uint32, NDias)
	for i := range min(max(n, 0), NDias) {
		if dias[i] == 0 {
			continue
		}
		v[i] = uint32(dias[i])
		if i == hoje {
			m[i] = 1
		} else if i%7 == 0 || i%7 == 6 {
			v[i] += 31
		}
	}
	if err := t.grupo(diasMes[:], v, 62); err != nil {
		return err
	}
	return t.grupo(marcasHoje[:], m, 1)
}

// Valor devolve o último número escrito em um registrador, se ainda valer.
func (t *Tela) Valor(r Reg) (uint32, bool) {
	var v uint32
	n, _ := fmt.Sscan(t.ultimo[r], &v)
	return v, n == 1
}

// grupo escreve muitos registradores seguidos, só nos blocos que mudaram.
func (t *Tela) grupo(regs []Reg, v []uint32, maior uint32) error {
	for i := 0; i < len(v); i += 16 {
		f := min(i+16, len(v))
		p := make([]uint32, f-i)
		for k := range p {
			p[k] = min(v[i+k], maior)
		}
		antes := t.ultimo[regs[i]]
		if err := t.manda(regs[i], fmt.Sprint(p), quadroVarios(regs[i:f], p), nil); err != nil {
			return err
		}
		if t.ultimo[regs[i]] != antes {
			time.Sleep(15 * time.Millisecond) // a fila de atualizações da tela é curta
		}
	}
	return nil
}

func (t *Tela) Texto(r Reg, s string) error {
	q, err := QuadroTexto(r, s, t.Tema)
	return t.manda(r, string(q), q, err)
}

// Le consulta um registrador numérico sem mudar nada na tela.
func (t *Tela) Le(r Reg) (uint32, error) {
	c, err := t.troca(quadroLeitura(r), func(c []byte) bool {
		return c[0]>>4&7 == 0 && len(c) >= 7 && binary.BigEndian.Uint16(c[1:]) == uint16(r)
	})
	if err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint32(c[3:]), nil
}
