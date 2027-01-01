# vynfs

Relatório de saúde de mounts NFS em Go — parseia `/proc/self/mountstats`
(opções de mount, transporte `xprt`, estatísticas RPC por operação), mede
latência do ponto de montagem e pode consultar o servidor via `ssh`.
Inclui um TUI de watch (`-watch`) estilo htop, sem dependências externas.

## Uso

```sh
vynfs                       # relatório one-shot de todos os mounts NFS
vynfs -watch                # dashboard ao vivo (q para sair, r para reordenar)
vynfs -server user@host     # também consulta o servidor via ssh (sem host = root)
vynfs -v | -vv | -vvv       # verbosidade crescente
```

Sem argumentos imprime cabeçalho com nome/versão seguido do relatório.
Códigos de saída: `0` relatório ok, `1` nenhum mount NFS encontrado,
`2` erro de flag.

## O que o relatório mostra

- **Por mount**: `server:export` → ponto de montagem, opções (`vers`, `proto`,
  `rsize`/`wsize`, `timeo`, `retrans`, `hard`/`soft`), idade do mount e
  resultado do probe de latência.
- **Transporte (`xprt`)**: sockets, binds, conexões, idle time.
- **Por operação RPC**: contagem, retransmissões, RTT médio e tempo de execução.
- **Servidor** (com `-server`): uptime, `nfsd` rodando, exports e contagens de
  RPC — colhidos via `ssh`, com falha silenciosa se o host não responder.

## Build

```sh
make          # builda vynfs e linka em ../bin/vynfs
```

## Teste

```sh
go test ./...
```

## Spec

`spec/` contém a spec vy-spec (domínios `mountstats` e `cli`); comentários
`// MS-Rnn` / `// CLI-Rnn` no código apontam cada regra à sua implementação.
