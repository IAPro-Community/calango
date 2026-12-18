# Ledger: fronteira de falha de contabilização (#60 / #113)

Uma chamada que alcançou o provider pode ter consumido tokens mesmo se a gravação local falhar. O gateway bloqueia novas reservas do agente no mesmo processo quando RecordUsage devolve erro, antes de liberar a reserva em voo. Não tenta regravar automaticamente uma transação de resultado incerto e não afeta agentes sem falha. Admissões já concedidas podem terminar; a barreira é no ponto de reserva, não uma interrupção retroativa de efeitos.

Contadores negativos ou leitura de consumo inválida recusam novas reservas. O cálculo de saldo não usa subtração que possa transbordar para saldo positivo; contagens do provider cuja soma não cabe em int64 são rejeitadas e contabilizadas como estimativa de reserva, sem alegar medição exata.

Limite deliberado deste recorte: o bloqueio é volátil, sem API de desbloqueio. Reiniciar o daemon não reconcilia consumo incerto. O operador deve suspender o agente, conferir uso externo e ledger antes de qualquer retomada. Para garantir o fence entre restarts é necessário um journal durável de tentativas pré-dispatch, transação de liquidação e procedimento de reconciliação (incluindo falha durante commit). Não confundir com as leases de conta do SDK; o orçamento do agente pertence ao Calango. Nenhuma tarifa comercial ou chamada paga é incluída.

Teste: go test ./internal/gateway -count=1. Revisão e CI obrigatórias; não fecha #60.
