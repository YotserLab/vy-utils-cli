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
vyport gui                      # janela gráfica (binário separado: make gui)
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
make gui        # builda vyport-gui (CGO + headers X11/GL, Linux)
make install    # linka em ../bin/vyport
make install-gui# linka em ../bin/vyport-gui
make cross      # checagem de cross-compile (windows/darwin)
```

### GUI (`vyport gui`)

Janela Fyne com a mesma tabela (filtros no topo: porta, processo, protocolo,
LISTEN, sort), toggle Table/Tree, botão Kill com confirmação e ícone de
bandeja (fecha para a tray quando há StatusNotifierWatcher; senão, fecha de
vez). Flags do CLI viram o estado inicial dos filtros.

Requer CGO + headers GL/X11. Sem `-dev` instalado, aponte um sysroot:

```sh
SR=~/sysroot-fyne/root
PKG_CONFIG_PATH=$SR/usr/lib/x86_64-linux-gnu/pkgconfig \
CGO_CFLAGS=-I$SR/usr/include CGO_LDFLAGS=-L$SR/usr/lib/x86_64-linux-gnu \
go build -tags "gui x11" -o vyport-gui .
```

Testes headless da GUI: `go test -tags "gui x11" ./...` (mesmo env acima).

## Teste

```sh
go test ./...
```

## Spec

`spec/` contém a spec vy-spec (domínios `ports`, `cli` e `gui`); comentários
`// PRT-Rnn` / `// CLI-Rnn` no código apontam cada regra à implementação.
