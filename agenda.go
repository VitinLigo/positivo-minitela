package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
)

// Compromisso é um evento da agenda da pessoa.
type Compromisso struct {
	Titulo  string
	Inicio  time.Time
	Fim     time.Time
	DiaTodo bool
}

// linkAgenda aceita o endereço iCal que Google Agenda, Outlook e iCloud oferecem.
func linkAgenda(s string) (string, error) {
	s = strings.TrimSpace(s)
	if r, ok := strings.CutPrefix(s, "webcal://"); ok {
		s = "https://" + r
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return "", errors.New("Cole o endereço iCal da agenda, que começa com https:// ou webcal://.")
	}
	return s, nil
}

func buscaAgenda(link string, agora time.Time) ([]Compromisso, error) {
	q, err := http.NewRequest("GET", link, nil)
	if err != nil {
		return nil, errors.New("endereço inválido")
	}
	r, err := web.Do(q)
	if err != nil {
		return nil, errors.New("sem resposta da agenda") // o erro original traria o endereço secreto
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("a agenda respondeu %d", r.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 20<<20))
	if err != nil || !strings.Contains(string(b), "BEGIN:VCALENDAR") {
		return nil, errors.New("este endereço não é de uma agenda")
	}
	return leAgenda(string(b), agora, 7), nil
}

type evento struct {
	Compromisso
	id, regra string
	cancelado bool
	fora      []time.Time // datas tiradas da repetição
	substitui time.Time   // ocorrência que este evento troca
}

// leAgenda devolve os compromissos que ainda não terminaram, até dias à frente.
func leAgenda(ics string, agora time.Time, dias int) (r []Compromisso) {
	var todos []evento
	var e *evento
	dentro := 0 // partes de um evento, como lembretes, não interessam
	texto := strings.NewReplacer("\r\n ", "", "\r\n\t", "", "\n ", "", "\n\t", "").Replace(ics)
	for _, l := range strings.Split(texto, "\n") {
		nome, valor, ok := strings.Cut(strings.TrimRight(l, "\r"), ":")
		if !ok {
			continue
		}
		p := strings.Split(nome, ";")
		switch k := strings.ToUpper(p[0]); {
		case k == "BEGIN" && valor == "VEVENT":
			e, dentro = &evento{}, 0
		case e == nil:
		case k == "BEGIN":
			dentro++
		case k == "END" && valor == "VEVENT":
			if !e.Inicio.IsZero() {
				if e.Fim.IsZero() {
					e.Fim = e.Inicio
					if e.DiaTodo {
						e.Fim = e.Inicio.AddDate(0, 0, 1)
					}
				}
				todos = append(todos, *e)
			}
			e = nil
		case k == "END":
			dentro--
		case dentro > 0:
		case k == "SUMMARY":
			e.Titulo = strings.NewReplacer(`\n`, " ", `\N`, " ", `\,`, ",", `\;`, ";", `\\`, `\`).Replace(valor)
		case k == "UID":
			e.id = valor
		case k == "RRULE":
			e.regra = valor
		case k == "STATUS":
			e.cancelado = strings.EqualFold(valor, "CANCELLED")
		case k == "DTSTART":
			e.Inicio, e.DiaTodo = leData(valor, p[1:])
		case k == "DTEND":
			e.Fim, _ = leData(valor, p[1:])
		case k == "RECURRENCE-ID":
			e.substitui, _ = leData(valor, p[1:])
		case k == "EXDATE":
			for _, v := range strings.Split(valor, ",") {
				t, _ := leData(v, p[1:])
				e.fora = append(e.fora, t)
			}
		}
	}
	for i := range todos {
		if s := todos[i]; !s.substitui.IsZero() {
			for k := range todos {
				if todos[k].id == s.id && todos[k].substitui.IsZero() {
					todos[k].fora = append(todos[k].fora, s.substitui)
				}
			}
		}
	}
	limite := agora.AddDate(0, 0, dias)
	for _, e := range todos {
		if e.cancelado {
			continue
		}
		dura := e.Fim.Sub(e.Inicio)
		e.repete(limite, func(t time.Time) {
			if t.Add(max(dura, time.Minute)).After(agora) && !slices.ContainsFunc(e.fora, t.Equal) {
				r = append(r, Compromisso{e.Titulo, t.Local(), t.Add(dura).Local(), e.DiaTodo})
			}
		})
	}
	slices.SortStableFunc(r, func(a, b Compromisso) int { return a.Inicio.Compare(b.Inicio) })
	return
}

func leData(v string, params []string) (time.Time, bool) {
	local := time.Local
	for _, p := range params {
		if n, ok := strings.CutPrefix(p, "TZID="); ok {
			if l, err := time.LoadLocation(strings.Trim(n, `"`)); err == nil {
				local = l
			}
		}
	}
	if len(v) == 8 {
		t, _ := time.ParseInLocation("20060102", v, time.Local)
		return t, true
	}
	if strings.HasSuffix(v, "Z") {
		t, _ := time.Parse("20060102T150405Z", v)
		return t, false
	}
	t, _ := time.ParseInLocation("20060102T150405", v, local)
	return t, false
}

