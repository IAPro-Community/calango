// Package conformance define o contrato comum de conformidade dos adaptadores
// de modelo do Calango (issue #117). O pacote não reimplementa parsing de
// protocolo nem coordenação de cadeia: ele fixa o vocabulário que os testes de
// cada adaptador compartilham e delega a decisão de fallback ao IAPro-SDK
// (routing.CanAdvanceChain), que é a autoridade dessa regra.
//
// Contrato comum, na ordem em que os adaptadores são exercitados:
//
//  1. Disponibilidade: quando o provider não pode ser usado, a chamada falha
//     antes de qualquer requisição e o motivo é distinguível.
//  2. Autenticação: credencial recusada não é falha transitória: não habilita
//     fallback para outra conta e nunca vaza a chave.
//  3. Eventos: payload incompleto, duplicado ou fora de ordem não pode
//     corromper a contagem de tokens nem o texto entregue.
//  4. Streaming: os de texto saem na ordem do provider e apenas uma vez.
//  5. Uso: tokens medidos diferenciam de estimados; a estimativa nunca vira
//     zero silencioso.
//  6. Erros: falha de transporte, 429 e 5xx são indisponibilidade do provider.
//  7. Cancelamento: o cancelamento do chamador encerra a tentativa e impede
//     qualquer nova tentativa automática.
//  8. Fallback: só é permitido antes da saída de texto, sem efeitos
//     possíveis e sem cancelamento.
package conformance

import "github.com/IAPro-Community/IAPro-SDK/routing"

// Outcome classifica o desfecho de uma tentativa de modelo.
type Outcome string

const (
	// OutcomeSucceeded: a chamada terminou com sucesso.
	OutcomeSucceeded Outcome = "succeeded"
	// OutcomeFailedBeforeOutput: falhou sem emitir texto.
	OutcomeFailedBeforeOutput Outcome = "failed_before_output"
	// OutcomeFailedAfterOutput: falhou depois de emitir texto.
	OutcomeFailedAfterOutput Outcome = "failed_after_output"
	// OutcomeCanceled: a tentativa foi cancelada pelo chamador.
	OutcomeCanceled Outcome = "canceled"
	// OutcomeAuthFailed: a credencial foi recusada; não é transitória.
	OutcomeAuthFailed Outcome = "auth_failed"
	// OutcomeUnavailable: falha transitória do provider (rede, 429, 5xx).
	OutcomeUnavailable Outcome = "unavailable"
)

// Evidence é o que um teste de adaptador registra sobre uma tentativa.
type Evidence struct {
	// Outcome classifica o desfecho.
	Outcome Outcome
	// Chunks é quantos pedaços de texto o adaptador entregou ao host.
	Chunks int
	// BeforeDispatch indica que a falha ocorreu antes de qualquer requisição
	// ao provider (CLI ausente, conta sem login, credencial ausente).
	BeforeDispatch bool
	// EffectsPossible indica que o adaptador pode ter executado efeitos
	// externos (comandos nativos, ferramentas) antes de falhar.
	EffectsPossible bool
	// Canceled indica que o chamador cancelou a tentativa.
	Canceled bool
}

// FallbackAllowed responde se o host pode avançar para a próxima conta da
// cadeia depois desta tentativa. A regra não é reimplementada aqui: ela é
// delegada ao IAPro-SDK, o mesmo limite usado em produção.
func (e Evidence) FallbackAllowed() bool {
	return routing.CanAdvanceChain(routing.ChainBoundary{
		Authorized:      true,
		Retryable:       e.Outcome == OutcomeUnavailable || e.Outcome == OutcomeFailedBeforeOutput,
		Canceled:        e.Canceled || e.Outcome == OutcomeCanceled,
		OutputEmitted:   e.Chunks > 0,
		BeforeDispatch:  e.BeforeDispatch,
		EffectsPossible: e.EffectsPossible,
	})
}
