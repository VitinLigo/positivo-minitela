package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"minitela/proto"
)

// As telas que a pessoa escolhe na quinta versão do visual. Uma tela pode usar
// páginas diferentes gravadas na minitela.
const (
	telaSistema = iota + 1
	telaMusica
	telaRelogio
	telaClima
	telaLembretes
	telaCronometro
	telaAgenda
	telaImagens
	telaMensagens
	telaRede
	telaCalendario // a partir da sexta versão
)

var nomesTelas = []string{"Sistema", "Música", "Relógio", "Clima", "Lembretes", "Cronômetro", "Agenda", "Imagens", "Mensagens", "Internet e disco", "Calendário"}

const (
	relogioGrande = iota
	relogioAnel
	relogioCartoes
	relogioExtenso
	nRelogios
)

// Páginas gravadas no visual.
const (
	pgFila       = 5
	pgAnel       = 6
	pgCartoes    = 7
	pgTexto      = 8
	pgCronometro = 9
	pgImagens    = 10
	pgCalendario = 11
)

type Mensagem struct {
	Quem  string `json:"q"`
	Texto string `json:"t"`
}

type Rede struct{ Baixa, Envia, Livre, Total float64 } // bytes por segundo e bytes

// paginaDaTela diz qual página gravada mostra a tela escolhida.
func paginaDaTela(tela uint32, e Estado, c Config) uint32 {
	switch tela {
	case telaMusica:
		if len(e.Fila) > 0 {
			return pgFila
		}
	case telaRelogio:
		return [nRelogios]uint32{telaRelogio, pgAnel, pgCartoes, pgTexto}[c.Relogio]
	case telaCronometro:
		return pgCronometro
	case telaImagens:
		if len(c.Gravadas) == 0 {
			return pgTexto
		}
		return pgImagens
	case telaLembretes, telaAgenda, telaMensagens, telaRede:
		return pgTexto
	}
	return tela
}

var mesesInteiros = [...]string{"Janeiro", "Fevereiro", "Março", "Abril", "Maio", "Junho", "Julho", "Agosto", "Setembro", "Outubro", "Novembro", "Dezembro"}

// mesDoCalendario põe os dias do mês em seis semanas que começam no domingo.
// 0 é um espaço vazio; hoje é a posição do dia atual.
func mesDoCalendario(agora time.Time) (titulo string, dias [proto.NDias]int, hoje int) {
	ano, mes, dia := agora.Date()
	antes := int(time.Date(ano, mes, 1, 12, 0, 0, 0, time.UTC).Weekday())
	ultimo := time.Date(ano, mes+1, 0, 12, 0, 0, 0, time.UTC).Day()
	for n := 1; n <= ultimo; n++ {
		dias[antes+n-1] = n
	}
	return fmt.Sprintf("%s %d", mesesInteiros[mes-1], ano), dias, antes + dia - 1
}

type linha struct {
	s     string
	apoio bool // em cinza
}

// pagTexto é o conteúdo da página de texto, dividida entre várias telas.
type pagTexto struct {
	cabeca  uint32
	linhas  []linha
	extenso [4]string
}

const letrasLinha = 22

// embrulha divide um texto em linhas que cabem na tela, respeitando as da pessoa.
func embrulha(s string, n, maximo int) (r []string) {
	for _, l := range strings.Split(strings.TrimRight(s, "\n "), "\n") {
		for {
			a, resto := quebraInteira(l, n)
			r = append(r, a)
			if l = resto; l == "" {
				break
			}
		}
	}
	if len(r) > maximo {
		r = r[:maximo]
		r[maximo-1] = corta(r[maximo-1], n-3) + "..."
	}
	return
}

func dado(v float64) string {
	for _, u := range []string{"B", "KB", "MB", "GB"} {
		if v < 1000 {
			if v < 10 && u != "B" {
				return strings.Replace(fmt.Sprintf("%.1f %s", v, u), ".", ",", 1)
			}
			return fmt.Sprintf("%.0f %s", v, u)
		}
		v /= 1000
	}
	return strings.Replace(fmt.Sprintf("%.1f TB", v), ".", ",", 1)
}

