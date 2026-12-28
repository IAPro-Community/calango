# Fechamento do candidato Linux

## Inventário de 28/12/2026

A coleta paginada identificou 92 issues e zero PRs no Calango, e 12 issues e um PR no IAPro-SDK. O inventário detalhado anterior continua em [STATUS.md](STATUS.md). A auditoria de paridade do SDK #37 continua aberta como rascunho e depende da evidência cruzada da #36.

| Calango | Estado | Critério restante |
|---|---|---|
| #419 | Implementar prova | Dois runs da tarefa preservados após reinício do daemon |
| #430 | Integrado | PR #445 em `12497bb`, com regressão da marcação como lida |
| #431 | Implementar | Busca paginada por título e agente, isolada por titular |
| #432 | Implementar | Favoritos, filtros e agrupamento duráveis |
| #433 | Implementar | Duplicação de parâmetros sem copiar acessos ou histórico |
| #434 | Implementar prova | Dois titulares e persistência após reinício |
| #435 | Implementar | Vínculos de projeto e atribuição de consumo isolada |
| #436 | Implementar | Pastas recolhíveis e aviso de limite na árvore |
| #437 | Revisão visual | Comparar o editor com o frame A2 |
| #438 | Implementar | Descartar prévia sem persistência e testar falha de geração |
| #439 | Implementar | Traduzir avisos e nomes exibidos na prévia |
| #440 | Implementar | HTTPS obrigatório para pareamento fora de loopback |
| #441 | Implementar | Validar revogação de códigos pendentes no startup |
| #442 | Implementar | API exige escopo explícito como o CLI |
| #443 | Implementar | Fixar bases das imagens por digest |
| #444 | Implementar documentação | Instalação oficial exige imagem de registro por digest |

## Critério de plataforma

Homologação em Linux x86_64. O cenário de instalação do `.deb` usa Ubuntu 24.04 e Debian 12. O AppImage exige execução com o sandbox ativo em ambiente compatível. Menu, atalho, bandeja, autostart, cofre, atualização sobre build anterior e recuperação continuam no roteiro. Atualização automática assinada e multiplataforma permanece na #125.

## Referências de integração

A branch de trabalho do Calango parte de `61fd37a`. A referência `develop` é `12497bb`; a integração precisa reconciliar mudanças sobrepostas dos PRs incorporados por squash. O SDK parte de `acdcf59`; a referência `main` avançou para `3cb0205`. O par final e os totais de prova serão registrados após a integração.
