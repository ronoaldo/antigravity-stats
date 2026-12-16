# Antigravity Stats

> **[🇺🇸 Read in English](README.md)**

Dashboard local de observabilidade e ferramenta CLI de resumo para sessões do **Antigravity**, **Antigravity CLI** e **Antigravity SDK**. Construído exclusivamente com a biblioteca padrão do Go e sem dependências externas de runtime em JavaScript.

## Funcionalidades

- **Descoberta local multi-origem**: Lê metadados de sessões (`conversation_summaries.db` via CLI `sqlite3` quando disponível), logs de transcrição (`brain/<id>/.system_generated/logs/transcript.jsonl` ou `transcript_full.jsonl`), títulos de fallback (`annotations/*.pbtxt`) e metadados de modelo (`conversations/<id>.db` ou `.pb`).
- **Hierarquia Pai / Subagentes**: Vincula automaticamente sessões de subagentes à conversa principal, calcula totais consolidados da subárvore e oferece visualização **Hierárquica** (expansível) ou em **Lista plana**.
- **Análise de tokens e custo estimado de API**: Contabiliza tokens de entrada (*input*), leitura de cache (*cache read*) e saída (*output*), economia de cache e valor estimado em USD por modelo (com suporte a sobrescrita via JSON na flag `-pricing`).
- **Métricas de turnos e tempo de parede (*wall time*)**: Contabiliza turnos de usuário/modelo, chamadas de ferramentas (*tool calls* e ranking), tempo ativo (*active wall*) e tempo total da sessão (*total wall*).
- **Dashboard web interativo**:
  - **Design System duplo `ronoaldo.com` (Stitch)**: Alternância instantânea entre **Clean & Comfy** (claro) e **Cyber Cloud** (escuro).
  - **Interface bilíngue**: Alternância imediata entre **Português (`PT`)** e **Inglês (`EN`)**.
  - **Filtros e ordenação**: Filtre por origem (`antigravity`, `antigravity-cli`, `antigravity-sdk`), modelo, visibilidade de subagentes, cobertura de telemetria (`tokens`, `partial`, `all`), períodos pré-definidos e busca textual.
  - **Modal de detalhes da sessão**: Detalhamento turno a turno, navegação entre sessão pai/filhas e ferramentas utilizadas.
- **Exportações**: Baixe os dados filtrados em **CSV** (UTF-8 com BOM), **JSON** ou relatório **HTML** plano e limpo.

## Requisitos

- **Go 1.27+** (ou toolchain compatível definida no `go.mod`)
- **CLI `sqlite3`** (opcional, recomendado): utilizado para consultar `conversation_summaries.db` e `conversations/<id>.db` sem CGO ou drivers externos de SQLite. Sem o `sqlite3`, a leitura dos transcripts continua funcionando normalmente com um aviso não-fatal.

## Início Rápido

```bash
# Compilar o binário (embarca os arquivos de web/)
go build -o antigravity-stats .

# Executar o servidor local do dashboard (padrão http://127.0.0.1:8787)
./antigravity-stats
```

Ou execute diretamente sem gerar binário:

```bash
go run .
```

## Flags de Linha de Comando

| Flag | Padrão | Descrição |
| --- | --- | --- |
| `-addr` | `127.0.0.1:8787` | Endereço HTTP do servidor local |
| `-antigravity-dir` | `~/.gemini/antigravity` | Diretório de dados do Antigravity |
| `-cli-dir` | `~/.gemini/antigravity-cli` | Diretório de dados do Antigravity CLI |
| `-sdk-dir` | `~/.gemini/antigravity-sdk` | Diretório `app_data_dir` do Antigravity SDK (aceita múltiplos caminhos separados por `:` no Linux/macOS); sessões do SDK gravadas no padrão `~/.gemini/antigravity/brain` também são classificadas automaticamente como `antigravity-sdk` |
| `-pricing` | `""` | Arquivo JSON opcional com preços por 1M de tokens |
| `-projects` | `""` | Arquivo JSON opcional que agrupa pastas em projetos nomeados (ex.: pastas renomeadas/movidas). Usa `<user config dir>/antigravity-stats/projects.json` por padrão quando existir |
| `-summary` | `false` | Imprime o resumo agregado em JSON (sessões com telemetria completa) e encerra |

### Projetos (`-projects` e subcomando `projects`)

As sessões são agrupadas pela pasta de trabalho. Caminhos com symlinks são mesclados automaticamente.
Para mesclar pastas renomeadas/movidas ou workspaces dinâmicos (usando expressões regulares Go com prefixo `re:`), passe um arquivo JSON mapeando o nome do projeto para suas pastas ou padrões regex:

```json
{
  "driveway": ["/home/me/workspace/driveway", "/home/me/workspace/old-driveway-name"],
  "datalab": ["re:agy_ping_.*"]
}
```

Você também pode gerenciar `<user config dir>/antigravity-stats/projects.json` diretamente pelo subcomando `projects`:

```bash
antigravity-stats projects test -regex "agy_ping_.*"
antigravity-stats projects add -regex datalab "agy_ping_.*"
antigravity-stats projects list
antigravity-stats projects remove datalab "re:agy_ping_.*"
```

### Sobrescrita de Preços (`-pricing`)

Passe um arquivo JSON mapeando IDs ou prefixos de modelos para valores em USD por 1.000.000 de tokens:

```json
{
  "gemini-4-hydrogen": {
    "input_per_1m": 1.50,
    "cache_read_per_1m": 0.075,
    "output_per_1m": 7.50
  }
}
```

## Endpoints da API HTTP

| Método e Rota | Descrição |
| --- | --- |
| `GET /` | Dashboard web embarcado (`web/`) |
| `GET /api/stats` | Resumo agregado, facetas e lista de sessões filtradas (`app`, `model`, `subagent`, `telemetry`, `from`, `to`, `search`, `refresh=1`) |
| `GET /api/session` | Hierarquia detalhada e quebra turno a turno de uma sessão (`id` obrigatório, `app` opcional) |
| `POST /api/refresh` | Recarrega os dados de sessões a partir do disco |
| `GET /api/export` | Exporta os dados filtrados (`format=csv\|json\|html` + parâmetros de filtro) |

## Estrutura do Projeto

```text
.
├── main.go                     # Ponto de entrada, flags CLI, embed de web/ e ciclo de vida HTTP
├── internal/
│   ├── server/
│   │   ├── server.go           # Handlers HTTP e parsing dos filtros da query
│   │   └── server_test.go      # Testes dos endpoints HTTP
│   └── stats/
│       ├── types.go            # Estruturas principais (Session, Filter, Summary, SessionDetail, etc.)
│       ├── loader.go           # Descoberta em disco, parsing de transcript/protobuf/SQLite e hierarquia
│       ├── pricing.go          # Tabela padrão de preços, lookup por prefixo e cálculo de custos
│       ├── aggregate.go        # Filtragem, agregação de resumo, séries diárias e facetas
│       ├── export.go           # Exportadores CSV, JSON e relatório HTML plano
│       └── stats_test.go       # Testes de unidade e E2E com testdata/
├── web/
│   ├── index.html              # Estrutura HTML do dashboard
│   ├── styles.css              # CSS de tema duplo (Clean & Comfy Claro / Cyber Cloud Escuro)
│   ├── i18n.js                 # Traduções em Português (pt-BR) e Inglês (en)
│   └── app.js                  # Estado do dashboard, gráficos SVG, árvore de sessões, modal, tema e idioma
└── testdata/                   # Sessões de exemplo para testes automatizados
```

## Executando os Testes

```bash
go test -v ./...
```