func quando(c Compromisso, agora time.Time) string {
	dia := func(t time.Time) string { return t.Format("20060102") }
	s := ""
	switch dia(c.Inicio) {
	case dia(agora):
		s = "Hoje"
	case dia(agora.AddDate(0, 0, 1)):
		s = "Amanhã"
	default:
		s = fmt.Sprintf("%s %02d", semana[c.Inicio.Weekday()], c.Inicio.Day())
	}
	if c.DiaTodo {
		if c.Inicio.Before(agora) {
			return "Hoje, o dia todo"
		}
		return s + ", o dia todo"
	}
	if !c.Inicio.After(agora) {
		return "Agora, até " + c.Fim.Format("15:04")
	}
	return s + " às " + c.Inicio.Format("15:04")
}

func textoDaTela(tela uint32, e Estado, c Config, agora time.Time) (p pagTexto) {
	aviso := func(s string) {
		for _, l := range embrulha(s, letrasLinha, proto.NLinhas) {
			p.linhas = append(p.linhas, linha{l, true})
		}
	}
	switch tela {
	case telaRelogio:
		h, m := horaPorExtenso(agora)
		a, b, tem := strings.Cut(m, " e ")
		p.extenso = [4]string{h, "e " + a, "", fmt.Sprintf("%s, %d %s", strings.ToLower(semana[agora.Weekday()]), agora.Day(), meses[agora.Month()-1])}
		if tem {
			p.extenso[2] = "e " + b
		}
		if m == "" {
			p.extenso[1] = "em ponto"
		}
	case telaLembretes:
		p.cabeca = 1
		if strings.TrimSpace(c.Lembretes) == "" {
			aviso("Escreva seus lembretes na janela do app.")
			return
		}
		for _, l := range embrulha(proto.Limpa(c.Lembretes, 600), letrasLinha, proto.NLinhas) {
			p.linhas = append(p.linhas, linha{l, false})
		}
	case telaAgenda:
		p.cabeca = 2
		switch {
		case c.AgendaLink == "":
			aviso("Ligue sua agenda na janela do app.")
		case !e.AgendaLida:
			aviso("Buscando sua agenda.")
		}
		n := 0
		for _, x := range e.Agenda {
			if !x.Fim.After(agora) && !x.Inicio.After(agora) {
				continue
			}
			if n++; n > 3 {
				break
			}
			// Duas linhas por compromisso, com um respiro só quando sobra lugar.
			p.linhas = append(p.linhas, linha{quando(x, agora), true}, linha{corta(proto.Limpa(ou(x.Titulo, "Sem título"), 200), letrasLinha), false})
		}
		if len(p.linhas) == 0 {
			aviso("Nada marcado nos próximos dias.")
		}
	case telaMensagens:
		p.cabeca = 3
		if !c.Mensagens {
			aviso("Ligue esta tela na janela do app.")
		} else if len(e.Mensagens) == 0 {
			aviso("Nenhuma mensagem nova.")
		}
		for i, m := range e.Mensagens {
			resto := proto.NLinhas - len(p.linhas) - 1
			if i == 2 || resto < 1 {
				break
			}
			p.linhas = append(p.linhas, linha{corta(proto.Limpa(m.Quem, 200), letrasLinha), true})
			if len(e.Mensagens) > 1 {
				resto = min(resto, 2)
			}
			for _, l := range embrulha(proto.Limpa(m.Texto, 400), letrasLinha, resto) {
				p.linhas = append(p.linhas, linha{l, false})
			}
		}
	case telaImagens:
		aviso("Escolha suas imagens na janela do app e grave na minitela.")
	case telaRede:
		p.cabeca = 4
		r := e.Rede
		p.linhas = []linha{{"Recebendo", true}, {dado(r.Baixa) + "/s", false}, {"Enviando", true}, {dado(r.Envia) + "/s", false}}
		if r.Total > 0 {
			p.linhas = append(p.linhas, linha{"Livre no disco", true}, linha{dado(r.Livre) + " de " + dado(r.Total), false})
		}
	}
	return
}

