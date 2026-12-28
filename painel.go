package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"minitela/proto"
)

// Estado é o que se sabe do computador agora. -1 = não disponível.
type Estado struct {
	CPU, GPU, RAM, Bateria int
	TempCPU, TempGPU       int
	Wifi, Bluetooth        string
	Musica                 Musica
	Previsao               *Previsao
	Fila                   []Faixa // as próximas músicas, quando dá para saber
	NaTomada, Carregando   bool
	Agenda                 []Compromisso
	AgendaLida             bool
	Mensagens              []Mensagem
	Rede                   Rede
	Crono                  vistaCrono
	Aberto                 time.Duration // há quanto tempo o app está aberto
}

type Musica struct {
	Titulo  string `json:"t"`
	Artista string `json:"a"`
	Tocando bool   `json:"p"`
	Pos     int    `json:"s"`
	Dur     int    `json:"d"`
	Capa    []byte `json:"c"` // 32x32 em BGR
	Erro    string `json:"e"`
	Fonte   string `json:"f"` // programa que está tocando
}

type Dia struct {
	Data     time.Time
	Min, Max int
	Icone    uint32
}

type Previsao struct {
	Cidade string
	Agora  int
	Icone  uint32 // de agora, com versão da noite
	Dias   []Dia
}

func pct(nome string, v int) string {
	if v < 0 {
		return nome + " --"
	}
	return fmt.Sprintf("%s %d%%", nome, min(v, 100))
}

func corta(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > n {
		return strings.TrimSpace(string(r[:n-1])) + "."
	}
	return string(r)
}

// textoPainel usa a página Notas: cerca de 19 letras por linha, 100 bytes no total.
func textoPainel(e Estado, c Config) string {
	s := pct("CPU", e.CPU) + "  " + pct("GPU", e.GPU) + "\n" + pct("RAM", e.RAM)
	switch {
	case e.Musica.Titulo != "":
		s += "\n\n"
		if !e.Musica.Tocando {
			s += "(pausada) "
		}
		s += corta(e.Musica.Titulo, 30)
		if e.Musica.Artista != "" {
			s += "\n" + corta(e.Musica.Artista, 18)
		}
	case c.Nota != "":
		s += "\n\n" + c.Nota
	}
	return s
}

var semana = [...]string{"Dom", "Seg", "Ter", "Qua", "Qui", "Sex", "Sáb"}

func bcd(s string) uint32 {
	v, _ := strconv.ParseUint(s, 16, 32)
	return uint32(v)
}

func ou(s, alt string) string {
	if strings.TrimSpace(s) == "" {
		return alt
	}
	return s
}

// envia manda o que mudou desde a última rodada.
func envia(t *proto.Tela, e Estado, c Config, pagina uint32, agora time.Time) error {
	if t.Tema >= 5 {
		return envia5(t, e, c, pagina, agora)
	}
	if t.Tema > 0 {
		return enviaProprio(t, e, c, pagina, agora)
	}
	type num struct {
		r proto.Reg
		v uint32
	}
	type txt struct {
		r proto.Reg
		s string
	}
	nums := []num{{proto.Brilho, c.Brilho}, {proto.DataNum, bcd(agora.Format("20060102"))}}
	txts := []txt{
		{proto.Relogio, agora.Format("02/01 15:04")},
		{proto.Nota, textoPainel(e, c)},
		{proto.Wifi, ou(e.Wifi, "Desconectado")},
		{proto.Bluetooth, ou(e.Bluetooth, "Desconectado")},
	}
	if e.Bateria >= 0 {
		nums = append(nums, num{proto.BateriaIcone, uint32(min(e.Bateria/25, 3))})
		txts = append(txts, txt{proto.BateriaTxt, fmt.Sprintf("%d%%", e.Bateria)})
	}
	if p := e.Previsao; p != nil && c.Clima && len(p.Dias) >= 3 {
		temp := func(v int) string { return fmt.Sprintf("%d°", v) }
		dia := func(d Dia) string { return fmt.Sprintf("%s %02d", semana[d.Data.Weekday()], d.Data.Day()) }
		nums = append(nums, num{proto.ClimaIcone1, p.Dias[0].Icone}, num{proto.ClimaIcone2, p.Dias[1].Icone}, num{proto.ClimaIcone3, p.Dias[2].Icone})
		txts = append(txts, txt{proto.Cidade, p.Cidade}, txt{proto.TempHoje, temp(p.Agora)},
			txt{proto.Temp2, temp(p.Dias[1].Max)}, txt{proto.Temp3, temp(p.Dias[2].Max)},
			txt{proto.ClimaDia2, dia(p.Dias[1])}, txt{proto.ClimaDia3, dia(p.Dias[2])})
	}
	for _, x := range txts {
		if err := t.Texto(x.r, x.s); err != nil {
			return err
		}
	}
	for _, x := range nums {
		if err := t.Numero(x.r, x.v); err != nil {
			return err
		}
	}
	// A página vai por último, já com os dados prontos.
	return t.Numero(proto.Pagina, pagina)
}

