# Chat ou terminal — design

Data: 05/12/2026. Pedido do dono: "além do terminal quero adicionar o suporte
ao ACP igual como o Orca consegue fazer" — "chat ou terminal, é isso que eles
falam". Caminho aprovado: **C, começando pelo A** ("blz pode fazer").

## Intenção

Uma aba de agente no tend-desktop pode ser vista como **chat** — mensagens,
ferramentas, edições com diff, um campo para escrever — ou como **terminal**,
como hoje, alternando a qualquer momento. É o "Chat UI and terminal, switch any
time" do Orca (orca.dev, docs/agents/native-chat).

## Como o Orca faz (lido no código, `stablyai/orca` upstream/main de 15/09/2026)

- **Chat por cima do terminal** (o principal): "The terminal remains the
  source of truth; Chat UI is a structured transcript + composer for the same
  PTY." O chat lê o arquivo de conversa que o agente já grava
  (`src/main/native-chat/transcript-line-decoders-claude.ts`, `-codex`,
  `-grok`, `-omp`), uma linha JSONL por vez, decodificador sem estado, linha
  ruim ignorada. O que se escreve no chat vai para o pty.
- **Sessões estruturadas**: Claude em `stream-json`, Codex em `app-server`.
- **ACP**: só citado no changelog 1.4.281 (28/11/2026); o código público
  baixado é anterior. Não vimos como foi feito.

herdr não tem nada disso: é divergência, registrada em `docs/PORTING.md`.

## Abordagens

- **A. Chat por cima do terminal** — escolhida para começar. O agente segue
  sendo o processo real no pty; handoff, detecção, MCP, retomada continuam
  valendo. Custo: só agentes cujo arquivo sabemos ler; responder uma
  permissão é mandar tecla ao terminal.
- **B. ACP de verdade** — o servidor inicia o agente em modo ACP e conversa
  por JSON-RPC. Qualquer agente ACP de uma vez, permissões e diffs
  estruturados. Custo: aba sem terminal, Claude via adaptador npm.
- **C. A agora, B depois** — o chat de A vira a tela comum; ACP entra mais
  tarde como outra fonte de mensagens para os agentes que não sabemos ler.
  **Escolhida pelo dono.**

## Fase 1 (este trabalho): chat do Claude por cima do terminal

### Objetivos

1. Uma aba de terminal com um agente Claude cuja conversa o servidor conhece
   ganha **Chat | Terminal** no cabeçalho. Padrão: terminal.
2. O chat mostra a conversa: mensagens do usuário, respostas (texto com
   markdown simples), raciocínio recolhido, chamadas de ferramenta como
   linhas recolhíveis (nome + resumo da entrada), resultado embaixo, e edições
   (`Edit`/`Write`/`MultiEdit`) como cartão de diff com os hunks que o Claude
   grava em `toolUseResult.structuredPatch`.
3. Atualiza sozinho enquanto o agente trabalha.
4. Campo de escrever embaixo: Enter envia o texto ao pty do painel (colado,
   depois Enter), como o Orca. Shift+Enter quebra linha. Botão parar = Esc.
5. Quando o agente está **esperando você** (estado blocked da detecção), um
   cartão no fim do chat diz isso e tem **Abrir no terminal** — a pergunta é
   respondida lá.
6. Funciona num servidor remoto (ssh): quem lê o arquivo é o servidor.

### Não-objetivos (fase 1)

- Codex, Grok, outros agentes (fase 2, mesmo formato de decodificador).
- ACP (fase 3).
- Responder permissões/perguntas pelo próprio chat (fase 2).
- Chat no TUI.
- Imagens, anexos, seletor de modelo, comandos `/` no campo de escrever.

### Anti-objetivos

- Nunca escrever nos arquivos do agente; nunca substituir o pty.
- O chat não pode travar a janela numa conversa grande (MB de JSONL).

### Desenho

**`internal/transcript`** (novo, puro, sem I/O além de ler bytes dados):
`DecodeClaude(line []byte, fallbackID string) (Message, bool)`, porta de
`decodeClaudeTranscriptLine`: só `type` user/assistant; turnos injetados
(`isMeta`, `isSynthetic`, `isCompactSummary`) mantêm só resultados de
ferramenta; usuário só com tool_result vira papel `tool`; interrupção vira
`system`; hunks de `structuredPatch` presos ao resultado (limites do Orca: 40
hunks, 400 linhas). Tipos em `proto`: `ChatMessage{ID, Role, Time, Blocks}`,
`ChatBlock{Type text|thinking|tool-use|tool-result, Text, Tool, Input,
ToolID, IsError, Patch}`.

**Servidor**: método `pane.transcript {pane, cursor, limit}` →
`{agent, available, messages, cursor, start}`. O caminho vem de
`rt.arbiter.Session()` (já conhecido por painel). Sem cursor: as últimas
`limit` mensagens (lidas do fim do arquivo, sem carregar tudo). Com cursor
(offset em bytes): só as linhas completas novas depois dele. Arquivo menor
que o cursor (trocou de conversa, /clear): recomeça. Leitura fora do lock do
servidor. Método novo em `Methods` **e** `proto.KnownMethods` (o teste
`TestEveryMethodServedIsKnownToTheClient` cobra).

**Janela** (`desktop/`): `core` guarda por painel a vista (chat/terminal) —
estado do cliente, não vai ao servidor — e as mensagens do chat aberto. Busca
ao abrir o chat e de novo, com o cursor, quando chega saída do painel ou muda
o estado do agente (com intervalo mínimo de ~300 ms). `ChatView.qml`: lista
virtualizada, bolhas, linhas de ferramenta recolhíveis, cartão de diff, cartão
"esperando você", campo de escrever. Enviar = `pane.paste` + Enter.

### Deixado para quem constrói

Estilo visual (seguir os painéis atuais), quanto mostrar de uma entrada de
ferramenta, nome exato dos campos, o intervalo de atualização.

## Fases seguintes (registradas, não desenhadas)

- **Fase 2**: Codex (rollout JSONL) e responder permissões/perguntas
  (AskUserQuestion) pelo chat.
- **Fase 3**: ACP — o servidor fala JSON-RPC com `vibe-acp`,
  `gemini --experimental-acp`, `goose acp` etc., gerando as mesmas
  `ChatMessage`, numa aba sem terminal.
