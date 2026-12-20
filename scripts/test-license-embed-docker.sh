#!/bin/sh
# Prova manual da chave pública de licença nas duas variantes da imagem do nó (#75).
# Exige Docker e Go. Usa um par de chaves descartável, criado numa pasta temporária e apagado no fim.
# Não roda na CI. Uso: sh scripts/test-license-embed-docker.sh
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
names="calango-embed-test-$$"
cleanup() {
	docker rm -f "$names-minimal" "$names-maestro" >/dev/null 2>&1 || true
	docker rmi "$names:minimal" "$names:maestro" "$names:dev" >/dev/null 2>&1 || true
	rm -rf "$work"
}
trap cleanup EXIT

cd "$root"
go build -o "$work/devlicense" ./cmd/calango-devlicense
pub_a=$("$work/devlicense" keygen -out "$work/a.key")
"$work/devlicense" keygen -out "$work/b.key" >/dev/null
"$work/devlicense" issue -key "$work/a.key" -plan pro -days 7 >"$work/a.license"
"$work/devlicense" issue -key "$work/b.key" -plan pro -days 7 >"$work/b.license"
# O runtime é UID65532: só as licenças sintéticas montadas precisam ser legíveis
# mesmo sob umask077. As sementes privadas e o diretório temporário ficam privados.
chmod 0644 "$work/a.license" "$work/b.license"

# Chaves que a validação do Go (base64 estrito) recusaria, e que a checagem em shell também precisa recusar.
noncanonical=$(node -e '
const a = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
const k = process.argv[1];
process.stdout.write(k.slice(0, 42) + a[a.indexOf(k[42]) | 1] + "=");
' "$pub_a")
[ "$noncanonical" != "$pub_a" ] || { echo "FALHA: o caso não canônico não difere da chave" >&2; exit 1; }
# O "x" final protege a quebra de linha da substituição de comando.
trailing_newline=$(printf '%s\nx' "$pub_a")
trailing_newline=${trailing_newline%x}

echo "== chaves malformadas interrompem o build"
for bad in "nao-e-chave" "$noncanonical" "$trailing_newline"; do
	if docker build -q -f deploy/Dockerfile.node --build-arg CALANGO_LICENSE_PUBLIC_KEY_EMBED="$bad" \
		-t "$names:ruim" . >/dev/null 2>"$work/ruim.log"; then
		echo "FALHA: o build com chave malformada terminou com sucesso" >&2
		docker rmi "$names:ruim" >/dev/null 2>&1 || true
		exit 1
	fi
	grep -q 'CALANGO_LICENSE_PUBLIC_KEY_EMBED' "$work/ruim.log" || { echo "FALHA: a mensagem não cita a variável" >&2; exit 1; }
done
echo "ok"

status() { # $1=container $2=licença $3=porta
	docker run -d --name "$1" -e CALANGO_VAULT_KEY="$(head -c 32 /dev/urandom | base64)" \
		-e CALANGO_ADDR=0.0.0.0:7317 -e CALANGO_LICENSE_FILE=/lic/calango.license \
		-v "$2:/lic/calango.license:ro" -p "127.0.0.1:$3:7317" "$4" >/dev/null
	i=0
	until curl -sf "http://127.0.0.1:$3/healthz" >/dev/null; do
		i=$((i + 1))
		[ "$i" -lt 60 ] || { docker logs "$1" >&2; echo "FALHA: $1 não subiu" >&2; exit 1; }
		sleep 0.5
	done
	token=$(docker exec "$1" calango print-token)
	curl -s "http://127.0.0.1:$3/v1/license" -H "Authorization: Bearer $token"
	docker rm -f "$1" >/dev/null
}

for variant in minimal maestro; do
	echo "== variante $variant"
	docker build -q -f deploy/Dockerfile.node --target "$variant" \
		--build-arg CALANGO_LICENSE_PUBLIC_KEY_EMBED="$pub_a" -t "$names:$variant" . >/dev/null
	ok=$(status "$names-$variant" "$work/a.license" "${PORT_BASE:-5424}" "$names:$variant")
	bad=$(status "$names-$variant" "$work/b.license" "${PORT_BASE:-5424}" "$names:$variant")
	printf '%s' "$ok" | grep -q '"state":"active"' || { echo "FALHA: licença da chave embutida não ficou active: $ok" >&2; exit 1; }
	printf '%s' "$bad" | grep -q '"reason":"signature"' || { echo "FALHA: licença de outra chave não foi recusada: $bad" >&2; exit 1; }
	echo "ok: active com a chave embutida, invalid/signature com outra"
done

echo "== imagem sem o parâmetro (desenvolvimento)"
docker build -q -f deploy/Dockerfile.node -t "$names:dev" . >/dev/null
dev=$(status "$names-minimal" "$work/a.license" "${PORT_BASE:-5424}" "$names:dev")
printf '%s' "$dev" | grep -q '"reason":"no_public_key"' || { echo "FALHA: build de desenvolvimento deveria ficar sem chave: $dev" >&2; exit 1; }
echo "ok"