// inicioDoGiro acerta o relógio da troca automática para que a tela dada apareça
// agora, pelo tempo inteiro. Falha se ela não faz parte da troca.
func inicioDoGiro(c Config, tela uint32, agora time.Time) (time.Time, bool) {
	i := slices.Index(telasPossiveis(c), int(tela))
	return agora.Add(-time.Duration(i*c.RodizioSegs) * time.Second), i >= 0
}

func trocaMudou(a, b Config) bool {
	return a.Rodizio != b.Rodizio || b.Rodizio && (a.RodizioSegs != b.RodizioSegs || !slices.Equal(telasPossiveis(a), telasPossiveis(b)))
}

func paginaAtual(c Config, desde time.Duration) uint32 {
	if !c.Rodizio {
		return c.Pagina
	}
	p := telasPossiveis(c)
	return uint32(p[int(desde/(time.Duration(c.RodizioSegs)*time.Second))%len(p)])
}

var meses = [...]string{"jan", "fev", "mar", "abr", "mai", "jun", "jul", "ago", "set", "out", "nov", "dez"}
var dias = [...]string{"Domingo", "Segunda", "Terça", "Quarta", "Quinta", "Sexta", "Sábado"}

// quebra divide o título em duas linhas de até n letras, de preferência entre palavras.
func quebra(s string, n int) (string, string) {
	a, b := quebraInteira(s, n)
	return a, corta(b, n)
}

func quebraInteira(s string, n int) (string, string) {
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) <= n {
		return string(r), ""
	}
	i := n
	for i > n/2 && r[i] != ' ' {
		i--
	}
	if r[i] != ' ' {
		i = n
	}
	return string(r[:i]), strings.TrimSpace(string(r[i:]))
}

func porcento(v int) string {
	if v < 0 {
		return "--"
	}
	return fmt.Sprintf("%d%%", min(v, 100))
}

func temperatura(v int) string {
	if v <= 0 {
		return " "
	}
	return fmt.Sprintf("%d°", v)
}

// coresMusica aplica as preferências de quem usa às cores da capa.
func coresMusica(m Musica, c Config) ([]uint32, int) {
	px, brilho := m.Capa, float64(c.BrilhoCapa)/100
	if !c.CapaFundo {
		px, brilho = nil, 1
	}
	return CoresCapa(px, versaoTema(c.Tema), brilho, c.Desfoque), TomCapa(m.Capa)
}

// linhasNome divide o título em até três linhas de 11 letras, encostadas embaixo.
func linhasNome(s string) (r [3]string) {
	a, resto := quebraInteira(s, 11)
	if resto == "" {
		r[2] = a
		return
	}
	b, c := quebra(resto, 11)
	if c == "" {
		r[1], r[2] = a, b
		return
	}
	return [3]string{a, b, c}
}

// linhasFila prepara a lista: duas linhas do nome e uma do artista por música.
func linhasFila(f []Faixa) (r [3 * NFila]string) {
	for i := range min(NFila, len(f)) {
		a, b := quebra(proto.Limpa(f[i].Nome, 200), 13)
		if b == "" {
			a, b = "", a
		}
		r[3*i], r[3*i+1], r[3*i+2] = a, b, corta(proto.Limpa(f[i].Artista, 200), 13)
	}
	return
}

// algarismos separa a temperatura nas três figuras do visual, alinhada à direita.
func algarismos(v int) (r [3]uint32) {
	s := fmt.Sprintf("%3d", min(max(v, -99), 99))
	for i, c := range s {
		switch c {
		case ' ':
			r[i] = 10
		case '-':
			r[i] = 11
		default:
			r[i] = uint32(c - '0')
		}
	}
	return
}