var diaICS = map[string]time.Weekday{"SU": 0, "MO": 1, "TU": 2, "WE": 3, "TH": 4, "FR": 5, "SA": 6}

// repete chama f em cada ocorrência até o limite. Cobre as repetições comuns:
// diária, semanal com dias, mensal (também "segunda terça") e anual.
func (e *evento) repete(limite time.Time, f func(time.Time)) {
	if e.regra == "" {
		if e.Inicio.Before(limite) {
			f(e.Inicio)
		}
		return
	}
	freq, passo, quantas := "", 1, -1
	var dias []string
	for _, p := range strings.Split(e.regra, ";") {
		k, v, _ := strings.Cut(p, "=")
		switch k {
		case "FREQ":
			freq = v
		case "INTERVAL":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				passo = n
			}
		case "COUNT":
			quantas, _ = strconv.Atoi(v)
		case "UNTIL":
			t, dia := leData(v, nil)
			if dia {
				t = t.AddDate(0, 0, 1)
			} else {
				t = t.Add(time.Second)
			}
			if t.Before(limite) {
				limite = t
			}
		case "BYDAY":
			dias = strings.Split(v, ",")
		}
	}
	emite := func(t time.Time) bool {
		if t.Before(e.Inicio) {
			return true
		}
		if quantas == 0 || !t.Before(limite) {
			return false
		}
		quantas--
		f(t)
		return true
	}
	i := e.Inicio
	noMes := func(meses int) time.Time {
		return time.Date(i.Year(), i.Month()+time.Month(meses), 1, i.Hour(), i.Minute(), i.Second(), 0, i.Location())
	}
	for n := range 20000 {
		switch freq {
		case "DAILY":
			t := i.AddDate(0, 0, n*passo)
			if len(dias) > 0 && !slices.ContainsFunc(dias, func(d string) bool { return diaICS[d] == t.Weekday() }) {
				if !t.Before(limite) {
					return
				}
				continue
			}
			if !emite(t) {
				return
			}
		case "WEEKLY":
			if len(dias) == 0 {
				if !emite(i.AddDate(0, 0, 7*n*passo)) {
					return
				}
				continue
			}
			segunda := i.AddDate(0, 0, 7*n*passo-(int(i.Weekday())+6)%7)
			for k := range 7 {
				t := segunda.AddDate(0, 0, k)
				if slices.ContainsFunc(dias, func(d string) bool { w, ok := diaICS[d]; return ok && w == t.Weekday() }) && !emite(t) {
					return
				}
			}
		case "MONTHLY":
			m := noMes(n * passo)
			if !m.Before(limite) {
				return
			}
			if len(dias) == 0 {
				if t := m.AddDate(0, 0, i.Day()-1); t.Month() == m.Month() && !emite(t) {
					return
				}
				continue
			}
			for _, d := range dias {
				if t, ok := diaDoMes(m, d); ok && !emite(t) {
					return
				}
			}
		case "YEARLY":
			t := i.AddDate(n*passo, 0, 0)
			if t.Day() == i.Day() && !emite(t) {
				return
			}
		default:
			emite(i)
			return
		}
	}
}

// diaDoMes resolve formas como 2TU (segunda terça) e -1FR (última sexta).
func diaDoMes(mes time.Time, d string) (time.Time, bool) {
	if len(d) < 3 {
		return mes, false
	}
	w, ok := diaICS[d[len(d)-2:]]
	n, err := strconv.Atoi(d[:len(d)-2])
	if !ok || err != nil || n == 0 {
		return mes, false
	}
	t := mes.AddDate(0, 0, (int(w)-int(mes.Weekday())+7)%7+7*(n-1))
	if n < 0 {
		fim := mes.AddDate(0, 1, -1)
		t = fim.AddDate(0, 0, -(int(fim.Weekday())-int(w)+7)%7+7*(n+1))
	}
	return t, t.Month() == mes.Month()
}
