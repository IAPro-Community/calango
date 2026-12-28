# Pacotes do desktop para Linux e macOS

Pacotes do desktop Electron com o daemon `calango` embutido (issue #40, F1-T25b). O Linux gera `.deb` e AppImage x64, validados em contêiner limpo. O macOS tem o DMG configurado, mas **depende de credenciais Apple**: assinatura e notarização estão desligadas e nada para macOS foi gerado nem testado em Mac real.

Nenhum pacote é assinado nem tem atualização automática. A CI não publica nenhum deles em Releases.

## Linux

### Gerar

Requisitos: Go 1.26+, Node 22.12+ e Linux x64. O electron-builder baixa o Electron, o `appimagetool` e o `fpm` das fontes oficiais dele (cache em `~/.cache/electron` e `~/.cache/electron-builder`); nada é instalado no sistema.

```bash
npm ci
npm run desktop:package:linux
```

O comando compila `bin/linux-x64/calango` (`scripts/build-daemon.mjs`: `CGO_ENABLED=0`, `-trimpath`, sem build id), o main/preload e o renderer, gera `apps/desktop/release/Calango-<versão>-linux-amd64.deb` e `Calango-<versão>-linux-x86_64.AppImage` e, no fim, roda `scripts/verify-desktop-package.mjs` sobre `release/linux-unpacked/resources`. A configuração está em `apps/desktop/electron-builder.yml`; a versão vem de `apps/desktop/package.json`.

### Conteúdo do `.deb`

| Caminho | Conteúdo |
|---|---|
| `/opt/Calango/calango-desktop` | shell Electron (não se chama `calango` para não confundir com o daemon) |
| `/usr/bin/calango-desktop` | link via `update-alternatives` |
| `/opt/Calango/resources/app.asar` | main, preload e renderer compilados, sem `node_modules` |
| `/opt/Calango/resources/bin/calango` | daemon Go (executável) |
| `/opt/Calango/resources/legal/` | `LICENSE`, `NOTICE` e `third_party/` integrais (inclui `iapro-sdk` e `agenticos`) |
| `/opt/Calango/LICENSE.electron.txt`, `LICENSES.chromium.html` | licenças do Electron e do Chromium |
| `/usr/share/applications/calango-desktop.desktop` e ícone 512 px | entrada de menu |

Pacote `calango-desktop`, licença `AGPL-3.0`. Dependências: as padrão do electron-builder mais `libgbm1` e `libasound2t64 | libasound2 (>= 1.0.17)`. Sem as duas o Electron 45 não abre em instalação sem Recommends; sem a versão na ALSA, o apt do Ubuntu 24.04 escolhe `liboss4-salsa-asound2` e o app quebra com `undefined symbol: snd_device_name_get_hint`. Os dois problemas apareceram no teste em contêiner.

O AppImage leva o mesmo conteúdo em `resources/` (conferido com `--appimage-extract` + `verify-desktop-package.mjs`). O launcher versionado `apps/desktop/scripts/AppRun` e `appImage.executableArgs: []` removem o padrão do electron-builder que acrescentava `--no-sandbox`. O launcher preserva os argumentos e o código de saída do Electron, sem desativar silenciosamente o sandbox quando namespaces de usuário não estiverem disponíveis. Nesse caso a abertura deve falhar; usar o `.deb` com o sandbox configurado pelo sistema, nunca contornar a falha com uma flag de bypass.

### Gate de licenças

- `scripts/verify-desktop-package.mjs --resources <pasta resources>` falha se `LICENSE`, `NOTICE` ou qualquer arquivo de `third_party/` faltar ou divergir byte a byte do repositório, ou se `bin/calango` faltar ou não for executável. Roda no fim de `package:linux` e `package:mac`.
- `scripts/verify-desktop-package.test.mjs` (em `npm run contracts:check`) testa o gate com pacotes falsos (completo, sem o `NOTICE` do IAPro-SDK, `LICENSE` alterada, sem daemon, daemon sem `+x`) e confere que o `electron-builder.yml` copia os arquivos legais e o daemon em Windows, Linux e macOS, e que o macOS segue sem assinatura nem notarização.

### Validação em contêiner

```bash
npm run desktop:package:linux:test            # debian:12 e ubuntu:24.04
bash scripts/test-linux-package.sh <atual.deb> <anterior.deb>
```

Sem `.deb` anterior, o script reempacota o atual com a versão `<versão>~anterior` para exercitar a atualização pelo dpkg. Em cada imagem ele:

1. instala a versão anterior sem Recommends, sobe o daemon instalado como usuário comum (chave de cofre aleatória, pasta temporária), cria um item sintético no cofre pela API e para;
2. atualiza para o `.deb` atual e confere versão, arquivos, link em `/usr/bin`, `Exec` do `.desktop`, ausência de arquivo gravável por qualquer usuário, licenças integrais e `ldd` sem bibliotecas faltando;
3. sobe o daemon sobre os dados da versão anterior e o reinicia: o mesmo token autentica a consulta ao item do cofre, sem expor seu valor na API nem registrar segredos nos logs;
4. abre o app instalado em Xvfb e confere que ele sobe `resources/bin/calango`, que `/healthz` responde e que `~/.config/Calango Desktop/logs/daemon.log` existe sem o token;
5. faz `apt-get purge` e confere que `/opt/Calango`, o link, a alternativa, o `.desktop` e o ícone sumiram e que o checksum da base do usuário não mudou.

O job `desktop-linux-package` roda o empacotamento e esse teste, extrai e verifica o AppImage e disponibiliza os dois pacotes, com `ORIGEM.txt` e `SHA256SUMS`, temporariamente no artefato `calango-linux-interno-nao-assinado-x64` (Actions, 14 dias). O job não entrou no `quality-gate`.

### Comparar duas builds reais antes de testar na sessão Linux

Baixe os dois ZIPs de runs bem-sucedidas da `develop` com SHAs distintos, em pastas separadas. Antes de descompactar cada ZIP, calcule seu `sha256sum` e compare com o digest do artefato publicado na página da execução do GitHub Actions (não com o manifesto dentro do ZIP). Confira também o commit e a run de origem; se não conseguir confirmar ou houver divergência, não extraia nem instale. Só depois confira `sha256sum --check SHA256SUMS`, no diretório dos pacotes extraídos, e registre os SHAs, runs e checksums. Confira `dpkg-deb -f arquivo.deb Version` para ambos.

- Versões de pacote diferentes, anterior menor: `bash scripts/test-linux-package.sh <atual.deb> <anterior.deb>`.
- Mesma versão, builds diferentes: `bash scripts/test-linux-package.sh <atual.deb> <anterior.deb> --same-version-distinct-builds`. O teste compara o daemon e o app empacotado e recusa cargas idênticas; roda a reinstalação via apt sem alterar versões.

O segundo caminho comprova preservação de estado entre builds no contêiner. A prova cobre reinstalação entre builds no contêiner. O job padrão de empacotamento mantém a comparação com o pacote reempacotado. A CI `Reinstalação entre builds Linux`, executada em PRs que tocam o script ou o próprio workflow, compila a revisão histórica `627cffd` e o commit de integração do PR em runners independentes. Confere a origem, os checksums e a carga que o apt realmente instalou antes dos testes de continuidade no Ubuntu. Isso não valida uma sessão gráfica ou um keyring reais.

### Testar em Linux x86_64

Nas Actions do commit escolhido, baixe o ZIP do artefato `calango-linux-interno-nao-assinado-x64` de uma execução bem-sucedida da `develop`. **Não descompacte nem instale manualmente antes de confirmar a origem do ZIP.** Para percorrer os itens da #285 e gerar o relatório sem dados pessoais, use o roteiro abaixo com o ZIP original:

```bash
bash scripts/gate-beta-linux.sh "calango-linux-interno-nao-assinado-x64.zip"
```

O roteiro requer `python3` e `unzip` (com `gh` para comprovação automática da origem). Cria uma cópia temporária do ZIP, valida a lista de entradas e lê apenas `ORIGEM.txt` (até 1 KiB de conteúdo), sem descompactar o restante. Confere o digest publicado pela CI antes de extrair o pacote; se a consulta não estiver disponível, exige confirmação explícita da pessoa no GitHub, registrada como verificação declarada, não automática. Uma divergência conhecida não admite essa alternativa. Após a extração, verifica o conteúdo e os checksums; se algo divergir, para sem sugerir a instalação. Siga a instrução de instalação exibida pelo roteiro somente depois dessas verificações. Após a pausa para instalação, o roteiro confere se o estado dpkg é `install ok installed`, se a versão coincide com a do `.deb` e se os registros `md5sums` instalados coincidem com os do candidato, independentemente da ordem das linhas. Em separado, roda `dpkg --verify calango-desktop` (somente leitura) e exige saída vazia e sucesso. Isso confere os arquivos cobertos pelos MD5 registrados, não todos os arquivos do pacote, nem identidade criptográfica robusta dos bytes. O roteiro não instala nada por conta própria e o que não for demonstrado fica pendente.

A leitura prévia do índice do ZIP ainda consome memória proporcional ao diretório central do arquivo. Esse roteiro verifica a origem e impede a extração integral antes da confirmação; não é uma proteção geral contra arquivos malformados de tamanho arbitrário.

Para testar a atualização, comece com um pacote anterior cuja origem e integridade já tenham sido validadas e que esteja instalado. Abra o menu **Calango Desktop**, crie dados descartáveis e execute o roteiro acima com o ZIP do pacote novo para instalar por cima. A pergunta sobre atualização por cima só aparece se havia estado dpkg realmente instalado, dados, manifesto anterior distinto do candidato e verificação dos arquivos cobertos sem diagnóstico; depois, o candidato também precisa passar pelas conferências de estado, versão, manifesto e arquivos. Uma versão diferente ou uma ordem de linhas diferente com os mesmos registros do manifesto não demonstra outra build. Não registre atualização por cima como demonstrada se essas condições não forem atendidas. Verifique se o app abre pela entrada de menu, se os dados continuam disponíveis e se uma operação que usa o cofre funciona no keyring da sessão. Registre versão do sistema, versão anterior e atual e resultados, sem anexar tokens ou dados pessoais. Instalação e atualização na sessão gráfica Linux e a integração com seu keyring não são comprovadas pelo contêiner.

## macOS (pendente de credenciais)

`apps/desktop/electron-builder.yml` já define DMG x64 e arm64, `hardenedRuntime`, daemon `bin/darwin-<arch>/calango` em `Contents/Resources/bin/calango` e os arquivos legais. Para não assinar por engano, `identity: null` e `notarize: false`; o artefato se chama `Calango-<versão>-mac-<arch>-nao-assinado.dmg`.

`npm run desktop:package:mac` só gera o DMG em macOS. No Linux, `electron-builder --mac dir --x64 --arm64` montou os dois `Calango.app`, e `verify-desktop-package.mjs` passou nos dois, com o daemon Mach-O da arquitetura certa. DMG, assinatura, notarização, instalação e atualização em Mac real continuam pendentes.

Para fechar o macOS da #40:

1. Conta Apple Developer com certificado **Developer ID Application** e credencial de notarização (API key do App Store Connect ou Apple ID com senha de app e Team ID), guardados só no ambiente protegido de release, nunca em PR de fork.
2. Trocar `identity: null` e `notarize: false` pela configuração assinada, com entitlements do hardened runtime para o Electron e para o daemon embutido (que também precisa ser assinado).
3. Gerar em runner macOS, conferir com `codesign --verify --deep --strict`, `spctl -a -vv` e `xcrun stapler validate`, instalar e atualizar em Mac limpo (Intel e Apple Silicon).
4. Atualizar o teste do gate (`identity`/`notarize`) junto com a mudança.

## Limitações

- Sem assinatura (Linux e macOS) e sem atualização automática; atualizar é instalar o pacote novo por cima.
- Só x64 no Linux. arm64 fica para depois.
- A remoção mantém os dados (`~/.config/calango`, `~/.config/Calango Desktop`) e a chave no keyring; a exclusão de dados é a #46. O keyring real do Linux não entra no teste em contêiner (ver #55).
- `appId` (`io.github.iapro-community.calango`) e `maintainer` do `.deb` são provisórios até a decisão de domínio (#44).
- O teste em contêiner precisa de Docker e baixa imagens e pacotes do Debian/Ubuntu.