var unidades = [...]string{"zero", "um", "dois", "três", "quatro", "cinco", "seis", "sete", "oito", "nove", "dez", "onze", "doze", "treze", "quatorze", "quinze", "dezesseis", "dezessete", "dezoito", "dezenove"}
var dezenas = [...]string{"", "", "vinte", "trinta", "quarenta", "cinquenta"}

func numeroPorExtenso(n int) string {
	if n < 20 {
		return unidades[n]
	}
	if n%10 == 0 {
		return dezenas[n/10]
	}
	return dezenas[n/10] + " e " + unidades[n%10]
}

func horaPorExtenso(t time.Time) (hora, minuto string) {
	switch h := t.Hour(); h {
	case 0:
		hora = "Meia-noite"
	case 12:
		hora = "Meio-dia"
	case 1:
		hora = "Uma"
	case 2:
		hora = "Duas"
	case 21:
		hora = "Vinte e uma"
	case 22:
		hora = "Vinte e duas"
	default:
		s := []rune(numeroPorExtenso(h))
		hora = strings.ToUpper(string(s[0])) + string(s[1:])
	}
	if m := t.Minute(); m > 0 {
		minuto = numeroPorExtenso(m)
	}
	return
}

func minSeg(s int) string { return fmt.Sprintf("%d:%02d", s/60, s%60) }

func duracao(s int) string {
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return minSeg(s)
}

// avisoDe escolhe o aviso pequeno ao lado da hora.
func avisoDe(e Estado, c Config) uint32 {
	switch {
	case !c.Avisos:
	case e.Bateria >= 0 && e.Bateria <= 20 && !e.NaTomada:
		return 1
	case e.TempCPU >= 95:
		return 2
	}
	return 0
}

// quadroImagem diz qual figura gravada aparece agora.
func quadroImagem(g []Gravada, segundos int, desde time.Duration) uint32 {
	if len(g) == 0 {
		return 0
	}
	i := g[int(desde/(time.Duration(max(segundos, 3))*time.Second))%len(g)]
	k := 0
	if i.N > 1 {
		k = int(desde.Milliseconds()/int64(max(i.Ms, 60))) % i.N
	}
	return uint32(min(max(i.Inicio+k, 0), proto.NImagens-1))
}

// carga enche a parte vazia da barra da bateria, espera um pouco e recomeça.
func carga(bateria int, desde time.Duration) uint32 {
	const ciclo, enche = 2200, 1500
	ini := (min(max(bateria, 0), 100) + 2) / 5
	t := int(desde.Milliseconds() % ciclo)
	if t > ciclo-250 {
		return uint32(ini)
	}
	return uint32(ini + (20-ini)*min(t, enche)/enche)
}

func nomeConta(v vistaCrono) string {
	switch {
	case v.Acabou:
		return "Acabou"
	case !v.Andando && v.Conta == 0:
		return "Cronômetro"
	case !v.Andando && v.Alvo != v.Conta:
		return "Pausado"
	case v.Alvo > 0:
		return "Foco"
	}
	return "Cronômetro"
}

// envia5 preenche a quinta versão do visual. Na troca de tela, a nova aparece
// de uma vez, e o que há nela sobe, rola ou surge até o valor de agora.
func envia5(t *proto.Tela, e Estado, c Config, tela uint32, agora time.Time) error {
	pagina := paginaDaTela(tela, e, c)
	antes, sabe := t.Valor(proto.Pagina)
	musica := (antes == telaMusica || antes == pgFila) && (pagina == telaMusica || pagina == pgFila)
	passos := []int{100}
	if c.Animacoes && sabe && antes != pagina && c.Brilho > 0 && !musica {
		passos = []int{0, 22, 42, 58, 71, 81, 89, 95, 100} // rápido no começo e suave no fim
	}
	for i, k := range passos {
		if err := envia5Dados(t, e, c, tela, pagina, agora, k); err != nil {
			return err
		}
		if i == 0 {
			if err := t.Numero(proto.Pagina, pagina); err != nil {
				return err
			}
			if err := t.Numero(proto.Brilho, c.Brilho); err != nil {
				return err
			}
		}
		if k < 100 {
			time.Sleep(28 * time.Millisecond)
		}
	}
	return nil
}

