# ADR 0021 — Fronteira de execução dos harnesses

Status: proposto, revisão humana necessária · Refs #113, #53, #54, #57, #117, #128.

## Matriz de garantias atuais

| Capacidade | Anthropic API direta | Codex CLI |
|---|---|---|
| Ferramentas MCP Calango | Não executa ferramentas | Gateway por turno; grants e aprovação de escrita |
| Comandos nativos | Não executa | CLI e sandbox próprio; não passam pelo gateway |
| Filesystem | Sem ferramenta local | workspace-write; leitura e isolamento dependem do CLI/OS |
| Rede | HTTP ao provedor | Política do CLI/OS; não é controlada pelo MCP |
| Orçamento | Reserva + max_tokens enviado | Reserva e ledger; limite rígido de saída não comprovado |
| Cancelamento | Contexto da requisição | Cancela o CLI e a árvore de processos que ele criou (grupo POSIX; job object no Windows a partir do SDK `7ff06ee`) |
| Credenciais | Chave de conta via vault | Login local e CODEX_HOME; ambiente deve ser explicitamente filtrado |

## Evidência da limpeza de descendentes

O cancelamento de um turno Codex leva com ele os processos que o CLI criou.
A prova é executável e roda nas três plataformas da matriz nativa:

| Prova | Plataforma | O que fixa |
|---|---|---|
| `TestCodexCancellationStopsDescendants` (`internal/harness`) | Linux, Windows, macOS | o filho criado pelo CLI falso morre com o turno cancelado — este é o caminho de turno, executado pelo runner do SDK com `ProcessGroup: true` |
| `TestWindowsCancellationKillsDescendants` (`internal/harness`) | Windows | o caminho de comando que não é turno: o callback de cancelamento do host encerra o CLI e a árvore abaixo dele |
| `TestWindowsDirectChildKillLeavesDescendant` (`internal/harness`) | Windows | controle negativo: matar só o CLI deixa o filho vivo, o que prova que a asserção principal não é vazia |

O dono da mecânica dos turnos de modelo é o IAPro-SDK (`providers/process`,
opção `ProcessGroup`): grupo de processos no POSIX, job object no Windows. O
Calango consome a opção pública e não mantém uma segunda implementação para
esse caminho. O comando que não é turno (`codex login status`) ainda cancela
pelo callback do host, e essa é a mecânica mínima restante, registrada como
Proposta 4 em `DEV/SDK_PATCH_PROPOSALS.md`. Ver `DEV/REGRAS_SDK_NEXUS.md` para
a fronteira.

Limitação que permanece: um processo que se desliga da árvore (ou que sai do
grupo) escapa da limpeza, como em qualquer isolamento por grupo de
processos.

ReadOnlyHint é uma declaração do servidor MCP, não prova ausência de efeito. Conectores devem ser previamente confiáveis e autorizados. Ações externas de resultado ambíguo não podem ser repetidas automaticamente.

## Proposta de política

- Ambiente de CLI por allowlist; nenhuma chave Calango, token de outro turno, chave de API ou token Git herdado. Token MCP atual é injetado exclusivamente para o turno. Login por conta configurada. Não aceitar credencial implícita de ambiente como identidade de conta.
- O PR #135 deve preservar esta política quando migrar command factory ao SDK. Não criar segundo parser/runtime.
- Não prometer autorização de todos os comandos nativos. Até prova de isolamento, execução autônoma irrestrita não está homologada. Definir perfil somente leitura e perfil workspace explicitamente consentido; validar flags e limites contra versões reais dos providers antes de ativar.
- Não prometer limpeza de descendentes sem testes nativos. SDK deve ser autoridade de runtime comum; host Calango retém decisão de permissões, orçamento e auditoria.
- Não prometer confidencialidade contra processo malicioso rodando como o mesmo usuário; ambiente filtrado não impede leitura de arquivos, sockets, credenciais ou outras capacidades acessíveis ao usuário do processo.

## Gates restantes

Fixtures: ambiente, segredo, isolamento de contas, revogação, cancelamento antes/durante output, ausência de recibo, política de fallback. **Homologação Windows do processo e descendentes: feita na matriz nativa** (`ci-nativa`, três plataformas, com `go test -race`; ver a seção de evidência acima) — falta apenas a homologação manual de hardware real. Codex/Anthropic real com orçamento explícito. Linux/macOS antes de anunciar suporte. Aprovação dos perfis, comunicação dos limites na UI e documentação pública. Sem fechamento de #113/#41 apenas por CI verde.

## Falha inesperada no adapter (#113)

Um panic síncrono do adapter ou do callback de streaming após a entrada em `Complete` é uma falha de despacho de resultado incerto. O gateway não registra o valor bruto do panic, contabiliza a reserva como estimativa quando não há medição, preserva a classificação conservadora de efeitos e finaliza a admissão após o ledger. A política existente de contas dedicadas mantém o fence em erros ambíguos. Não é evidência de quiescência nem autorização para fallback. O recorte não contém panics de goroutines independentes, encerramento do processo ou falhas do ledger; esses casos continuam sujeitos à reconciliação e aos limites documentados.
