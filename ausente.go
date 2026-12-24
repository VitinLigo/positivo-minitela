package main

import "sync"

// ausencia junta os motivos para a minitela ficar apagada.
type ausencia struct {
	mu      sync.Mutex
	motivos map[string]bool
	escura  bool // a tela já recebeu o pedido de apagar
}

// muda anota ou tira um motivo e diz se a tela deve trocar de estado.
func (s *ausencia) muda(motivo string, liga bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	antes := len(s.motivos) > 0
	if liga {
		if s.motivos == nil {
			s.motivos = map[string]bool{}
		}
		s.motivos[motivo] = true
	} else {
		delete(s.motivos, motivo)
	}
	return antes != (len(s.motivos) > 0)
}

func (s *ausencia) Fora() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.motivos) > 0
}

func (s *ausencia) poeEscura(v bool) {
	s.mu.Lock()
	s.escura = v
	s.mu.Unlock()
}

func (s *ausencia) Escura() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.escura
}
