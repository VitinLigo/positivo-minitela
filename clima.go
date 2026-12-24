package main

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

var web = &http.Client{Timeout: 15 * time.Second}

func baixa(u string, v any) error {
	r, err := web.Get(u)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("Open-Meteo respondeu %d", r.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(v)
}

// cidadeOficial lê a cidade que o app da Positivo já usa ("Cidade|País|data").
func cidadeOficial(arquivo string) (cidade, pais string) {
	b, err := os.ReadFile(arquivo)
	if err != nil {
		return "", ""
	}
	linha, _, _ := strings.Cut(string(b), "\n")
	p := strings.Split(strings.TrimSpace(linha), "|")
	if len(p) < 2 {
		return "", ""
	}
	return p[0], p[1]
}

// icone converte o código WMO para a figura do tema:
// 0 sol, 1 sol com nuvem, 2 nuvem, 3 chuva, 6 neve.
func icone(wmo int) uint32 {
	switch {
	case wmo == 0:
		return 0
	case wmo <= 2:
		return 1
	case wmo <= 48:
		return 2
	case wmo >= 71 && wmo <= 77, wmo == 85, wmo == 86:
		return 6
	default:
		return 3
	}
}

// iconeAgora troca o sol pela lua à noite.
func iconeAgora(wmo, dia int) uint32 {
	i := icone(wmo)
	if dia == 0 && i <= 1 {
		i += 4
	}
	return i
}

func buscaClima(cidade, pais string) (*Previsao, error) {
	var g struct {
		Results []struct {
			Name      string
			Country   string
			Latitude  float64
			Longitude float64
		}
	}
	// Em inglês porque o app oficial guarda o nome do país em inglês.
	if err := baixa("https://geocoding-api.open-meteo.com/v1/search?count=10&language=en&name="+url.QueryEscape(cidade), &g); err != nil {
		return nil, err
	}
	if len(g.Results) == 0 {
		return nil, fmt.Errorf("cidade não encontrada: %s", cidade)
	}
	l := g.Results[0]
	for _, r := range g.Results {
		if pais != "" && strings.EqualFold(r.Country, pais) {
			l = r
			break
		}
	}
	var f struct {
		Current struct {
			Temp *float64 `json:"temperature_2m"`
			Code int      `json:"weather_code"`
			Dia  int      `json:"is_day"`
		}
		Daily struct {
			Time []string
			Code []int     `json:"weather_code"`
			Min  []float64 `json:"temperature_2m_min"`
			Max  []float64 `json:"temperature_2m_max"`
		}
	}
	u := fmt.Sprintf("https://api.open-meteo.com/v1/forecast?latitude=%.3f&longitude=%.3f&current=temperature_2m,weather_code,is_day&daily=weather_code,temperature_2m_min,temperature_2m_max&timezone=auto&forecast_days=3", l.Latitude, l.Longitude)
	if err := baixa(u, &f); err != nil {
		return nil, err
	}
	d := f.Daily
	if f.Current.Temp == nil || len(d.Time) < 3 || len(d.Code) < 3 || len(d.Min) < 3 || len(d.Max) < 3 {
		return nil, fmt.Errorf("previsão incompleta")
	}
	p := &Previsao{Cidade: cidade, Agora: int(math.Round(*f.Current.Temp)), Icone: iconeAgora(f.Current.Code, f.Current.Dia)}
	for i := range 3 {
		t, err := time.Parse("2006-01-02", d.Time[i])
		if err != nil {
			return nil, err
		}
		p.Dias = append(p.Dias, Dia{t, int(math.Round(d.Min[i])), int(math.Round(d.Max[i])), icone(d.Code[i])})
	}
	return p, nil
}
