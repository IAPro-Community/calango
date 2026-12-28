# Calango no VPS

A ideia é o nó rodar num VPS para o agente continuar trabalhando com o computador desligado. Os clientes (desktop e celular) viram controles remotos.

## Situação hoje

> [!WARNING]
> **Fundação integrada, não uma distribuição pública homologada.** Imagens, volume e instalador com Compose/Caddy foram testados em ambiente controlado (PRs #170, #174 e #183). O desktop ainda não se conecta a um nó remoto e o celular ainda não existe. Use apenas em ambiente de teste autorizado; o acesso público e o gate do piloto Web permanecem pendentes.

> [!NOTE]
> Uma instalação local construída com `docker build`, uma imagem carregada do cache ou um digest produzido pela CI não comprova uma instalação limpa oficial. O gate #72 exige a imagem publicada no registro, referenciada pelo digest imutável, e teste no servidor de referência autorizado. O gate Web #188 exige sua própria evidência de nó implantado; o gate desktop Linux #285 exige o candidato `.deb`/AppImage. Este smoke Docker local não aprova nenhum desses gates.

O que já dá para fazer:
- rodar o nó em Docker com dados persistentes;
- falar com ele pela API, usando o token local ou dispositivos pareados ([Pareamento](pareamento.md));
- usar contas Anthropic (chave de API) e, na variante `maestro`, contas Codex.

## Passo a passo validado

Executado no Linux com Docker, em rede bridge com porta publicada só em `127.0.0.1`.

### 1. Gerar a imagem

Na raiz do repositório:

```bash
docker build -f deploy/Dockerfile.node -t calango/calango .
# Alternativa com Node.js/npm para o Maestro e com o Codex CLI:
docker build -f deploy/Dockerfile.node --target maestro -t calango/calango:maestro .
```

Na imagem o nó escuta em `0.0.0.0` e o cliente Web vem desligado (`/web/` responde 401). Ligá-lo exige compilar o cliente antes do build, `CALANGO_WEB=1` e um proxy com TLS: veja [Como ligar o Web](../../DEV/WEB_PILOTO.md#41-como-ligar-o-web).

### 2. Criar a chave do cofre

No contêiner não há cofre do sistema. Sem chave, o nó para com `OS keyring unavailable`. Gere uma chave de 32 bytes num arquivo que só o usuário do contêiner (uid 65532) consiga ler:

```bash
sudo install -d -m 700 /etc/calango
head -c 32 /dev/urandom | base64 | sudo tee /etc/calango/vault.key >/dev/null
sudo chown 65532:65532 /etc/calango/vault.key
sudo chmod 400 /etc/calango/vault.key
```

Guarde uma cópia dessa chave fora do VPS, em armazenamento criptografado. **Sem ela, os segredos do cofre não voltam.** Nunca coloque a chave no backup do volume de dados.

### 3. Preparar o volume de dados

O nó grava em `CALANGO_DATA_DIR`. Sem essa variável, ele grava dentro do contêiner e os dados somem quando o contêiner é recriado. O volume novo nasce com dono `root`, então ajuste o dono uma vez:

```bash
docker volume create calango-data
docker run --rm -v calango-data:/data alpine chown 65532:65532 /data
```

### 4. Subir o nó

```bash
docker run -d --name calango --restart unless-stopped \
  -e CALANGO_DATA_DIR=/data \
  -e CALANGO_VAULT_KEY_FILE=/run/secrets/calango_vault_key \
  -v /etc/calango/vault.key:/run/secrets/calango_vault_key:ro \
  -v calango-data:/data \
  -p 127.0.0.1:7317:7317 \
  calango/calango
```

Confira:

```bash
curl -s http://127.0.0.1:7317/healthz
docker exec calango calango print-token
```

O primeiro comando responde `{"status":"ok"}`. O segundo imprime o token local; trate como senha. Recriar o contêiner com o mesmo volume e a mesma chave mantém dados e token.

Para o primeiro acesso de outro dispositivo, gere um código no servidor e digite-o no dispositivo em até 5 minutos. Ele vale uma vez:

```bash
docker exec calango calango pairing-code --scope read
```

Imagens anteriores a este comando não o reconhecem; atualize antes de usá-lo. O escopo é obrigatório: `full` (tudo, inclusive conversar com agentes), `approve_only` ou `read`. Não existe senha de administrador: quem controla o servidor gera o código.

### 5. Criar o primeiro agente sem o Desktop

O Web não cria agente, e o desktop não se conecta a um nó remoto. Num VPS montado pelo `deploy/install.sh`, use:

```bash
sudo sh deploy/prepare-agent.sh --name "Meu dia" --model MODELO --token-limit 200000
```

O script pede a chave de API da Anthropic sem mostrá-la, guarda no cofre do nó e cria o agente. Ele não chama o modelo. Rodar de novo reaproveita a conta e o agente do mesmo nome; `--keep-key` mantém a chave atual.

Agentes com conta Anthropic por chave de API só conversam: não recebem ferramentas. Para um agente **usar conectores e pedir sua aprovação** em ações externas, use uma conta Codex. Ela exige a variante `maestro` da imagem, que é a padrão do instalador:

```bash
sudo sh deploy/prepare-agent.sh --provider codex --name "Meu dia" --model MODELO --token-limit 200000
```

O login é feito pelo navegador: o comando mostra um endereço e um código. Para usar uma chave de API da OpenAI, passe `--key-stdin` e envie a chave pela entrada padrão, a partir de um arquivo protegido ou de um gerenciador de senhas; não a escreva no comando, porque ele fica no histórico. O login fica num arquivo do volume de dados, **fora do cofre**, e entra no backup do nó.

No contêiner, o Codex não consegue rodar comandos próprios: o agente age só pelos conectores que você liberar. Não afrouxe as restrições do contêiner para mudar isso; a chave do cofre fica ao alcance do mesmo usuário.

O limite do Calango é mensal e em **tokens**. Configure também um teto em dinheiro no painel do provedor.

### 6. Acesso de fora: só com TLS

A porta 7317 nunca deve ficar aberta sem TLS. Dois caminhos:

- **Proxy reverso com certificado automático** (Caddy ou Traefik). Exemplo em `deploy/Caddyfile`. Defina `CALANGO_TRUSTED_PROXIES` com o endereço do proxy; sem isso, todos os clientes atrás do proxy dividem o mesmo limite de tentativas de pareamento.
- **Rede privada** (WireGuard ou Tailscale), sem porta pública.

O instalador `deploy/install.sh` gera Compose e Caddy, configura o segredo do cofre e mantém o nó sem porta publicada. A integração com TLS interno foi testada em ambiente controlado; DNS/certificados públicos e rede privada ainda exigem homologação. Veja [Deployment](../../DEV/DEPLOYMENT.md) antes de expor qualquer serviço.

### 7. Backup e restauração

Num VPS montado pelo `deploy/install.sh`:

```bash
sudo sh deploy/backup.sh create  /root/calango.tar
sudo sh deploy/backup.sh restore /root/calango.tar
```

O nó para durante a cópia e volta em seguida. O arquivo contém conversas privadas: guarde-o cifrado e fora do VPS. Se houver conta Codex, ele contém também o login dela. A chave do cofre **não** está nele; guarde `/opt/calango/secrets/vault.key` à parte, porque sem ela os segredos não voltam.

Restaurar troca todos os dados. O script salva os atuais ao lado do backup e os devolve se o nó não abrir os dados restaurados. Faça um backup antes de cada atualização: uma versão anterior não abre um banco já atualizado.

### 8. Pré-checagem do piloto Web (somente em ambiente autorizado)

O guia manual acima é para a API. No VPS com Caddy do instalador, o Web começa
desligado: use `--enable-web` na instalação do candidato. Reinstalar sem essa flag
preserva a escolha; `--disable-web` desliga o Web sem apagar o volume. Habilitar a
interface não cria nós separados para os participantes.

Da máquina que abrirá o Web, confirme DNS e o certificado antes de parear. O comando
abaixo não envia código, cookie ou token; substitua o domínio pelo nó de teste.
Ambas as linhas devem mostrar `200`, com HTML no índice e JavaScript no asset.
Um proxy com fallback para HTML pode devolver `200` para os dois caminhos, mas isso não é um Web funcional. Não use `-k`: certificado não confiável é
motivo para interromper a homologação.

```sh
base=https://calango.example.com
for path in /web/ /web/theme-boot.js; do
  response=$(curl --silent --show-error --max-time 10 --output /dev/null \
    --write-out '%{http_code} %{content_type}' "$base$path") || exit 1
  printf '%s %s\n' "$response" "$path"
  # Ignora parâmetros como charset, mas não aceita HTML no lugar do script.
  case "$path ${response%%;*}" in
    '/web/ 200 text/html' | '/web/theme-boot.js 200 text/javascript' | \
    '/web/theme-boot.js 200 application/javascript') ;;
    *) exit 1 ;;
  esac
done
```

Se a saúde da API estiver OK mas o Web falhar, confirme a flag, os assets do candidato
e o roteamento do Caddy. Essa checagem não substitui o pareamento, a validação de
isolamento ou o [roteiro do piloto](../../DEV/WEB_PILOTO.md#5-roteiro-de-validação-visual-obrigatório-antes-do-piloto).

## Limitações conhecidas

- O Compose atual define o volume, `CALANGO_DATA_DIR` e `CALANGO_VAULT_KEY_FILE`. Precisa do `.env` e do arquivo `secrets/vault.key` preparados pelo instalador, ou da configuração manual documentada em Deployment. Não publique a porta interna do nó.
- A imagem mínima não contém Node.js/npm. A variante `maestro` contém ambos e tem instalação/atualização do Maestro testadas. Ela traz o Codex CLI, testado com uma API falsa, ainda não com conta real.
- O backup do volume Docker foi testado com o instalador real em ambiente descartável, ainda não num VPS real. Não há agendamento nem cópia automática para fora do servidor.

## Fases futuras

- Publicação e homologação externa das imagens multi-arquitetura e do instalador para VPS (#72).
- Desktop e celular conectados ao nó remoto, execução PC/VPS/auto e replicação entre nós (fase 3).
- Consumo do QR Code pelo aplicativo móvel (fases 2 e 3).
- Hospedagem gerenciada para quem não quer manter um VPS (plano pago, a definir).

## Veja também

- [`DEV/DEPLOYMENT.md`](../../DEV/DEPLOYMENT.md): modelo de implantação e requisitos de segurança.
