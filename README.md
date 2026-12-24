# Positivo Minitela by @VitinLigo_

App não oficial e gratuito para a minitela do notebook Positivo Vision R15M. Ele mostra o uso e a temperatura do processador e da placa de vídeo, memória, bateria, música com a capa no fundo e as próximas da fila, relógio e previsão do tempo.

Criado por [@VitinLigo_](https://www.tiktok.com/@vitinligo_).

![Telas Sistema, Música, Relógio e Clima, com dados de exemplo](imagens/telas.png)

**Projeto independente, sem vínculo com a Positivo.** "Positivo" e "Vision" são marcas dos seus donos e aparecem aqui só para dizer com qual notebook o app funciona. Use por sua conta e risco: gravar um visual na minitela pode travá-la.

Testado em um R15M com Windows 11. Deve funcionar no Windows 10 a partir da versão 1809 e no R15M com outros processadores, ainda sem teste. A temperatura só aparece em computadores com vídeo AMD.

## Usar
1. Baixe `PositivoMinitela.exe` em [Releases](https://github.com/VitinLigo/positivo-minitela/releases/latest) e guarde em uma pasta sua, como Documentos.
2. Feche o app oficial da minitela. Só um programa por vez consegue usar a tela.
3. Abra o programa. O Windows pode avisar que ele é desconhecido, porque não tem assinatura digital.
4. Na janela, em "Falta preparar a minitela", clique em "Gravar". Deixe o notebook na tomada. Só precisa ser feito uma vez.

O botão da minitela no teclado passa para a próxima tela. Para voltar a usar o app oficial, grave antes o visual de fábrica, pelo menu do ícone perto do relógio do Windows: ele é lido do app oficial, que precisa estar instalado. Essa volta ainda não foi testada em uma minitela de verdade.

Configuração e registro ficam em `%APPDATA%\PositivoMinitela`, ou na pasta do programa se já houver um `config.json` nela.

![Janela de configuração do app, com dados de exemplo](imagens/janela.png)

## Atualizar
O app procura versões novas neste repositório ao abrir e a cada seis horas. Quando há uma, o ícone ganha um ponto vermelho e a janela mostra "Atualizar" e "Depois". Nada é baixado sem o seu clique, e o arquivo é conferido antes da troca.

## Próximas músicas do Spotify
Aparecem sozinhas ao lado da música, sem cadastro, com o Spotify instalado no Windows. O app lê o que o próprio Spotify salva no computador e busca a ordem na página pública da playlist ou do álbum. Limites:
- No modo aleatório, só aparecem as músicas que você pôs na fila: o Spotify não salva a ordem.
- Playlists privadas, Músicas Curtidas e rádios não têm página pública. Em playlists longas, só valem as 100 primeiras músicas.
- Isso não é documentado pelo Spotify e pode parar de funcionar em uma atualização dele. Nesse caso, a tela Música continua normal, sem a lista.

Opcional: para ver a fila também no modo aleatório, use "Opções" na janela e autorize a API oficial com um Client ID seu, do site de desenvolvedores do Spotify (endereço de volta `http://127.0.0.1:43821/spotify`). A conta que cria o Client ID precisa ser Premium.

## Segurança e privacidade
- Para a fila, o código da playlist, do álbum ou da música vai para o site do Spotify. A autorização opcional só permite ler o que está tocando e a fila. Ela fica em `spotify.json`, cifrada pelo Windows para a sua conta.
- Só abre o USB 0324:0324, lê antes de escrever e só escreve em campos que existem no visual gravado.
- A gravação só começa por um pedido seu, confere o arquivo antes e escreve somente na região do visual (0x08100000).
- O som do computador é usado na hora, para mexer as barrinhas. Nada é gravado nem enviado.
- A janela de configuração só atende neste computador, com uma chave sorteada a cada execução.
- Para procurar atualizações, o app consulta o GitHub.
- Para o clima, o nome da cidade e as coordenadas dela vão para o serviço Open-Meteo. Dá para desligar.

## Compilar
`GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "-s -w -H windowsgui" -o PositivoMinitela.exe .`

Testes: `go test ./...`. Para ver a janela com dados de exemplo: `MINITELA_DEMO=1 go test -run Demo -timeout 0` e abra `http://127.0.0.1:8099/ui/?k=segredo`.

O visual compilado está em `temas/tema-proprio.acf`. As imagens dele são geradas por `tema/tema.py`, com a paleta de `tema/paleta.json`. Recompilar exige o compilador que vem no app oficial, que não está aqui por não ser deste projeto.

## Créditos
Fontes Inter e Geist Mono (SIL Open Font License). Previsão do tempo: Open-Meteo.com (CC BY 4.0). O protocolo da minitela foi estudado com a ajuda de caio-imperial/minitela-r15 e jonathan-matheus/minitela-linux, ambos MIT.
