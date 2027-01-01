# Regras do projeto

Utilitários CLI em Go. Toda ferramenta deste projeto deve:

- ser escrita em Go, com boas práticas e segurança (`gofmt`, `go vet`, tratamento de erros);
- compilar em Windows, Linux e macOS — recursos específicos de SO ficam isolados via build tags, com a limitação documentada;
- ser documentada (README próprio + `-h`/`--help` completo);
- ter testes (`go test ./...` passando);
- usar versionamento semântico e Conventional Commits;
- ser configurável por flags e/ou arquivo de configuração, com defaults sensatos (precedência: flag > env > config);
- suportar `-v`/`-vv`/`-vvv` para verbosidade crescente de debug;
- sem argumentos, exibir o help precedido de cabeçalho com nome e versão; suportar `--version`;
- falhar de forma limpa: mensagens úteis, exit code ≠ 0 e shutdown gracioso em SIGINT/SIGTERM;
- aplicar padrões de projeto (GoF) apenas quando agregarem clareza.

Build/install: `make install` em cada ferramenta cria symlink do binário em `./bin/` na raiz.