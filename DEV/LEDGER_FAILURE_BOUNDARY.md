# Ledger: fronteira de falha de contabilização (#60 / #113)

Uma chamada que alcançou o provider pode ter consumido tokens mesmo se a gravação local falhar. O gateway bloqueia novas reservas do agente no mesmo processo quando RecordUsage devolve erro, antes de liberar a reserva em voo. Não tenta regravar automaticamente uma transação de resultado incerto e não afeta agentes sem falha. Admissões já concedidas podem terminar; a barreira é no ponto de reserva, não uma interrupção retroativa de efeitos.

Contadores negativos ou leitura de consumo inválida recusam novas reservas. O cálculo de saldo não usa subtração que possa transbordar para saldo positivo; contagens do provider cuja soma não cabe em int64 são rejeitadas e contabilizadas como estimativa de reserva, sem alegar medição exata.

O SQLite agora implementa o journal de tentativas pré-dispatch; ver abaixo. Reiniciar o daemon não reconcilia consumo incerto, nem apaga a tentativa pendente. Não confundir com as leases de conta do SDK; o orçamento do agente pertence ao Calango. Nenhuma tarifa comercial ou chamada paga é incluída.

Teste: go test ./internal/gateway -count=1. Revisão e CI obrigatórias; não fecha #60.

## Journal durável (migração 0019)

O Store implementa AttemptJournal, selecionado automaticamente pelo gateway quando o ledger é o SQLite (como no daemon). Ledgers sintéticos sem a interface continuam válidos para testes unitários, mas não fornecem durabilidade. O journal registra ID, agente, dimensões internas, horário, provider/modelo e reserva estimada antes de Complete; não grava prompt, token ou credencial. BEGIN IMMEDIATE, chave única por agente e rechecagem do orçamento no mesmo write transaction recusam concorrência para o mesmo agente, em linha com o run ativo único do núcleo. Agentes distintos continuam independentes. A liquidação exclui exclusivamente a tentativa de escopo idêntico e insere a linha de uso numa única transação. Se qualquer passo falhar, o rollback mantém a pendência e nenhuma nova execução do agente é admitida, inclusive depois de fechar e reabrir o banco. Uma falha ambígua no commit não autoriza reexecução. O fence é um registro de tentativa, não prova que o provider foi chamado; uma parada entre commit e despacho também deixa pendência. Não existe timeout que a limpe, nem retentativa automática. O operador deve suspender o agente e verificar a evidência do provider antes de qualquer liquidação. A operação administrativa de reconciliação com autorização, auditoria e UI ainda precisa de definição; não editar/apagar a pendência manualmente para contornar a proteção. SQLite WAL synchronous=NORMAL protege restart de processo, não promete sobrevivência a perda de energia/armazenamento nem exclusão de backup. Sem nova API pública. O journal não substitui leases do SDK ou limite rígido do provider.

## Inspeção operacional de tentativas pendentes

Com o mesmo `CALANGO_DATA_DIR` do daemon, execute `calango usage-pending`. O comando consulta somente o banco existente, em SQLite `mode=ro`, sem aplicar migrações, abrir o Vault, iniciar provider ou remover pendências. Emite JSON com versão de schema da saída, IDs internos, horário, modelo/provider, estimativa de reserva e indicação `pending_or_in_flight`. A lista é um snapshot: não prova que o processo anterior parou, nem que ocorreu cobrança. Se a tabela não existir (binário/banco anterior à 0019) o comando falha explicitamente. Não existe comando de liquidação administrativa neste recorte; antes de autorizá-lo, é necessário garantir quiescência do executor anterior, definir evidência e auditoria, e impedir corrida com nova execução. Não interpretar uma tentativa pendente como falha definitiva ou autorização para repetir a ação.

A verificação antecipada `CheckUsageAttempt` recusa pendências antes de adquirir a lease da conta, sem substituir a checagem transacional final de `BeginUsageAttempt`. Uma corrida entre a leitura e o despacho continua protegida pela transação. O run e seu passo de tentativa reportam `store_error` para ErrLedger, reaproveitando o código público existente sem criar contratos novos. O SDK não oferece prova de quiescência após crash: `ReconcileExpired` exige evidência independente do host. Por isso, não expomos desbloqueio por idade da pendência, TTL ou ausência de run ativo.

## Prova integrada do núcleo (#31)

`go test ./internal/api -run TestNucleusProof -count=1` inclui o cenário `TestNucleusProofPendingUsageFencesRestart`: cria tentativa sintética, fecha/reabre o SQLite, avança para outro mês e verifica duas mensagens pela API autenticada. Ambas falham com store_error, nenhuma chama provider, nenhuma gera linha de consumo, e a pendência original permanece consultável. O relógio é controlado; isso não é uma prova de crash físico nem homologação com provider real. O teste de chain existente cobre ausência de fallback em ErrLedger.

## Smoke do binário

`scripts/daemon-smoke.mjs` verifica o comando `usage-pending` antes da criação do banco e contra o daemon em execução, sem fornecer as chaves do Vault. A consulta deve recusar banco ausente sem criar diretório, devolver JSON versão 1 com lista vazia em um banco novo e não imprimir o token. A prova de restart com pendência permanece no teste Go integrado; o smoke não injeta consumo nem chama provider.
