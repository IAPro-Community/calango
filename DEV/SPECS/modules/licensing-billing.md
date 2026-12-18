# Module: licensing-billing

Phase 3 · `cmd/calango-cloud` (services `license`, `billing`) + `internal/entitlements` on the node

## Goal
Charge for the plans and unlock paid features without making the node depend on the internet.

## License
- The Cloud issues an Ed25519-signed token: `{ account_id, plan, features[], nodes_max, exp }`, valid for 7 days, renewed automatically.
- The node validates the signature with the public key embedded in the binary. Without network, it is valid until `exp` + a 7-day tolerance.
- When it expires: the node **downgrades to Free** (paid features turn off, warnings appear). It never stops starting and never deletes data.

## Entitlements (in the core)
```go
type Entitlements struct {
    Plan        string
    VPSNodes    int
    Routines    int  // -1 = unlimited
    Projects    int
    RemoteScreen bool
    Push        bool
}
```
Checked in the service, not in the interface.

## Billing
- Stripe for web and desktop (subscription + credits).
- App Store and Google Play for purchases on the phone (via RevenueCat or direct integration).
- One source of truth for the plan in the Cloud, fed by webhooks from all three sources.

## Acceptance
- A VPS node offline for 10 days with a 7-day license keeps starting in Free mode and warns.
- A tampered token is refused.

## Implementação no node (issue #75)

Pacote `internal/license`; billing (#76) e `Entitlements` (#77) ficam fora deste recorte.

- **Formato:** `calango-license-v1.<payload>.<assinatura>`, ambos em base64url sem padding. O payload é JSON `{ v, account_id, plan, features[], nodes_max, iat, exp }` (tempos em segundos Unix; `nodes_max` = -1 para ilimitado; `plan` ∈ `pro`, `team`, `business`). A assinatura Ed25519 cobre `calango-license-v1.<payload>`, então não pode ser reaproveitada em outro formato. Token limitado a 8 KiB; `v` diferente de 1, plano desconhecido ou campos inválidos recusam a licença mesmo com assinatura válida.
- **Chave pública:** embutida no binário de release via `-ldflags "-X calango/internal/license.embeddedPublicKey=<base64>"`. Quando há chave embutida, `CALANGO_LICENSE_PUBLIC_KEY` é ignorada (com aviso no log), para que configuração não troque o emissor. Builds de desenvolvimento, sem chave embutida, usam `CALANGO_LICENSE_PUBLIC_KEY`; sem nenhuma chave, toda licença é `invalid/no_public_key` e o node roda Free. A chave privada fica só no serviço de licenças, nunca neste repositório.
- **Chave na release (#75):** a chave pública entra no build por `CALANGO_LICENSE_PUBLIC_KEY_EMBED`, base64 padrão de 32 bytes. Ela vira o `-X` acima em dois caminhos: `scripts/build-daemon.mjs` (pacotes desktop e binários) e o argumento de build `CALANGO_LICENSE_PUBLIC_KEY_EMBED` de `deploy/Dockerfile.node`, que alimenta as variantes `minimal` e `maestro` pelo mesmo estágio. Variável ausente ou vazia é build de desenvolvimento, como antes. Valor presente e malformado (não é base64 padrão, não tem 32 bytes, tem o último caractere não canônico, tem espaço ou quebra de linha; a mesma regra estrita do `ParsePublicKey`) interrompe o build, no script e no Docker, porque um binário com chave inválida recusaria toda licença. O workflow `release-image.yml` lê a variável do repositório `CALANGO_LICENSE_PUBLIC_KEY_EMBED`; sem ela, ou malformada, a publicação para antes de qualquer build, e uma tag anterior a este recorte, cujo Dockerfile ignora o argumento, é recusada. `scripts/license-embed.test.mjs` (`npm run test:release-key`) compila com pares descartáveis criados por `calango-devlicense` e confere os estados `active` e `invalid/signature`, o aviso de `CALANGO_LICENSE_PUBLIC_KEY` ignorada, o build de desenvolvimento, as chaves malformadas e a ausência da chave privada no binário e no log. `scripts/test-license-embed-docker.sh` repete a prova nas duas variantes da imagem (exige Docker, não roda na CI).
- **Passo a passo da release com licença:** (1) quem guarda a chave privada de produção entrega só a chave pública; (2) um mantenedor cria a variável do repositório `CALANGO_LICENSE_PUBLIC_KEY_EMBED` com esse valor; (3) a tag `vX.Y.Z` dispara `release-image.yml`; (4) antes de divulgar a imagem, confira com uma licença emitida pelo serviço real que o nó sobe em `active` (`GET /v1/license`). Troca de chave, geração e custódia da chave privada, cobrança (#76) e limites por plano (#77) não fazem parte deste recorte. Binários de desktop empacotados fora desta esteira só levam a chave se a variável estiver definida no ambiente do build.
- **Arquivo:** `CALANGO_LICENSE_FILE` (padrão `<CALANGO_DATA_DIR>/calango.license`). É relido a cada consulta, então uma licença renovada vale sem reiniciar. O node só lê o arquivo: nunca escreve, renomeia ou apaga nada.
- **Estados** (relógio injetável): `none` (sem arquivo), `active` (`agora < exp`), `grace` (`exp ≤ agora < exp + 7 dias`; o plano continua), `expired` (tolerância encerrada) e `invalid` (`malformed`, `signature`, `claims`, `no_public_key`, `unreadable`). Em `expired` e `invalid` o plano efetivo é `free`. Nenhum estado impede o node de iniciar ou apaga dados; os claims verificados continuam visíveis após a expiração para o aviso.
- **Leitura:** `GET /v1/license` (permissão `read`) devolve estado, plano efetivo, motivo e os campos da licença. O daemon registra no log o estado ao iniciar e a cada mudança (checagem horária).
- **Ferramenta de dev:** `go run ./cmd/calango-devlicense keygen -out dev.key` imprime a chave pública e grava a semente privada (0600, recusa sobrescrever); `issue -key dev.key -plan pro -days 7` emite uma licença de teste (`-days` negativo gera licença já vencida). Não entra na imagem do node.
- **Pendências:** renovação automática junto ao serviço de licenças (Cloud), aviso na interface, aplicação do plano pelos `Entitlements` (#77) e limite de `nodes_max` (não verificável offline).
