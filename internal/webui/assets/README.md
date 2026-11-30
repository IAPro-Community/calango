O build do cliente Web é copiado para esta pasta por `npm run web:build`
(`node scripts/build-web.mjs`), que roda o Vite em `apps/web` e substitui o conteúdo
gerado. Este README existe só para o `go:embed` compilar antes do primeiro build; o
resto da pasta é gerado e não é versionado.