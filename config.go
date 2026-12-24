package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

type Config struct {
	Cidade      string `json:"cidade"`  // vazio = usa a do app oficial
	Brilho      uint32 `json:"brilho"`  // 5 a 100
	Pagina      uint32 `json:"pagina"`  // 1 a 7
	Rodizio     bool   `json:"rodizio"` // troca de página sozinho
	RodizioPags []int  `json:"paginas_do_rodizio"`
	RodizioSegs int    `json:"segundos_por_pagina"`
	CapaFundo   bool   `json:"capa_no_fundo"`
	Desfoque    int    `json:"desfoque_da_capa"` // 0 a 100
	BrilhoCapa  int    `json:"brilho_da_capa"`   // 30 a 100
	Clima       bool   `json:"clima"`
	Tema        string `json:"tema"`                    // o que está gravado na tela: "fabrica", ou "proprio" até "proprio4"
	GravarTema  string `json:"gravar_tema,omitempty"`   // pedido de gravação, vale uma vez só
	Adiada      string `json:"versao_adiada,omitempty"` // atualização que a pessoa deixou para depois
	Nota        string `json:"nota"`                    // aparece no Painel quando não há música
}

func padrao() Config {
	return Config{Tema: "fabrica", Brilho: 75, Pagina: 2, RodizioPags: []int{2, 3, 4}, RodizioSegs: 15, CapaFundo: true, Desfoque: 25, BrilhoCapa: 85, Clima: true}
}

func versaoTema(tema string) int {
	return map[string]int{"proprio": 1, "proprio2": 2, "proprio3": 3, "proprio4": 4}[tema]
}

func (c *Config) corrige() {
	if versaoTema(c.Tema) == 0 {
		c.Tema = "fabrica"
	}
	c.Brilho = min(max(c.Brilho, 5), 100)
	if c.Pagina < 1 || int(c.Pagina) > len(nomesPaginas(c.Tema)) {
		c.Pagina = 2
	}
	c.RodizioPags = slices.DeleteFunc(slices.Clone(c.RodizioPags), func(p int) bool { return p < 1 || p > len(nomesPaginas(c.Tema)) })
	if len(c.RodizioPags) == 0 {
		c.RodizioPags = []int{2, 3, 4}
	}
	c.BrilhoCapa = min(max(c.BrilhoCapa, 30), 100)
	c.Desfoque = min(max(c.Desfoque, 0), 100)
	c.RodizioSegs = max(c.RodizioSegs, 5)
}

// trocaTema acerta as páginas quando outro visual é gravado, mantendo as escolhas.
func (c *Config) trocaTema(novo string) {
	antes := c.Tema
	c.Tema = novo
	switch {
	case novo == antes:
	case novo == "fabrica":
		c.Pagina, c.RodizioPags = 2, []int{2, 3, 4}
	case antes == "fabrica":
		c.Pagina, c.RodizioPags = 1, []int{1, 2, 3, 4}
	}
	c.corrige()
}

type Guarda struct {
	mu   sync.Mutex
	c    Config
	path string
}

func abreConfig(dir string) *Guarda {
	g := &Guarda{c: padrao(), path: filepath.Join(dir, "config.json")}
	b, err := os.ReadFile(g.path)
	if err == nil {
		c := padrao()
		if err := json.Unmarshal(b, &c); err != nil {
			// Não sobrescreve um arquivo que a pessoa editou com erro.
			os.Rename(g.path, g.path+".com-erro")
		} else {
			g.c = c
		}
	}
	g.c.corrige()
	g.salva()
	return g
}

func (g *Guarda) salva() {
	b, _ := json.MarshalIndent(g.c, "", "  ")
	os.WriteFile(g.path, b, 0o600)
}

func (g *Guarda) Le() Config {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.c
}

func (g *Guarda) Muda(f func(*Config)) {
	g.mu.Lock()
	defer g.mu.Unlock()
	f(&g.c)
	g.c.corrige()
	g.salva()
}
