package main

import (
	"strings"
	"testing"
	"time"
)

func TestCronometro(t *testing.T) {
	c, t0 := &cronometro{}, time.Unix(1e9, 0)
	em := func(s float64) time.Time { return t0.Add(time.Duration(s * float64(time.Second))) }
	c.Alterna(t0)
	if v := c.Vista(em(65.9)); v.Conta != 65 || !v.Andando {
		t.Error(v)
	}
	c.Alterna(em(70))
	if v := c.Vista(em(500)); v.Conta != 70 || v.Andando {
		t.Error(v)
	}
	c.Prepara(time.Minute)
	c.Alterna(t0)
	if v := c.Vista(em(.5)); v.Conta != 60 {
		t.Error(v)
	}
	if c.Toca(em(59)) || !c.Toca(em(61)) || c.Toca(em(62)) {
		t.Error("o aviso deve sair uma vez, no fim")
	}
	if v := c.Vista(em(70)); !v.Acabou || v.Conta != 0 {
		t.Error(v)
	}
	c.Alterna(em(80))
	if v := c.Vista(em(81)); v.Conta != 59 || v.Acabou {
		t.Error(v)
	}
}

func TestAusencia(t *testing.T) {
	var a ausencia
	if !a.muda("bloqueado", true) || a.muda("sem uso", true) || a.muda("bloqueado", false) || !a.Fora() || !a.muda("sem uso", false) || a.Fora() {
		t.Error("os motivos não se somaram direito")
	}
}

func TestAgenda(t *testing.T) {
	antes := time.Local
	time.Local, _ = time.LoadLocation("America/Sao_Paulo")
	defer func() { time.Local = antes }()
	ics := strings.ReplaceAll(`BEGIN:VCALENDAR
BEGIN:VTIMEZONE
TZID:America/Sao_Paulo
BEGIN:STANDARD
DTSTART:19700101T000000
END:STANDARD
END:VTIMEZONE
BEGIN:VEVENT
UID:a
SUMMARY:Já passou
DTSTART:20261224T100000Z
DTEND:20261224T110000Z
END:VEVENT
BEGIN:VEVENT
UID:b
SUMMARY:Reunião\, com nome
  comprido
DTSTART;TZID=America/Sao_Paulo:20261224T190000
DTEND;TZID=America/Sao_Paulo:20261224T200000
BEGIN:VALARM
SUMMARY:não é o título
END:VALARM
END:VEVENT
BEGIN:VEVENT
UID:c
SUMMARY:Aula
DTSTART;TZID=America/Sao_Paulo:20261201T080000
DTEND;TZID=America/Sao_Paulo:20261201T090000
RRULE:FREQ=WEEKLY;BYDAY=TU,FR
EXDATE;TZID=America/Sao_Paulo:20261225T080000
END:VEVENT
BEGIN:VEVENT
UID:c
SUMMARY:Aula mudou
RECURRENCE-ID;TZID=America/Sao_Paulo:20261229T080000
DTSTART;TZID=America/Sao_Paulo:20261229T100000
DTEND;TZID=America/Sao_Paulo:20261229T110000
END:VEVENT
BEGIN:VEVENT
UID:d
SUMMARY:Natal
DTSTART;VALUE=DATE:20201225
RRULE:FREQ=YEARLY
END:VEVENT
BEGIN:VEVENT
UID:e
SUMMARY:Última segunda
DTSTART:20260126T120000Z
RRULE:FREQ=MONTHLY;BYDAY=-1MO
END:VEVENT
BEGIN:VEVENT
UID:f
SUMMARY:Acabou
DTSTART:20261220T120000Z
RRULE:FREQ=DAILY;COUNT=3
END:VEVENT
BEGIN:VEVENT
UID:g
SUMMARY:Cancelado
STATUS:CANCELLED
DTSTART:20261226T120000Z
END:VEVENT
END:VCALENDAR
`, "\n", "\r\n")
	var r []string
	for _, c := range leAgenda(ics, time.Date(2026, 12, 24, 18, 0, 0, 0, time.Local), 7) {
		r = append(r, c.Inicio.Format("02 15:04 ")+c.Titulo)
	}
	quer := "24 19:00 Reunião, com nome comprido|25 00:00 Natal|28 09:00 Última segunda|29 10:00 Aula mudou"
	if g := strings.Join(r, "|"); g != quer {
		t.Errorf("\n%s\n%s", g, quer)
	}
	if l, err := linkAgenda(" webcal://exemplo.com/a.ics "); err != nil || l != "https://exemplo.com/a.ics" {
		t.Error(l, err)
	}
	if _, err := linkAgenda("http://exemplo.com"); err == nil {
		t.Error("aceitou endereço sem proteção")
	}
}