// rola devolve o algarismo d enquanto ele gira até parar no valor certo.
func rola(d uint32, subida int) uint32 { return (d + uint32(100-subida+14)/15) % 10 }

// envia5Dados manda os dados da tela. subida vai de 0 a 100 enquanto a tela entra.
func envia5Dados(t *proto.Tela, e Estado, c Config, tela, pagina uint32, agora time.Time, subida int) error {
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
		num(nivel, uint32((min(max(v, 0), 100)*subida/100+2)/5))
		txt(texto, porcento(v))
	}
	txt(proto.Relogio, agora.Format("02/01 15:04"))
	txt(proto.HoraTxt, agora.Format("15:04"))
	num(proto.Aviso, avisoDe(e, c))

	switch pagina {
	case telaSistema:
		medida(proto.CPUNivel, proto.CPUTxt, e.CPU)
		medida(proto.GPUNivel, proto.GPUTxt, e.GPU)
		medida(proto.RAMNivel, proto.RAMTxt, e.RAM)
		medida(proto.BatNivel, proto.BateriaTxt, e.Bateria)
		raio := uint32(0)
		if e.Carregando {
			raio = 1
		}
		num(proto.BatRaio, raio)
		if !e.Carregando || !c.Animacoes {
			num(proto.BatCarga, 0)
		}
		txt(proto.CPUTemp, temperatura(e.TempCPU))
		txt(proto.GPUTemp, temperatura(e.TempGPU))
	case telaMusica, pgFila:
		m := e.Musica
		if m.Titulo == "" {
			m = Musica{Titulo: "Nada tocando"}
		}
		a, b := quebra(m.Titulo, 19)
		txt(proto.Musica1, a)
		txt(proto.Musica2, b)
		txt(proto.Artista, corta(m.Artista, 29))
		barra, pos, dur, tempo := 0, " ", " ", " "
		if m.Dur > 0 {
			s := min(max(m.Pos, 0), m.Dur)
			barra, pos, dur = s*40/m.Dur, duracao(s), duracao(m.Dur)
			tempo = pos + " de " + dur
		}
		num(proto.MusicaBarra, uint32(barra*subida/100))
		txt(proto.MusicPos, pos)
		txt(proto.MusicDur, dur)
		txt(proto.MusicTmp, tempo)
		malha, _ := coresMusica(m, c)
		if erro == nil {
			erro = t.Capa(malha)
		}
		for i, s := range linhasNome(m.Titulo) {
			txt(proto.Nome1+proto.Reg(i), s)
		}
		txt(proto.NomeArtista, corta(m.Artista, 14))
		for i, s := range linhasFila(e.Fila) {
			txt(proto.Fila1+proto.Reg(i), s)
		}
		// O ícone mostra o que o próximo toque faria, e um desenho vira o outro.
		alvo := uint32(proto.MaxToca)
		if m.Tocando {
			alvo = 0
		}
		agora, sabe := t.Valor(proto.MusicaToca)
		if p, ok := t.Valor(proto.Pagina); c.Animacoes && sabe && ok && p == pagina {
			for agora != alvo && erro == nil {
				if agora < alvo {
					agora++
				} else {
					agora--
				}
				num(proto.MusicaToca, agora)
				time.Sleep(22 * time.Millisecond)
			}
		}
		num(proto.MusicaToca, alvo)
	case telaRelogio, pgAnel, pgCartoes:
		for i, d := range agora.Format("1504") {
			num(proto.Hora1+proto.Reg(i), rola(uint32(d-'0'), subida))
		}
		txt(proto.DataTxt, fmt.Sprintf("%s, %d %s", dias[agora.Weekday()], agora.Day(), meses[agora.Month()-1]))
		txt(proto.DataSem, dias[agora.Weekday()])
		txt(proto.DataDia, fmt.Sprint(agora.Day()))
		txt(proto.DataMes, meses[agora.Month()-1])
		if pagina == pgAnel && erro == nil {
			erro = t.Tracos((agora.Second()+1)*subida/100, 1)
		}
	case pgTexto:
		p := textoDaTela(tela, e, c, agora)
		num(proto.Cabeca, p.cabeca)
		for i := range proto.NLinhas {
			var branco, cinza string
			if i < len(p.linhas) {
				if p.linhas[i].apoio {
					cinza = p.linhas[i].s
				} else {
					branco = p.linhas[i].s
				}
			}
			if i*100 >= subida*proto.NLinhas {
				branco, cinza = " ", " " // as linhas surgem uma depois da outra
			}
			txt(proto.Linha1+proto.Reg(i), branco)
			txt(proto.Apoio1+proto.Reg(i), cinza)
		}
		for i, s := range p.extenso {
			if i*100 >= subida*len(p.extenso) {
				s = " "
			}
			txt(proto.Extenso1+proto.Reg(i), s)
		}
	case pgCronometro:
		v := e.Crono
		s := min(v.Conta, 99*60+59)
		for i, d := range fmt.Sprintf("%02d%02d", s/60, s%60) {
			num(proto.Conta1+proto.Reg(i), uint32(d-'0'))
		}
		txt(proto.ContaTxt, nomeConta(v))
		n := v.Conta % 60
		if v.Alvo > 0 {
			n = (v.Conta*proto.NTracos + v.Alvo - 1) / v.Alvo
		}
		if erro == nil {
			erro = t.Tracos(n*subida/100, 2)
		}
	case pgCalendario:
		titulo, d, hoje := mesDoCalendario(agora)
		txt(proto.CalTitulo, titulo)
		if erro == nil {
			// Os dias surgem uma semana depois da outra.
			n := proto.NDias
			if subida < 100 {
				n = 7 * (subida * 6 / 100)
			}
			erro = t.Calendario(d, hoje, n)
		}
	case pgImagens:
		num(proto.Imagem, quadroImagem(c.Gravadas, c.SegsImagem, e.Aberto))
	}
	if pagina == telaClima || pagina == telaRelogio || pagina == pgAnel || pagina == pgCartoes {
		clima5(num, txt, e, c, subida)
	}
	return erro
}

