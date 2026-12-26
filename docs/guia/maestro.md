# Orquestrador Maestro

O [Orquestrador Maestro](https://github.com/IAPro-Community/Orquestrador-Maestro) (Apache-2.0, da IAPro Community) organiza agentes de código com regras, roteamento de skills, contexto compacto, verificação e passagem de bastão. O Calango instala e mantém o Maestro para você.

## Disponível hoje

### O que você precisa

- Node.js 20.19 ou mais novo e o `npm` no PATH (o Maestro é instalado pelo npm).
- Acesso a `registry.npmjs.org`.

### Instalar

Em **Configurações → Orquestrador Maestro**, clique em **Instalar versão V1**. O Calango:
1. baixa a versão estável da linha V1 numa pasta própria, `<pasta de dados>/maestro/versions/<versão>`, nunca na sua pasta pessoal;
2. roda a verificação do Maestro e só ativa a versão se ela passar;
3. desliga a telemetria do Maestro;
4. registra a troca de versão na auditoria.

A tela mostra a **Versão ativa** e o crédito com a licença.

### Vincular a um agente

O Maestro é opcional por agente. Na tela **Agentes**, use **Vincular ao Maestro** ou **Desvincular do Maestro**.

O Maestro usa um login do Codex **separado** do seu. O perfil ativo fica em `maestro/.codex` dentro da pasta de dados do Calango e é compartilhado pelas versões verificadas do Maestro; os diretórios de versão são usados para preparar e verificar uma atualização. O login pessoal do Codex não é copiado. Em ambiente autorizado, após instalar, faça o login nesse perfil:

```bash
CODEX_HOME="<pasta de dados>/maestro/.codex" codex login
```

A pasta de dados está em [Privacidade](privacidade.md#onde-ficam-os-dados).

### Atualizar e reverter

- **Atualizar agora** instala uma versão nova da linha V1 e verifica antes de ativar. Se a verificação falhar, a versão atual continua.
- **Reverter versão** volta para a versão anterior guardada.
- **Instalar atualizações automaticamente** vem ligado. O Calango consulta o npm uma vez por dia e nunca troca de versão com uma execução em andamento. Versões fora da linha V1 (2.x em diante) não são instaladas.

## Limitações conhecidas

- A consulta ao npm foi corrigida no PR #159 e validada com instalação automática em volume novo no PR #174. Falhas de rede ou verificação ainda podem impedir uma atualização; consulte o estado e a auditoria.
- O perfil ativo é estável; a migração de logins antigos e a execução real do Codex ainda dependem da homologação #59. Não copie credenciais entre perfis.
- A variante Docker `maestro` inclui Node.js e npm. A variante `minimal` não instala o Maestro. A `maestro` traz também o Codex CLI, sem login; a `minimal` não. Instalar o Maestro não comprova execução de agentes Codex com conta real no VPS.
- O rollback pode ser revertido pela próxima atualização automática; desligue a atualização automática antes de reverter quando precisar manter a versão anterior.
- Windows e macOS ainda exigem homologação específica.

## Fases futuras

- Homologação com sessão Codex real e política de migração de logins antigos (#59).
- A descoberta e importação de skills já existem (#88); conectar skills importadas às execuções é evolução posterior.

## Veja também

- [`DEV/ORQUESTRADOR_MAESTRO.md`](../../DEV/ORQUESTRADOR_MAESTRO.md) e [ADR 0014](../../DEV/ADR/0014-maestro-isolamento.md).
