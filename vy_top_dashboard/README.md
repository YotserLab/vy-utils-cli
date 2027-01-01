# vytop

Monitor de sistema estilo htop em Go — port do `dashboard.py`
(`proxmox/htop-dashboard`) para um binário estático multiplataforma
(Linux, macOS, Windows), sem dependência de interpreter/venv.

Métricas via [gopsutil](https://github.com/shirou/gopsutil) e TUI via
[tcell](https://github.com/gdamore/tcell) — que embute sua própria base
terminfo e clipa desenho nas bordas, eliminando os crashes de
`setupterm`/`addwstr` do curses.

## Uso

```sh
vytop            # abre o dashboard
vytop -i 2s      # intervalo de refresh
vytop -sort mem  # ordenação inicial: cpu|mem|pid
vytop -v         # linha de debug no rodapé (-v, -vv, -vvv)
```

## Teclas

| Tecla | Ação |
|-------|------|
| `q` / Ctrl+C | sair |
| `s` | alternar coluna de ordenação (cpu → mem → pid) |
| `r` | inverter direção |
| `/` | buscar (Enter confirma, Esc limpa) |
| `↑` `↓` `PgUp` `PgDn` `Home` `End` | navegar |
| `Enter` | enviar SIGTERM ao processo selecionado |

## Painéis

- Cabeçalho: host, uptime, load average, nº de tarefas
- CPU por core (2 colunas quando >4 cores), Mem/Swap, Disco (4 mounts),
- Rede RX/TX, Top Mem por comando (RSS + swap agregados), tabela de
  processos com coloração de sintaxe na coluna COMMAND.

## Build / testes

```sh
make build    # gera ./vytop
make install  # build + link simbólico em ../bin/vytop
make test     # go test ./...
make lint     # vet + gofmt
```
