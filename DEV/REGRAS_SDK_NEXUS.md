# Regras de responsabilidade: Calango × IAPro-SDK × Nexus

## Premissa absoluta

Nunca replicar no Calango o que é do IAPro-SDK ou do Nexus. O que existe — ou deveria existir — no SDK ou no Nexus deve ser **consumido, não duplicado**.

Qualquer tentativa de implementar no host (Calango) uma lógica que já mora ou deve morar no SDK/Nexus cria divergência de processos, fragiliza a manutenção e viola o contrato de responsabilidade.

## Quem é dono de quê

| Domínio | Dono | O Calango faz |
|---------|------|-------------|
| Identidade verificada, normalização de quota, elegibilidade de fallback, coordenação de lease gerenciada | IAPro-SDK | Consome via `routing.VerifiedAccount`, `routing.AssessPrimary`, `routing.CanAdvanceChain` |
| Limpeza de descendentes (matar processo + árvore no cancelamento) | IAPro-SDK (`providers/process/run.go`) | Consome via `RunOptions.ProcessGroup` / `RunWithOptions` (patch proposto em `DEV/SDK_PATCH_PROPOSALS.md`) |
| Contrato de conformidade comum de adaptadores | IAPro-SDK (`providers/conformance`) | Consome o vocabulário de desfecho; não reimplementa suíte de testes |
| Contagem de uso monotônica em parser de streaming | IAPro-SDK (adaptadores de streaming) | Consome; não reimplementa contagem |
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

## Estado atual do host (o que está temporário e deve migrar)

| Arquivo no host | O que faz | Deve ir para | Status |
|-----------------|-----------|--------------|--------|
| `internal/harness/process_group_unix.go` | Matar processo + grupo no cancelamento (POSIX) | SDK `providers/process` | Temporário, patch proposto em `DEV/SDK_PATCH_PROPOSALS.md` |
| `internal/harness/process_group_windows.go` | Matar processo + descendentes no cancelamento (Windows) | SDK `providers/process` | Temporário, patch proposto em `DEV/SDK_PATCH_PROPOSALS.md` |

## Consequência de descumprimento

Qualquer PR que introduza lógica duplicada do SDK/Nexus no host será rejeitado na revisão. A responsabilidade de evitar divergência é de quem escreve e de quem revisa.
