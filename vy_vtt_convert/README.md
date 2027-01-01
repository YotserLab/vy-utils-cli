# vyvtt

Conversor de legendas WebVTT (`.vtt`) para outros formatos, em Go, sem
dependências externas.

## Formatos de saída

| Formato | Extensão | Descrição |
|---------|----------|-----------|
| `srt`   | `.srt`   | SubRip — formato mais comum de legendas |
| `txt`   | `.txt`   | Transcrição em texto puro (deduplica linhas consecutivas) |
| `ass`   | `.ass`   | Advanced SubStation Alpha (alias: `ssa`) |
| `sbv`   | `.sbv`   | SubViewer/YouTube |
| `ttml`  | `.ttml`  | Timed Text Markup Language (alias: `dfxp`) |
| `vtt`   | `.vtt`   | WebVTT normalizado (round-trip preservando tags/settings) |
| `json`  | `.json`  | JSON estruturado com timestamps em texto e ms |
| `csv`   | `.csv`   | Planilha `index,start,end,text` |

Aliases adicionais: `subrip` → srt, `webvtt` → vtt, `text`/`plain` → txt.
O valor especial `all` gera todos os formatos.

## Uso

```bash
# converte para srt (padrão) ao lado do arquivo
vyvtt legenda.vtt

# vários formatos de uma vez
vyvtt -to srt,txt,json legenda.vtt

# formato inferido pela extensão do -o
vyvtt -o saida.ass legenda.vtt

# múltiplos arquivos para um diretório de saída
vyvtt -to srt -o ./out *.vtt

# glob também funciona entre aspas (expandido pelo próprio CLI)
vyvtt -to srt "legendas/*.vtt"

# stdin → stdout
cat legenda.vtt | vyvtt -to srt -stdout

# todos os formatos
vyvtt -to all -o ./out legenda.vtt

vyvtt -formats    # lista formatos
vyvtt -version    # versão
```

## Flags

- `-to`, `-t` — formatos de saída separados por vírgula (default: inferido
  de `-o`, senão `srt`)
- `-o`, `-out` — arquivo de saída (resultado único) ou diretório (vários
  resultados); diretórios são criados se não existirem
- `-stdout` — escreve a saída no stdout (exige formato único)
- `-formats` — lista formatos suportados
- `-v`, `-vv`, `-vvv` — verbosidade progressiva no stderr: `-v` registra
  conversões, `-vv` adiciona formatos/inputs resolvidos, `-vvv` traça cada
  cue (acumulam: `-v -vv` = nível 3)
- `-version` — imprime a versão

Sem nenhum parâmetro, imprime cabeçalho (nome + versão) e a ajuda.
Arquivos com erro não abortam o lote: os demais são processados e o exit
code final é não-zero com o resumo das falhas.

## Notas de conversão

- Argumentos de entrada aceitam múltiplos arquivos e padrões glob
  (`*`, `?`, `[...]`) — expandidos pelo shell ou internamente quando o
  padrão chega literal (entre aspas, Windows etc.).

- Tags WebVTT (`<v>`, `<c>`, `<b>`, timestamps inline) são removidas e
  entidades HTML (`&amp;`, `&lt;`…) decodificadas em todos os formatos,
  exceto `vtt`, que preserva o payload original.
- Blocos `NOTE`, `STYLE`, `REGION` e metadados de cabeçalho são ignorados.
- O formato `txt` remove linhas consecutivas duplicadas — útil para
  legendas automáticas do YouTube (rolling captions).

## Desenvolvimento

```bash
make build     # compila ./vyvtt
make test      # go test ./...
make lint      # go vet + gofmt
make install   # build + symlink em ../bin/vyvtt
```

Estrutura: `main.go` (CLI), `version.go`, `internal/subtitle/` (parser +
encoders). Os encoders usam o padrão Registry/Factory (`map[string]encoder`
+ `NormalizeFormat`), o que torna adicionar um formato uma mudança de
uma linha no registry.

Compila para Linux, Windows e macOS (`GOOS=windows|darwin go build`).
