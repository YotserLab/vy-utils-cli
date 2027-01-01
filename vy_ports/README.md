# vyport

Lista sockets abertos mapeados ao processo dono e mata o processo que ocupa
uma porta — "quem está na 8080? → mata o PID". Go, multiplataforma
(Linux, macOS, Windows) via [gopsutil](https://github.com/shirou/gopsutil) +
[tcell](https://github.com/gdamore/tcell).

## Uso

```sh
vyport                          # tabela: PROTO LOCAL REMOTE STATE PID USER PROCESS
vyport -listen                  # só portas escutando
vyport -port 8080               # filtra por porta (aceita lista: 80,443)
vyport -pid 1234 -proc node     # combina filtros com AND
vyport -proto udp -sort proc    # filtro por protocolo + sort
vyport -json                    # saída JSON para scripts
vyport -tree                    # árvore de processos (PPID) com sockets aninhados
vyport -watch -i 500ms          # TUI ao vivo (s sort · / search · k kill · q quit)
vyport kill 8080                # pergunta y/N e mata o(s) PID(s) na :8080
vyport kill -y -9 8080          # sem confirmação, SIGKILL
vyport -v | -vv | -vvv          # verbosidade crescente
vyport -version                 # imprime a versão
```

Exit codes: `0` ok · `1` nenhum socket / falha no kill · `2` erro de flag.

## Kill

`vyport kill <port>` resolve na hora os PIDs em `LISTEN` na porta (uma porta
pode ter vários donos: SO_REUSEPORT, dual-stack), pede confirmação
`[y/N]` por PID e envia `SIGTERM` (`-9`/`-signal KILL` para SIGKILL).
Sem `-y` e sem TTY no stdin, aborta — seguro para scripts.

## Build

```sh
make            # builda vyport
make install    # linka em ../bin/vyport
make cross      # checagem de cross-compile (windows/darwin)
```

## Teste

```sh
go test ./...
```

## Spec

`spec/` contém a spec vy-spec (domínios `ports` e `cli`); comentários
`// PRT-Rnn` / `// CLI-Rnn` no código apontam cada regra à implementação.