// enviaProprio preenche as páginas do tema próprio.
func enviaProprio(t *proto.Tela, e Estado, c Config, pagina uint32, agora time.Time) error {
	var erro error
	num := func(r proto.Reg, v uint32) {
		if erro == nil {
			erro = t.Numero(r, v)
		}
	}
	txt := func(r proto.Reg, s string) {
		if erro == nil {
			erro = t.Texto(r, s)
		}
	}
	medida := func(nivel, texto proto.Reg, v int) {
		num(nivel, uint32((min(max(v, 0), 100)+2)/5))
		txt(texto, porcento(v))
	}

	num(proto.Brilho, c.Brilho)
	txt(proto.Relogio, agora.Format("02/01 15:04"))
	for i, d := range agora.Format("1504") {
		num(proto.Hora1+proto.Reg(i), uint32(d-'0'))
	}
	txt(proto.DataTxt, fmt.Sprintf("%s, %d %s", dias[agora.Weekday()], agora.Day(), meses[agora.Month()-1]))

	medida(proto.CPUNivel, proto.CPUTxt, e.CPU)
	medida(proto.GPUNivel, proto.GPUTxt, e.GPU)
	medida(proto.RAMNivel, proto.RAMTxt, e.RAM)
	medida(proto.BatNivel, proto.BateriaTxt, e.Bateria)
	nomes, artistas, cidades := 17, 25, 14 // letras que cabem em cada campo
	if t.Tema >= 3 {
		nomes, artistas, cidades = 19, 29, 16
		txt(proto.CPUTemp, temperatura(e.TempCPU))
		txt(proto.GPUTemp, temperatura(e.TempGPU))
	}

	m := e.Musica
	if m.Titulo == "" {
		m = Musica{Titulo: "Nada tocando"}
	}
	linha1, linha2 := quebra(m.Titulo, nomes)
	txt(proto.Musica1, linha1)
	txt(proto.Musica2, linha2)
	txt(proto.Artista, corta(m.Artista, artistas))
	// O ícone mostra o que o próximo toque faria: pausar (0) ou tocar (1).
	toca, barra := uint32(1), uint32(0)
	if m.Tocando {
		toca = 0
	}
	if m.Dur > 0 {
		barra = uint32(min(max(m.Pos, 0), m.Dur) * 40 / m.Dur)
	}
	num(proto.MusicaToca, toca)
	num(proto.MusicaBarra, barra)
	malha, tom := coresMusica(m, c)
	if erro == nil {
		erro = t.Capa(malha)
	}
	if !m.Tocando && erro == nil {
		erro = t.Barras([proto.NBarras]uint32{}, tom)
	}
	if t.Tema >= 4 {
		for i, s := range linhasNome(m.Titulo) {
			txt(proto.Nome1+proto.Reg(i), s)
		}
		txt(proto.NomeArtista, corta(m.Artista, 14))
		for i, s := range linhasFila(e.Fila) {
			txt(proto.Fila1+proto.Reg(i), s)
		}
		if pagina == pagMusica && len(e.Fila) > 0 {
			pagina = pagMusicaFila
		}
	}

	icones := [3]proto.Reg{proto.ClimaIcone1, proto.ClimaIcone2, proto.ClimaIcone3}
	if p := e.Previsao; p != nil && c.Clima && len(p.Dias) >= 3 {
		txt(proto.Cidade, corta(p.Cidade, cidades))
		if t.Tema >= 4 {
			for i, v := range algarismos(p.Agora) {
				num(proto.Grau1+proto.Reg(i), v)
			}
		}
		temps := [3]proto.Reg{proto.TempHoje, proto.Temp2, proto.Temp3}
		for i, d := range p.Dias[:3] {
			v, ic := d.Max, d.Icone
			if i == 0 {
				v, ic = p.Agora, p.Icone
			}
			num(icones[i], ic)
			txt(temps[i], fmt.Sprintf("%d°", v))
		}
		for i, r := range []proto.Reg{proto.ClimaDia2, proto.ClimaDia3} {
			d := p.Dias[i+1].Data
			txt(r, fmt.Sprintf("%s %02d", semana[d.Weekday()], d.Day()))
		}
	} else {
		for _, r := range icones {
			num(r, 7) // figura vazia até a previsão chegar
		}
		if t.Tema >= 4 {
			for i := range proto.Reg(3) {
				num(proto.Grau1+i, 10)
			}
		}
	}
	num(proto.Pagina, pagina)
	return erro
}

// proxima anda na lista de páginas; fora dela, volta para a primeira.
func proxima(pags []int, atual uint32, passo int) uint32 {
	i := slices.Index(pags, int(atual))
	if i < 0 {
		return uint32(pags[0])
	}
	return uint32(pags[(i+passo+len(pags))%len(pags)])
}
