# Regras de responsabilidade: Calango × IAPro-SDK × Nexus

## Premissa absoluta

Nunca replicar no Calango o que é do IAPro-SDK ou do Nexus. O que existe — ou deveria existir — no SDK ou no Nexus deve ser **consumido, não duplicado**.

Qualquer tentativa de implementar no host (Calango) uma lógica que já mora ou deve morar no SDK/Nexus cria divergência de processos, fragiliza a manutenção e viola o contrato de responsabilidade.

## Quem é dono de quê

| Domínio | Dono | O Calango faz |
|---------|------|-------------|
| Identidade verificada, normalização de quota, elegibilidade de fallback, coordenação de lease gerenciada | IAPro-SDK | Consome via `routing.VerifiedAccount`, `routing.AssessPrimary`, `routing.CanAdvanceChain` |
| Limpeza de descendentes (matar processo + árvore no cancelamento) | IAPro-SDK (`providers/process/run.go`) | Consome via `process.Options{ProcessGroup: true}` / `process.RunWithOptions` (integrado no pin `7ff06ee`) |
| Contrato de conformidade comum de adaptadores | IAPro-SDK (`providers/conformance`) | Consome o vocabulário de desfecho; não reimplementa suíte de testes |
| Contagem de uso monotônica em parser de streaming | IAPro-SDK (adaptadores de streaming) | Consome; não reimplementa contagem |
| Observações Git, worktrees e rascunhos de commit | IAPro-SDK (`gitops`) | Consome por `pty.Manager.ObserveGit`; mantém autorização owner/device e política de diretórios. |
| Autorização, contabilidade durável, isolamento de processo | Calango (host) | Mantém: aprovações, vault, uso, executor de rotinas |
| Orçamento, política de lançamento, sandbox, aprovação | Calango (host) | Mantém: gateway de aprovação, políticas de turn, execução isolada |
| Independent Codex RPC, quota parser, version cache, identity-hint, idle freshness (do Nexus) | Nexus (removido no Nexus #243) | Nunca reimplementar no Calango |

## Regras de operação

1. **Antes de escrever qualquer código no host**, verificar se a lógica já existe no SDK ou no Nexus.
2. **Se existe no SDK/Nexus**: consumir via interface pública, nunca copiar implementação para o host.
3. **Se não existe mas deveria**: propor patch ao SDK (documentar em `DEV/SDK_PATCH_PROPOSALS.md`) e manter no host apenas o mínimo temporário, com comentário vinculando a proposta.
4. **Se é do Nexus**: nunca importar para o Calango. O Calango tem sua própria arquitetura de host; paridade parcial com Nexus não é justificativa para copiar código.
5. **Credenciais**: nunca copiar provider credentials ou usar account switching para burlar limites do provider (regra de `DEV/CAPACITY_ACCEPTANCE.md`).
6. **Qualquer agent** que forçar duplicação de lógica do SDK/Nexus no host deve ser interrompido e o código revertido.

## Estado atual do host (pós-migração `IAPro-SDK`)

Os arquivos temporários `internal/harness/process_group_{unix,windows}.go` já foram
removidos após a adoção integral de `IAPro-SDK/providers/process` (`Start` e
`RunWithOptions` com `ProcessGroup: true`) para turnos de modelo, probes de quota
e `login status`.

A prova de que a descendência morre está em `internal/harness/codex_descendants_test.go`
e no próprio `IAPro-SDK/providers/process` nas três plataformas da matriz nativa.

## Consequência de descumprimento

Qualquer PR que introduza lógica duplicada do SDK/Nexus no host será rejeitado na revisão. A responsabilidade de evitar divergência é de quem escreve e de quem revisa.