func clima5(num func(proto.Reg, uint32), txt func(proto.Reg, string), e Estado, c Config, subida int) {
	icones := [3]proto.Reg{proto.ClimaIcone1, proto.ClimaIcone2, proto.ClimaIcone3}
	temps := [3]proto.Reg{proto.TempHoje, proto.Temp2, proto.Temp3}
	p := e.Previsao
	if p == nil || !c.Clima || len(p.Dias) < 3 {
		aviso := " "
		if c.Clima && c.Cidade == "" {
			aviso = "Escolha a cidade"
		}
		txt(proto.Cidade, aviso)
		txt(proto.ClimaDia2, " ")
		txt(proto.ClimaDia3, " ")
		for i := range icones {
			num(icones[i], 7) // figura vazia até a previsão chegar
			txt(temps[i], " ")
			num(proto.Grau1+proto.Reg(i), 10)
		}
		return
	}
	txt(proto.Cidade, corta(p.Cidade, 16))
	for i, v := range algarismos(p.Agora * subida / 100) {
		num(proto.Grau1+proto.Reg(i), v)
	}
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
}

// telasPossiveis tira da troca as telas que não têm o que mostrar.
func telasPossiveis(c Config) []int {
	r := slices.DeleteFunc(slices.Clone(c.RodizioPags), func(p int) bool {
		return p == telaImagens && len(c.Gravadas) == 0 || p == telaAgenda && c.AgendaLink == ""
	})
	if len(r) == 0 || versaoTema(c.Tema) < 5 {
		return c.RodizioPags
	}
	return r
}
