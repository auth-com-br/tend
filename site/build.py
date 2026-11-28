#!/usr/bin/env python3
"""Generate the tend site in en, pt-BR, es, ja and zh-CN."""

from hashlib import sha256
from pathlib import Path

ROOT = Path(__file__).resolve().parent
INSTALL = "curl -fsSL https://tend.auth.com.br/install.sh | sh"

# Keys shared by every locale. Pane mock stays English on purpose: it is what
# the program draws, not marketing copy.
LANGS = {
    "en": {
        "html_lang": "en",
        "dir": ".",
        "href": {
            "en": "./",
            "pt": "pt/",
            "es": "es/",
            "ja": "ja/",
            "zh": "zh/",
        },
        "title": "tend — from the ticket and the error to the PR, with agents",
        "description": "tend takes your GitHub issues and your production errors, opens a worktree and hands the task to your coding agent. You follow every agent, and close what was fixed, on one screen.",
        "nav_session": "session",
        "nav_tools": "tools",
        "nav_keys": "keys",
        "nav_install": "install",
        "nav_source": "source",
        "os_tabs_label": "Operating system",
        "os_linux": "Linux",
        "os_macos": "macOS",
        "os_windows": "Windows",
        "detected_linux": "detected Linux",
        "detected_macos": "detected macOS",
        "detected_windows": "detected Windows",
        "download_prefix": "Download",
        "all_builds": "all builds",
        "windows_p1": "tend is Linux and macOS only. There is no Windows binary.",
        "windows_p2": "On Windows, run the Linux installer inside WSL, or clone and <code>make install</code> on a Unix machine. The <a href=\"https://github.com/auth-com-br/tend/blob/master/docs/WINDOWS.md\">WSL guide</a> walks through it.",
        "deck": "From the ticket and the production error to the pull request, with agents, without leaving the terminal. tend takes a GitHub issue or a GlitchTip error, opens a worktree and hands it to Claude Code, Codex or any agent you use. You follow them all — each pane marked working, blocked or idle — and close what was fixed, on the same screen.",
        "stage_label": "A tend session",
        "hero_h": "From the ticket to the pull request, with agents.",
        "hero_sub": "A terminal built for AI coding agents. tend takes a GitHub issue or a production error, opens a worktree and hands it to Claude Code, Codex or whichever agent you use — and shows you every one of them on one screen: working, waiting for you, or done.",
        "btn_install": "Install",
        "hero_os": "Linux and macOS · Windows through WSL · one binary, open source",
        "mcp_t": "MCP servers <kbd>M</kbd>",
        "mcp_d": "Every agent's MCP servers in one grid: switch one on or off in any agent, test it, copy it to another agent, add one from a single line.",
        "perm_t": "Permissions <kbd>P</kbd>",
        "perm_d": "What each agent may do without asking, for your machine and for the project: change a rule between allow, ask and deny, or open the file in your editor.",
        "nav_phone": "phone",
        "stage_alt": "tend in a terminal: the spaces and agents down the left, one Claude Code working, another waiting for approval, and the files panel",
        "stage_cap": "A real session: one agent working, one waiting for you to approve a command, a third asleep, and the project's files beside them. The server is still there when nobody is looking.",
        "phone_h": "On your phone",
        "phone_p": "Away from the desk, the agents keep working — and you keep following them. <code>tend web</code> serves a page for your phone: no app to install, and the agents' screens never leave your network.",
        "privacy_h": "Nothing collected",
        "privacy_p": "No telemetry, no analytics, no account. On its own tend checks for a new release — one request to GitHub, which a setting turns off — and nothing else. Everything else happens when you ask: a panel, an update, a push to your phone, encrypted end to end. <a href=\"https://github.com/auth-com-br/tend/blob/master/docs/PRIVACY.md\">Every connection, listed.</a>",
        "phone_cap1": "Every agent, by company: who needs you, who is working, who is asleep.",
        "phone_cap2": "One agent's screen, live. Answer its question with a tap, or write to it.",
        "phone_how": "Run it on the computer and open the address it prints on the phone — once, to pair it — or set a login and password with <code>tend web -set-password</code>. The phone buzzes when an agent needs you or finishes. Add it to the home screen and it opens like an app.",
        "phone_safe": "It reaches agents only, with a fixed list of actions: a message, the keys an agent asks for, wake and sleep. Never a shell. On your home network, or anywhere through your VPN.",
        "facts_h": "What stays when you detach",
        "fact1_t": "The programs",
        "fact1_d": "A session is a background server. <kbd>ctrl</kbd><kbd>b</kbd> then <kbd>d</kbd> leaves the agents running. Opening tend again attaches to the same panes.",
        "fact2_t": "The state",
        "fact2_d": "A pane is working, blocked, or idle. The mark is what the screen is showing — a spinner, a permission prompt, a shell waiting — not a guess about the process name.",
        "fact3_t": "The layout",
        "fact3_d": "A space holds tabs. A tab holds panes. Split beside or below, zoom one pane, scroll its history, jump to the agent that stopped.",
        "k_swap": "swap panes",
        "tools_h": "Tools, over the spaces",
        "tools_note": "Buttons at the top of the sidebar, each with a key after the prefix.",
        "tool1_t": "Files <kbd>f</kbd>",
        "tool1_d": "A panel beside your panes: the project's tree, a search through it, and its git changes — diff, stage, commit, push. It follows the pane you are working in. Jujutsu repositories work too.",
        "tool2_t": "Agents <kbd>A</kbd>",
        "tool2_d": "The agent CLIs tend knows — Claude Code, Codex, Gemini CLI, Cursor, OpenCode and more — which this machine has, and the install command for the rest, run in a tab once you say yes.",
        "tool3_t": "Sessions <kbd>S</kbd>",
        "tool3_d": "Every Claude Code conversation on the machine, by its title. Type to search, enter to resume one in a new tab where it was held, mark old ones and delete them.",
        "tool4_t": "GitHub · GitLab <kbd>I</kbd>",
        "tool4_d": "The project's issues and pull requests, through <code>gh</code>. Comment, close, label, merge. <kbd>w</kbd> on an issue makes a worktree for it and starts your agent there, told to complete it. Projects on GitLab — gitlab.com or your company's — work the same, with their merge requests.",
        "tool5_t": "Browser and context <kbd>B</kbd> <kbd>C</kbd>",
        "tool5_d": "A Chromium, Chrome or Edge window with tend's extension: pick elements on a page, note what you want of each, and send them to the agent, looked over first in the context panel.",
        "tool6_t": "Updates",
        "tool6_d": "tend notices a new release and says so. <kbd>u</kbd> in its notes installs it and moves the running session onto it, without stopping the programs in its panes.",
        "tool7_t": "Errors <kbd>E</kbd> <kbd>T</kbd>",
        "tool7_d": "What your systems' GlitchTip servers caught, as many servers as you report to. Open an error to read its stack; <kbd>f</kbd> hands it to your agent, <kbd>w</kbd> fixes it in a worktree, <kbd>ctrl</kbd><kbd>x</kbd> resolves it. Each project can open on its own server. Tickets from Linear, Jira and ClickUp are in a panel of their own, <kbd>T</kbd>, with the same way to hand one to your agent.",
        "tool8_t": "Companies <kbd>O</kbd>",
        "tool8_d": "Working for several companies? Keep each one's spaces together and choose one: the sidebar shows that company's projects and agents, and an agent waiting in another is still flagged.",
        "tool9_t": "MCP and permissions <kbd>M</kbd> <kbd>P</kbd>",
        "tool9_d": "Every agent's MCP servers in one grid — switch them on and off, test them, copy one to another agent. And what each agent may do without asking: change a rule between allow, ask and deny, or open its file in your editor.",
        "tool10_t": "Sleeping agents",
        "tool10_d": "After a restart an agent starts only when you go to its pane, in the conversation it was in. One left idle gives its memory back by itself, so twenty agents across projects do not weigh on the machine.",
        "tool11_t": "Your phone",
        "tool11_d": "<code>tend web</code> serves a page for your phone, on your home network or your VPN: every agent with what it is doing, its screen live, a box to message it, and a buzz when one needs you. Agents only — never a shell.",
        "tool12_t": "Agent teams",
        "tool12_d": "<code>tend claude-teams</code> starts Claude Code with its agent teams on, and each teammate it starts opens as a tend pane beside it — named, its state shown, closed when the team is done.",
        "tool13_t": "Agents that start agents",
        "tool13_d": "<code>tend mcp serve</code> gives an agent tools to start another one in your session, hand it a task, wait for it and read its answer. Your rules on which agents may run still hold.",
        "tool14_t": "What each agent spends",
        "tool14_d": "How full each agent's context is, the tokens and money its conversation has cost, and the usage limit with when it resets — with a warning before it runs out, and <em>continue when the limit resets</em> to pick the work up on its own.",
        "tool15_t": "Review an agent's work",
        "tool15_d": "In the files panel's changes, <kbd>r</kbd> on a line of the diff writes a comment straight to the agent that made it. When it is right, <kbd>M</kbd> merges the worktree's branch, or <kbd>R</kbd> opens the pull request.",
        "tool16_t": "Layouts",
        "tool16_d": "<code>tend layout open work</code> builds your whole setup from a file — spaces, tabs, splits and what each pane runs. <kbd>y</kbd> types into every pane of a tab at once. The sidebar can sit on the right, the tabs at the bottom, and the panes you are not using can fade.",
        "tool17_t": "The guard",
        "tool17_d": "Agents run without asking sometimes delete what they should not. With the guard on, a command that would destroy work — <code>rm -rf</code> outside the project, a force push, <code>DROP DATABASE</code>, a Docker volume — is put to you first, or refused, and written down.",
        "issues_cap": "The issues panel, prefix+I. <kbd>w</kbd> on #42 makes a worktree on <code>issue-42-checkout-button-is-grey</code> and starts your agent in it.",
        "sessions_cap": "The sessions list, prefix+S. Enter resumes one in a new tab, where it was held; <kbd>ctrl</kbd><kbd>o</kbd> marks what is a month old, <kbd>ctrl</kbd><kbd>d</kbd> deletes it. One open in a pane is never deleted.",
        "keys_h": "Prefix is ctrl+b",
        "keys_note": "<kbd>ctrl</kbd><kbd>b</kbd> <kbd>?</kbd> lists every key inside the session.",
        "k_split": "split beside, below",
        "k_focus": "move focus",
        "k_resize": "resize (then h j k l, esc)",
        "k_zoom": "zoom a pane to the window",
        "k_scroll": "scroll back through its history",
        "k_close": "close a pane",
        "k_tabs": "tabs: new, next, previous, by number",
        "k_spaces": "spaces: new, previous, next",
        "k_agents": "show every agent, grouped",
        "k_jump": "pick one and jump to it",
        "k_detach": "detach, leaving everything running",
        "nav_desktop": "desktop",
        "desktop_badge": "new in v0.19",
        "desktop_h": "tend in a window, too",
        "desktop_p": "tend-desktop is the same session in a native window — Qt, no browser engine inside. Open the terminal and the window at once, close either one, and your agents keep running. Everything the terminal does, plus an agenda, WhatsApp, and a dock of files, issues, errors and tickets.",
        "desktop_cap": "Each agent by its mark, the one waiting for you on top; the agenda from the shell; the project's files on the right.",
        "desk1_t": "An agenda",
        "desk1_d": "Your tasks by day, week or month. Drag one to another hour, stretch it to take longer, repeat it every Monday or on the 5th. Overdue and undated tasks wait on the side; agents plan and reorganize them too.",
        "desk2_t": "WhatsApp, read like a messenger",
        "desk2_d": "Your chats on a screen of their own. Agents read, search and propose replies — nothing goes out until you confirm the exact text. Hover a message and it becomes a task.",
        "desk3_t": "Agents hear and see",
        "desk3_d": "Voice messages transcribed on your own machine, only when asked, with a light model. Photos and PDFs handed to the agent to look at.",
        "desk4_t": "Files and review",
        "desk4_d": "The project's tree, search, changes and a diff side by side; a comment on a line goes to the agent that wrote it.",
        "desk5_t": "One session, two faces",
        "desk5_d": "Start in the terminal, carry on in the window, or keep both. A notification from your desktop takes you to the agent that needs you.",
        "desk6_t": "Made for your desktop",
        "desk6_d": "Its own title bar with your desktop's button order, light or dark with your system, the palette on Ctrl+Shift+P, the agenda on Ctrl+Shift+A.",
        "dl_h": "Download the window",
        "dl_note": "Built against Qt 6.10 on Ubuntu 26.04, and packaged for it; for another Linux, build it from the source (make desktop). The window's package needs tend's, of the same version: download both and <code>sudo apt install ./tend_0.19.0_amd64.deb ./tend-desktop_0.19.0_amd64.deb</code>. WhatsApp is its own package and links your number as WhatsApp Web does, which is against WhatsApp's terms. No macOS or Windows window yet.",
        "dl_all": "every file of the release",
        "install_h": "Install",
        "copy": "copy",
        "copied": "copied",
        "install_p1": "Puts a binary in <code>~/.local/bin</code> (or <code>$GOBIN</code> / <code>$TEND_INSTALL_DIR</code>). Prefers a release build for this machine; otherwise clones and builds with Go.",
        "install_note": "From a checkout: <code>make install</code>.",
        "install_p2": "With no arguments, tend opens a session and starts a server if there is not one. <code>tend new -- claude</code> opens a pane. <code>tend ls</code> lists what is running. <code>-s NAME</code> runs another session beside the first.",
        "install_p3": "Written in Go. One binary. No cgo.",
        "footer": "Apache-2.0. An independent Go implementation; see NOTICE in the repository.",
        "made_by": "A product of",
    },
    "pt": {
        "html_lang": "pt-BR",
        "dir": "pt",
        "href": {
            "en": "../",
            "pt": "./",
            "es": "../es/",
            "ja": "../ja/",
            "zh": "../zh/",
        },
        "title": "tend — do ticket e do erro até o PR, com agentes",
        "description": "O tend pega as issues do GitHub e os erros de produção, abre um worktree e entrega a tarefa ao seu agente de código. Você acompanha todos os agentes, e fecha o que foi resolvido, na mesma tela.",
        "nav_session": "sessão",
        "nav_tools": "ferramentas",
        "nav_keys": "teclas",
        "nav_install": "instalar",
        "nav_source": "código",
        "os_tabs_label": "Sistema operacional",
        "os_linux": "Linux",
        "os_macos": "macOS",
        "os_windows": "Windows",
        "detected_linux": "detectado Linux",
        "detected_macos": "detectado macOS",
        "detected_windows": "detectado Windows",
        "download_prefix": "Baixar",
        "all_builds": "todos os builds",
        "windows_p1": "O tend é só Linux e macOS. Não há binário para Windows.",
        "windows_p2": "No Windows, rode o instalador Linux no WSL, ou clone e <code>make install</code> numa máquina Unix. O <a href=\"https://github.com/auth-com-br/tend/blob/master/docs/WINDOWS.md\">guia do WSL</a> mostra o caminho.",
        "deck": "Do ticket e do erro de produção até o pull request, com agentes, sem sair do terminal. O tend pega uma issue do GitHub ou um erro do GlitchTip, abre um worktree e entrega ao Claude Code, ao Codex ou ao agente que você usa. Você acompanha todos — cada painel marcado como working, blocked ou idle — e fecha o que foi resolvido, na mesma tela.",
        "stage_label": "Uma sessão do tend",
        "hero_h": "Do ticket ao pull request, com agentes.",
        "hero_sub": "Um terminal feito para agentes de IA que programam. O tend pega uma issue do GitHub ou um erro de produção, abre um worktree e entrega ao Claude Code, ao Codex ou ao agente que você usa — e mostra todos numa tela só: trabalhando, esperando você, ou prontos.",
        "btn_install": "Instalar",
        "hero_os": "Linux e macOS · Windows pelo WSL · um binário, código aberto",
        "mcp_t": "Servidores MCP <kbd>M</kbd>",
        "mcp_d": "Os servidores MCP de todos os agentes numa grade só: ligue ou desligue um em qualquer agente, teste, copie para outro agente, adicione um com uma linha.",
        "perm_t": "Permissões <kbd>P</kbd>",
        "perm_d": "O que cada agente pode fazer sem perguntar, na sua máquina e no projeto: mude uma regra entre permitir, perguntar e negar, ou abra o arquivo no seu editor.",
        "nav_phone": "celular",
        "stage_alt": "tend num terminal: os spaces e os agentes à esquerda, um Claude Code trabalhando, outro esperando aprovação, e o painel de arquivos",
        "stage_cap": "Uma sessão de verdade: um agente trabalhando, um esperando você aprovar um comando, um terceiro adormecido, e os arquivos do projeto ao lado. O servidor continua quando ninguém está olhando.",
        "phone_h": "No celular",
        "phone_p": "Longe da mesa, os agentes continuam trabalhando — e você continua acompanhando. <code>tend web</code> serve uma página para o seu celular: sem aplicativo para instalar, e as telas dos agentes não saem da sua rede.",
        "privacy_h": "Nada é coletado",
        "privacy_p": "Sem telemetria, sem analytics, sem conta. Por conta própria, o tend só procura uma versão nova — um pedido ao GitHub, que uma configuração desliga — e mais nada. O resto acontece quando você pede: um painel, uma atualização, um aviso no celular, criptografado de ponta a ponta. <a href=\"https://github.com/auth-com-br/tend/blob/master/docs/PRIVACY.md\">Todas as conexões, listadas.</a>",
        "phone_cap1": "Todos os agentes, por empresa: quem precisa de você, quem está trabalhando, quem está dormindo.",
        "phone_cap2": "A tela de um agente, ao vivo. Responda à pergunta dele com um toque, ou escreva para ele.",
        "phone_how": "Rode no computador e abra no celular o endereço que ele mostra — uma vez, para parear — ou crie um login e senha com <code>tend web -set-password</code>. O celular vibra quando um agente precisa de você ou termina. Adicione à tela inicial e ele abre como um aplicativo.",
        "phone_safe": "Só alcança agentes, com uma lista fixa de ações: uma mensagem, as teclas que o agente pede, acordar e adormecer. Nunca um shell. Na rede de casa, ou de qualquer lugar pela sua VPN.",
        "facts_h": "O que fica quando você desconecta",
        "fact1_t": "Os programas",
        "fact1_d": "Uma sessão é um servidor em segundo plano. <kbd>ctrl</kbd><kbd>b</kbd> e depois <kbd>d</kbd> deixa os agentes rodando. Abrir o tend de novo volta aos mesmos painéis.",
        "fact2_t": "O estado",
        "fact2_d": "Um painel está working, blocked ou idle. A marca é o que a tela mostra — um spinner, um pedido de permissão, um shell à espera — não um chute pelo nome do processo.",
        "fact3_t": "O layout",
        "fact3_d": "Um space guarda abas. Uma aba guarda painéis. Divida ao lado ou abaixo, amplie um painel, role o histórico, salte para o agente que parou.",
        "k_swap": "trocar painéis de lugar",
        "tools_h": "Ferramentas, acima dos spaces",
        "tools_note": "Botões no topo da barra lateral, cada um com uma tecla depois do prefixo.",
        "tool1_t": "Arquivos <kbd>f</kbd>",
        "tool1_d": "Um painel ao lado dos seus: a árvore do projeto, uma busca nela e as mudanças do git — diff, stage, commit, push. Ele segue o painel em que você está trabalhando. Repositórios Jujutsu também funcionam.",
        "tool2_t": "Agentes <kbd>A</kbd>",
        "tool2_d": "Os CLIs de agentes que o tend conhece — Claude Code, Codex, Gemini CLI, Cursor, OpenCode e outros —, quais esta máquina tem e o comando para instalar os outros, rodado numa aba quando você confirma.",
        "tool3_t": "Sessões <kbd>S</kbd>",
        "tool3_d": "Todas as conversas do Claude Code na máquina, pelo título. Digite para buscar, enter retoma uma numa aba nova onde ela aconteceu, marque as antigas e apague.",
        "tool4_t": "GitHub · GitLab <kbd>I</kbd>",
        "tool4_d": "As issues e os pull requests do projeto, pelo <code>gh</code>. Comente, feche, ponha rótulos, faça merge. <kbd>w</kbd> numa issue cria um worktree para ela e abre seu agente lá, com a issue como tarefa. Projetos no GitLab — o gitlab.com ou o da sua empresa — funcionam igual, com os merge requests.",
        "tool5_t": "Navegador e contexto <kbd>B</kbd> <kbd>C</kbd>",
        "tool5_d": "Uma janela do Chromium, Chrome ou Edge com a extensão do tend: escolha elementos numa página, anote o que quer de cada um e mande para o agente, revisando antes no painel de contexto.",
        "tool6_t": "Atualizações",
        "tool6_d": "O tend percebe um release novo e avisa. <kbd>u</kbd> nas notas instala e passa a sessão para a versão nova, sem parar os programas dos painéis.",
        "tool7_t": "Erros <kbd>E</kbd> <kbd>T</kbd>",
        "tool7_d": "O que os servidores GlitchTip dos seus sistemas pegaram, quantos servidores você tiver. Abra um erro para ler a pilha; <kbd>f</kbd> entrega ao seu agente, <kbd>w</kbd> conserta num worktree, <kbd>ctrl</kbd><kbd>x</kbd> resolve. Cada projeto pode abrir no seu próprio servidor. Os tickets do Linear, Jira e ClickUp têm um painel próprio, <kbd>T</kbd>, com o mesmo jeito de entregar ao agente.",
        "tool8_t": "Empresas <kbd>O</kbd>",
        "tool8_d": "Atende várias empresas? Guarde os spaces de cada uma juntos e escolha uma: a barra lateral mostra os projetos e agentes daquela empresa, e um agente esperando em outra continua sendo avisado.",
        "tool9_t": "MCP e permissões <kbd>M</kbd> <kbd>P</kbd>",
        "tool9_d": "Os servidores MCP de todos os agentes numa grade só — ligue, desligue, teste, copie de um agente para outro. E o que cada agente pode fazer sem perguntar: mude uma regra entre permitir, perguntar e negar, ou abra o arquivo no seu editor.",
        "tool10_t": "Agentes adormecidos",
        "tool10_d": "Depois de reiniciar, um agente só é iniciado quando você vai ao painel dele, na conversa em que estava. Um que fica parado devolve a memória sozinho, e vinte agentes em vários projetos não pesam na máquina.",
        "tool11_t": "No celular",
        "tool11_d": "<code>tend web</code> serve uma página para o seu celular, na rede de casa ou na sua VPN: cada agente com o que está fazendo, a tela dele ao vivo, um campo para mandar mensagem e um aviso quando algum precisa de você. Só agentes — nunca um shell.",
        "tool12_t": "Equipes de agentes",
        "tool12_d": "<code>tend claude-teams</code> abre o Claude Code com as equipes de agentes ligadas, e cada colega que ele cria vira um painel do tend ao lado — com nome, com estado, fechado quando a equipe termina.",
        "tool13_t": "Agentes que criam agentes",
        "tool13_d": "<code>tend mcp serve</code> dá a um agente ferramentas para abrir outro na sua sessão, passar uma tarefa, esperar e ler a resposta. As suas regras sobre quais agentes podem rodar continuam valendo.",
        "tool14_t": "Quanto cada agente gasta",
        "tool14_d": "Quanto do contexto de cada agente está ocupado, os tokens e o custo da conversa, e o limite de uso com a hora em que renova — com aviso antes de acabar, e <em>continuar quando o limite renovar</em> para retomar o trabalho sozinho.",
        "tool15_t": "Revisar o trabalho do agente",
        "tool15_d": "Nas mudanças do painel de arquivos, <kbd>r</kbd> numa linha do diff escreve um comentário direto para o agente que a fez. Quando estiver certo, <kbd>M</kbd> faz o merge do branch da worktree, ou <kbd>R</kbd> abre o pull request.",
        "tool16_t": "Layouts",
        "tool16_d": "<code>tend layout open trabalho</code> monta todo o seu ambiente a partir de um arquivo — espaços, abas, divisões e o que cada painel roda. <kbd>y</kbd> digita em todos os painéis da aba ao mesmo tempo. A barra lateral pode ficar à direita, as abas embaixo, e os painéis fora de foco podem ficar esmaecidos.",
        "tool17_t": "A guarda",
        "tool17_d": "Agentes rodando sem pedir permissão às vezes apagam o que não deviam. Com a guarda ligada, um comando que destruiria trabalho — <code>rm -rf</code> fora do projeto, um force push, <code>DROP DATABASE</code>, um volume do Docker — é perguntado a você antes, ou recusado, e fica registrado.",
        "issues_cap": "O painel de issues, prefix+I. <kbd>w</kbd> na #42 cria um worktree em <code>issue-42-checkout-button-is-grey</code> e abre seu agente nele.",
        "sessions_cap": "A lista de sessões, prefix+S. Enter retoma uma numa aba nova, onde ela aconteceu; <kbd>ctrl</kbd><kbd>o</kbd> marca as de um mês atrás, <kbd>ctrl</kbd><kbd>d</kbd> apaga. Uma sessão aberta num painel nunca é apagada.",
        "keys_h": "O prefixo é ctrl+b",
        "keys_note": "<kbd>ctrl</kbd><kbd>b</kbd> <kbd>?</kbd> lista todas as teclas dentro da sessão.",
        "k_split": "dividir ao lado, abaixo",
        "k_focus": "mover o foco",
        "k_resize": "redimensionar (depois h j k l, esc)",
        "k_zoom": "ampliar um painel na janela",
        "k_scroll": "voltar no histórico",
        "k_close": "fechar um painel",
        "k_tabs": "abas: nova, seguinte, anterior, por número",
        "k_spaces": "spaces: novo, anterior, seguinte",
        "k_agents": "mostrar todos os agentes, agrupados",
        "k_jump": "escolher um e ir até ele",
        "k_detach": "desconectar, deixando tudo rodando",
        "nav_desktop": "desktop",
        "desktop_badge": "novo na v0.19",
        "desktop_h": "O tend também numa janela",
        "desktop_p": "O tend-desktop é a mesma sessão numa janela nativa — Qt, sem motor de navegador dentro. Abra o terminal e a janela ao mesmo tempo, feche qualquer um, e os agentes continuam rodando. Tudo o que o terminal faz, mais uma agenda, o WhatsApp e um painel com arquivos, issues, erros e tickets.",
        "desktop_cap": "Cada agente com a sua marca, quem espera por você no topo; a agenda vista pelo terminal; os arquivos do projeto à direita.",
        "desk1_t": "Uma agenda",
        "desk1_d": "Suas tarefas por dia, semana ou mês. Arraste para outro horário, estique para durar mais, repita toda segunda ou todo dia 5. As atrasadas e as sem data esperam ao lado; os agentes também planejam e reorganizam.",
        "desk2_t": "WhatsApp com cara de mensageiro",
        "desk2_d": "Suas conversas numa tela própria. Os agentes leem, buscam e propõem respostas — nada sai sem você confirmar o texto exato. Passe o mouse numa mensagem e ela vira tarefa.",
        "desk3_t": "Os agentes ouvem e veem",
        "desk3_d": "Áudios transcritos na sua própria máquina, só quando pedido, com um modelo leve. Fotos e PDFs entregues ao agente para ele olhar.",
        "desk4_t": "Arquivos e revisão",
        "desk4_d": "A árvore do projeto, busca, alterações e o diff lado a lado; um comentário numa linha vai para o agente que a escreveu.",
        "desk5_t": "Uma sessão, duas caras",
        "desk5_d": "Comece no terminal, continue na janela, ou fique com os dois. Uma notificação do seu desktop leva ao agente que precisa de você.",
        "desk6_t": "Feito para o seu desktop",
        "desk6_d": "Barra de títulos própria com os botões na ordem do seu sistema, clara ou escura com ele, a paleta no Ctrl+Shift+P, a agenda no Ctrl+Shift+A.",
        "dl_h": "Baixe a janela",
        "dl_note": "Compilado com o Qt 6.10 no Ubuntu 26.04 e empacotado para ele; para outro Linux, compile a partir do código (make desktop). O pacote da janela precisa do pacote do tend na mesma versão: baixe os dois e rode <code>sudo apt install ./tend_0.19.0_amd64.deb ./tend-desktop_0.19.0_amd64.deb</code>. O WhatsApp é um pacote à parte e conecta o seu número como o WhatsApp Web, o que vai contra os termos do WhatsApp. Ainda não há janela para macOS nem Windows.",
        "dl_all": "todos os arquivos da versão",
        "install_h": "Instalar",
        "copy": "copiar",
        "copied": "copiado",
        "install_p1": "Coloca o binário em <code>~/.local/bin</code> (ou <code>$GOBIN</code> / <code>$TEND_INSTALL_DIR</code>). Prefere um release para esta máquina; senão clona e compila com Go.",
        "install_note": "A partir de um checkout: <code>make install</code>.",
        "install_p2": "Sem argumentos, o tend abre uma sessão e sobe um servidor se ainda não houver. <code>tend new -- claude</code> abre um painel. <code>tend ls</code> lista o que está rodando. <code>-s NAME</code> roda outra sessão ao lado da primeira.",
        "install_p3": "Escrito em Go. Um binário. Sem cgo.",
        "footer": "Apache-2.0. Implementação independente em Go; veja NOTICE no repositório.",
        "made_by": "Um produto da",
    },
    "es": {
        "html_lang": "es",
        "dir": "es",
        "href": {
            "en": "../",
            "pt": "../pt/",
            "es": "./",
            "ja": "../ja/",
            "zh": "../zh/",
        },
        "title": "tend — del ticket y el error al PR, con agentes",
        "description": "tend toma las issues de GitHub y los errores de producción, abre un worktree y entrega la tarea a tu agente de código. Sigues a todos los agentes, y cierras lo resuelto, en la misma pantalla.",
        "nav_session": "sesión",
        "nav_tools": "herramientas",
        "nav_keys": "teclas",
        "nav_install": "instalar",
        "nav_source": "código",
        "os_tabs_label": "Sistema operativo",
        "os_linux": "Linux",
        "os_macos": "macOS",
        "os_windows": "Windows",
        "detected_linux": "detectado Linux",
        "detected_macos": "detectado macOS",
        "detected_windows": "detectado Windows",
        "download_prefix": "Descargar",
        "all_builds": "todas las builds",
        "windows_p1": "tend es solo Linux y macOS. No hay binario para Windows.",
        "windows_p2": "En Windows, ejecuta el instalador Linux en WSL, o clona y <code>make install</code> en una máquina Unix. La <a href=\"https://github.com/auth-com-br/tend/blob/master/docs/WINDOWS.md\">guía de WSL</a> lo explica paso a paso.",
        "deck": "Del ticket y el error de producción al pull request, con agentes, sin salir de la terminal. tend toma una issue de GitHub o un error de GlitchTip, abre un worktree y se lo entrega a Claude Code, Codex o el agente que uses. Los sigues a todos — cada panel marcado como working, blocked o idle — y cierras lo resuelto, en la misma pantalla.",
        "stage_label": "Una sesión de tend",
        "hero_h": "Del ticket al pull request, con agentes.",
        "hero_sub": "Una terminal hecha para agentes de IA que programan. tend toma un issue de GitHub o un error de producción, abre un worktree y se lo entrega a Claude Code, Codex o el agente que uses — y te muestra todos en una sola pantalla: trabajando, esperándote, o listos.",
        "btn_install": "Instalar",
        "hero_os": "Linux y macOS · Windows con WSL · un binario, código abierto",
        "mcp_t": "Servidores MCP <kbd>M</kbd>",
        "mcp_d": "Los servidores MCP de todos los agentes en una sola cuadrícula: activa o desactiva uno en cualquier agente, pruébalo, cópialo a otro agente, añade uno con una línea.",
        "perm_t": "Permisos <kbd>P</kbd>",
        "perm_d": "Lo que cada agente puede hacer sin preguntar, en tu máquina y en el proyecto: cambia una regla entre permitir, preguntar y denegar, o abre el archivo en tu editor.",
        "nav_phone": "móvil",
        "stage_alt": "tend en una terminal: los spaces y los agentes a la izquierda, un Claude Code trabajando, otro esperando aprobación, y el panel de archivos",
        "stage_cap": "Una sesión real: un agente trabajando, otro esperando que apruebes un comando, un tercero dormido, y los archivos del proyecto al lado. El servidor sigue ahí cuando nadie mira.",
        "phone_h": "En tu teléfono",
        "phone_p": "Lejos del escritorio, los agentes siguen trabajando — y tú sigues al tanto. <code>tend web</code> sirve una página para tu teléfono: sin aplicación que instalar, y las pantallas de los agentes no salen de tu red.",
        "privacy_h": "Nada se recopila",
        "privacy_p": "Sin telemetría, sin analítica, sin cuenta. Por su cuenta, tend solo busca una versión nueva — una petición a GitHub, que un ajuste desactiva — y nada más. Lo demás ocurre cuando lo pides: un panel, una actualización, un aviso en tu teléfono, cifrado de extremo a extremo. <a href=\"https://github.com/auth-com-br/tend/blob/master/docs/PRIVACY.md\">Todas las conexiones, en una lista.</a>",
        "phone_cap1": "Todos los agentes, por empresa: quién te necesita, quién trabaja, quién duerme.",
        "phone_cap2": "La pantalla de un agente, en vivo. Responde a su pregunta con un toque, o escríbele.",
        "phone_how": "Ejecútalo en el ordenador y abre en el teléfono la dirección que muestra — una vez, para emparejarlo — o crea un usuario y contraseña con <code>tend web -set-password</code>. El teléfono vibra cuando un agente te necesita o termina. Añádelo a la pantalla de inicio y se abre como una aplicación.",
        "phone_safe": "Solo alcanza a los agentes, con una lista fija de acciones: un mensaje, las teclas que pide el agente, despertar y dormir. Nunca un shell. En la red de casa, o desde cualquier lugar por tu VPN.",
        "facts_h": "Qué queda al desconectarte",
        "fact1_t": "Los programas",
        "fact1_d": "Una sesión es un servidor en segundo plano. <kbd>ctrl</kbd><kbd>b</kbd> y luego <kbd>d</kbd> deja los agentes en marcha. Abrir tend otra vez vuelve a los mismos paneles.",
        "fact2_t": "El estado",
        "fact2_d": "Un panel está working, blocked o idle. La marca es lo que muestra la pantalla — un spinner, un permiso, un shell a la espera — no una conjetura por el nombre del proceso.",
        "fact3_t": "El diseño",
        "fact3_d": "Un space guarda pestañas. Una pestaña guarda paneles. Divide al lado o abajo, amplía un panel, recorre el historial, salta al agente que se detuvo.",
        "k_swap": "intercambiar paneles",
        "tools_h": "Herramientas, sobre los spaces",
        "tools_note": "Botones arriba de la barra lateral, cada uno con una tecla tras el prefijo.",
        "tool1_t": "Archivos <kbd>f</kbd>",
        "tool1_d": "Un panel junto a los tuyos: el árbol del proyecto, una búsqueda en él y los cambios de git — diff, stage, commit, push. Sigue al panel en el que trabajas. También funciona con repositorios Jujutsu.",
        "tool2_t": "Agentes <kbd>A</kbd>",
        "tool2_d": "Los CLI de agentes que tend conoce — Claude Code, Codex, Gemini CLI, Cursor, OpenCode y más —, cuáles tiene esta máquina y el comando para instalar el resto, ejecutado en una pestaña cuando confirmas.",
        "tool3_t": "Sesiones <kbd>S</kbd>",
        "tool3_d": "Todas las conversaciones de Claude Code en la máquina, por su título. Escribe para buscar, enter reanuda una en una pestaña nueva donde ocurrió, marca las viejas y bórralas.",
        "tool4_t": "GitHub · GitLab <kbd>I</kbd>",
        "tool4_d": "Los issues y pull requests del proyecto, a través de <code>gh</code>. Comenta, cierra, etiqueta, fusiona. <kbd>w</kbd> en un issue crea un worktree para él y abre tu agente allí, con el issue como tarea. Los proyectos en GitLab — gitlab.com o el de tu empresa — funcionan igual, con sus merge requests.",
        "tool5_t": "Navegador y contexto <kbd>B</kbd> <kbd>C</kbd>",
        "tool5_d": "Una ventana de Chromium, Chrome o Edge con la extensión de tend: elige elementos en una página, anota lo que quieres de cada uno y envíalos al agente, revisados antes en el panel de contexto.",
        "tool6_t": "Actualizaciones",
        "tool6_d": "tend detecta una nueva versión y lo dice. <kbd>u</kbd> en sus notas la instala y pasa la sesión a ella, sin detener los programas de los paneles.",
        "tool7_t": "Errores <kbd>E</kbd> <kbd>T</kbd>",
        "tool7_d": "Lo que capturaron los servidores GlitchTip de tus sistemas, tantos como uses. Abre un error para leer su traza; <kbd>f</kbd> se lo entrega a tu agente, <kbd>w</kbd> lo arregla en un worktree, <kbd>ctrl</kbd><kbd>x</kbd> lo resuelve. Cada proyecto puede abrir en su propio servidor. Los tickets de Linear, Jira y ClickUp tienen su propio panel, <kbd>T</kbd>, con la misma forma de entregarlos al agente.",
        "tool8_t": "Empresas <kbd>O</kbd>",
        "tool8_d": "¿Trabajas para varias empresas? Agrupa los spaces de cada una y elige una: la barra lateral muestra sus proyectos y agentes, y un agente esperando en otra sigue avisándose.",
        "tool9_t": "MCP y permisos <kbd>M</kbd> <kbd>P</kbd>",
        "tool9_d": "Los servidores MCP de todos los agentes en una sola cuadrícula — actívalos, desactívalos, pruébalos, copia uno a otro agente. Y lo que cada agente puede hacer sin preguntar: cambia una regla entre permitir, preguntar y denegar, o abre su archivo en tu editor.",
        "tool10_t": "Agentes dormidos",
        "tool10_d": "Tras un reinicio, un agente solo arranca cuando vas a su panel, en la conversación en la que estaba. Uno inactivo devuelve su memoria por sí solo, y veinte agentes en varios proyectos no pesan en la máquina.",
        "tool11_t": "En tu teléfono",
        "tool11_d": "<code>tend web</code> sirve una página para tu teléfono, en la red de casa o en tu VPN: cada agente con lo que está haciendo, su pantalla en vivo, un campo para enviarle un mensaje y un aviso cuando alguno te necesita. Solo agentes — nunca un shell.",
        "tool12_t": "Equipos de agentes",
        "tool12_d": "<code>tend claude-teams</code> abre Claude Code con sus equipos de agentes, y cada compañero que crea se abre como un panel de tend a su lado — con nombre, con su estado, cerrado cuando el equipo termina.",
        "tool13_t": "Agentes que crean agentes",
        "tool13_d": "<code>tend mcp serve</code> da a un agente herramientas para abrir otro en tu sesión, pasarle una tarea, esperarlo y leer su respuesta. Tus reglas sobre qué agentes pueden correr siguen valiendo.",
        "tool14_t": "Lo que gasta cada agente",
        "tool14_d": "Cuánto del contexto de cada agente está ocupado, los tokens y el coste de su conversación, y el límite de uso con la hora en que se renueva — con un aviso antes de agotarse, y <em>continuar cuando se renueve el límite</em> para retomar el trabajo solo.",
        "tool15_t": "Revisar el trabajo del agente",
        "tool15_d": "En los cambios del panel de archivos, <kbd>r</kbd> en una línea del diff escribe un comentario directo al agente que la hizo. Cuando está bien, <kbd>M</kbd> hace el merge de la rama del worktree, o <kbd>R</kbd> abre el pull request.",
        "tool16_t": "Layouts",
        "tool16_d": "<code>tend layout open trabajo</code> arma todo tu entorno desde un archivo — espacios, pestañas, divisiones y lo que corre cada panel. <kbd>y</kbd> escribe en todos los paneles de la pestaña a la vez. La barra lateral puede ir a la derecha, las pestañas abajo, y los paneles sin foco pueden atenuarse.",
        "tool17_t": "La guardia",
        "tool17_d": "Los agentes que corren sin pedir permiso a veces borran lo que no deben. Con la guardia activa, un comando que destruiría trabajo — <code>rm -rf</code> fuera del proyecto, un force push, <code>DROP DATABASE</code>, un volumen de Docker — se te pregunta antes, o se rechaza, y queda registrado.",
        "issues_cap": "El panel de issues, prefix+I. <kbd>w</kbd> en #42 crea un worktree en <code>issue-42-checkout-button-is-grey</code> y abre tu agente en él.",
        "sessions_cap": "La lista de sesiones, prefix+S. Enter reanuda una en una pestaña nueva, donde ocurrió; <kbd>ctrl</kbd><kbd>o</kbd> marca las de hace un mes, <kbd>ctrl</kbd><kbd>d</kbd> las borra. Una sesión abierta en un panel nunca se borra.",
        "keys_h": "El prefijo es ctrl+b",
        "keys_note": "<kbd>ctrl</kbd><kbd>b</kbd> <kbd>?</kbd> lista todas las teclas dentro de la sesión.",
        "k_split": "dividir al lado, abajo",
        "k_focus": "mover el foco",
        "k_resize": "redimensionar (luego h j k l, esc)",
        "k_zoom": "ampliar un panel a la ventana",
        "k_scroll": "volver en el historial",
        "k_close": "cerrar un panel",
        "k_tabs": "pestañas: nueva, siguiente, anterior, por número",
        "k_spaces": "spaces: nuevo, anterior, siguiente",
        "k_agents": "mostrar todos los agentes, agrupados",
        "k_jump": "elegir uno e ir a él",
        "k_detach": "desconectar, dejando todo en marcha",
        "nav_desktop": "escritorio",
        "desktop_badge": "nuevo en v0.19",
        "desktop_h": "tend también en una ventana",
        "desktop_p": "tend-desktop es la misma sesión en una ventana nativa — Qt, sin motor de navegador dentro. Abre la terminal y la ventana a la vez, cierra cualquiera, y tus agentes siguen trabajando. Todo lo que hace la terminal, más una agenda, WhatsApp y un panel de archivos, issues, errores y tickets.",
        "desktop_cap": "Cada agente con su marca, el que te espera arriba; la agenda desde la terminal; los archivos del proyecto a la derecha.",
        "desk1_t": "Una agenda",
        "desk1_d": "Tus tareas por día, semana o mes. Arrastra una a otra hora, estírala para que dure más, repítela cada lunes o el día 5. Las atrasadas y sin fecha esperan al lado; los agentes también las planifican y reorganizan.",
        "desk2_t": "WhatsApp, como un mensajero",
        "desk2_d": "Tus chats en una pantalla propia. Los agentes leen, buscan y proponen respuestas — nada sale hasta que confirmes el texto exacto. Pasa el ratón por un mensaje y se vuelve tarea.",
        "desk3_t": "Los agentes oyen y ven",
        "desk3_d": "Audios transcritos en tu propia máquina, solo cuando se pide, con un modelo ligero. Fotos y PDF entregados al agente para que los mire.",
        "desk4_t": "Archivos y revisión",
        "desk4_d": "El árbol del proyecto, búsqueda, cambios y un diff lado a lado; un comentario en una línea va al agente que la escribió.",
        "desk5_t": "Una sesión, dos caras",
        "desk5_d": "Empieza en la terminal, sigue en la ventana, o quédate con las dos. Una notificación de tu escritorio te lleva al agente que te necesita.",
        "desk6_t": "Hecho para tu escritorio",
        "desk6_d": "Barra de título propia con los botones en el orden de tu sistema, clara u oscura con él, la paleta en Ctrl+Shift+P, la agenda en Ctrl+Shift+A.",
        "dl_h": "Descarga la ventana",
        "dl_note": "Compilado con Qt 6.10 en Ubuntu 26.04 y empaquetado para él; para otro Linux, compílalo desde el código (make desktop). El paquete de la ventana necesita el de tend de la misma versión: descarga los dos y ejecuta <code>sudo apt install ./tend_0.19.0_amd64.deb ./tend-desktop_0.19.0_amd64.deb</code>. WhatsApp es un paquete aparte y vincula tu número como WhatsApp Web, lo que va contra los términos de WhatsApp. Aún no hay ventana para macOS ni Windows.",
        "dl_all": "todos los archivos de la versión",
        "install_h": "Instalar",
        "copy": "copiar",
        "copied": "copiado",
        "install_p1": "Deja el binario en <code>~/.local/bin</code> (o <code>$GOBIN</code> / <code>$TEND_INSTALL_DIR</code>). Prefiere un release para esta máquina; si no, clona y compila con Go.",
        "install_note": "Desde un checkout: <code>make install</code>.",
        "install_p2": "Sin argumentos, tend abre una sesión y arranca un servidor si no hay uno. <code>tend new -- claude</code> abre un panel. <code>tend ls</code> lista lo que corre. <code>-s NAME</code> abre otra sesión junto a la primera.",
        "install_p3": "Escrito en Go. Un binario. Sin cgo.",
        "footer": "Apache-2.0. Implementación independiente en Go; ver NOTICE en el repositorio.",
        "made_by": "Un producto de",
    },
    "ja": {
        "html_lang": "ja",
        "dir": "ja",
        "href": {
            "en": "../",
            "pt": "../pt/",
            "es": "../es/",
            "ja": "./",
            "zh": "../zh/",
        },
        "title": "tend — チケットとエラーから PR まで、エージェントと",
        "description": "tend は GitHub の issue と本番環境のエラーを取り込み、worktree を作ってコーディングエージェントに渡します。すべてのエージェントの様子と、解決した項目のクローズを、ひとつの画面で。",
        "nav_session": "セッション",
        "nav_tools": "ツール",
        "nav_keys": "キー",
        "nav_install": "インストール",
        "nav_source": "ソース",
        "os_tabs_label": "OS",
        "os_linux": "Linux",
        "os_macos": "macOS",
        "os_windows": "Windows",
        "detected_linux": "Linux を検出",
        "detected_macos": "macOS を検出",
        "detected_windows": "Windows を検出",
        "download_prefix": "ダウンロード",
        "all_builds": "すべてのビルド",
        "windows_p1": "tend は Linux と macOS のみです。Windows 用のバイナリはありません。",
        "windows_p2": "Windows では WSL 上で Linux 用インストーラを使うか、Unix でクローンして <code>make install</code> してください。 手順は <a href=\"https://github.com/auth-com-br/tend/blob/master/docs/WINDOWS.md\">WSL ガイド</a> を参照してください。",
        "deck": "チケットと本番エラーからプルリクエストまで、エージェントと一緒に、ターミナルから離れずに。tend は GitHub の issue や GlitchTip のエラーを受け取り、worktree を作って Claude Code や Codex など使っているエージェントに渡します。各ペインは working・blocked・idle と示され、解決したものは同じ画面で閉じられます。",
        "stage_label": "tend のセッション",
        "hero_h": "チケットからプルリクエストまで、エージェントと共に。",
        "hero_sub": "AI コーディングエージェントのためのターミナル。tend は GitHub の issue や本番環境のエラーを受け取り、worktree を開いて Claude Code、Codex、あるいはお使いのエージェントに渡します。そしてすべてのエージェントを一つの画面に表示します：作業中、あなたを待っている、完了。",
        "btn_install": "インストール",
        "hero_os": "Linux と macOS · Windows は WSL で · 単一バイナリ、オープンソース",
        "mcp_t": "MCP サーバー <kbd>M</kbd>",
        "mcp_d": "すべてのエージェントの MCP サーバーを一つの表で：任意のエージェントでオン・オフ、テスト、別のエージェントへコピー、一行で追加。",
        "perm_t": "権限 <kbd>P</kbd>",
        "perm_d": "各エージェントが確認なしでできることを、マシン全体とプロジェクトごとに：ルールを許可・確認・拒否で切り替えたり、ファイルをエディタで開いたりできます。",
        "nav_phone": "スマホ",
        "stage_alt": "ターミナル上の tend：左に space とエージェントの一覧、作業中の Claude Code、承認待ちの Claude Code、そしてファイルパネル",
        "stage_cap": "実際のセッション：作業中のエージェント、コマンドの承認を待つエージェント、スリープ中のエージェント、そして横にプロジェクトのファイル。誰も見ていなくてもサーバーは動き続けます。",
        "phone_h": "スマートフォンから",
        "phone_p": "机を離れてもエージェントは作業を続け、あなたはそれを見守れます。<code>tend web</code> がスマートフォン向けのページを提供します。アプリのインストールは不要で、エージェントの画面がネットワークの外に出ることはありません。",
        "privacy_h": "何も収集しません",
        "privacy_p": "テレメトリーも分析もアカウントもありません。tend が自分から行うのは新しいリリースの確認だけです — GitHub への 1 回のリクエストで、設定で止められます。それ以外はすべて、あなたが求めたときだけ:パネル、アップデート、エンドツーエンドで暗号化されたスマートフォンへの通知。<a href=\"https://github.com/auth-com-br/tend/blob/master/docs/PRIVACY.md\">すべての接続の一覧。</a>",
        "phone_cap1": "会社ごとのすべてのエージェント：あなたを待っているもの、作業中のもの、スリープ中のもの。",
        "phone_cap2": "エージェントの画面をライブで。質問にはタップで答えるか、メッセージを送れます。",
        "phone_how": "コンピューターで実行し、表示されたアドレスをスマートフォンで一度開いてペアリングします。または <code>tend web -set-password</code> でログイン名とパスワードを設定します。エージェントがあなたを必要としたとき、あるいは完了したときにスマートフォンが振動します。ホーム画面に追加すればアプリのように開けます。",
        "phone_safe": "操作できるのはエージェントだけで、できることは決まっています：メッセージ、エージェントが求めるキー、起動とスリープ。シェルは使えません。自宅のネットワークで、または VPN 経由でどこからでも。",
        "facts_h": "デタッチしても残るもの",
        "fact1_t": "プログラム",
        "fact1_d": "セッションはバックグラウンドのサーバーです。<kbd>ctrl</kbd><kbd>b</kbd> のあと <kbd>d</kbd> でエージェントは動き続けます。tend を開き直すと同じペインに戻ります。",
        "fact2_t": "状態",
        "fact2_d": "ペインは working・blocked・idle のいずれかです。印は画面が示しているもの — スピナー、許可プロンプト、待機中のシェル — であり、プロセス名からの推測ではありません。",
        "fact3_t": "レイアウト",
        "fact3_d": "space はタブを持ち、タブはペインを持ちます。横や下に分割し、ズームし、履歴をスクロールし、止まったエージェントへジャンプします。",
        "k_swap": "ペインを入れ替える",
        "tools_h": "スペースの上にあるツール",
        "tools_note": "サイドバー上部のボタン。それぞれプレフィックスの後のキーでも開けます。",
        "tool1_t": "ファイル <kbd>f</kbd>",
        "tool1_d": "ペインの横のパネル：プロジェクトのツリー、その中の検索、git の変更 — diff、stage、commit、push。作業中のペインに追従します。 Jujutsu のリポジトリにも対応しています。",
        "tool2_t": "エージェント <kbd>A</kbd>",
        "tool2_d": "tend が知っているエージェント CLI — Claude Code、Codex、Gemini CLI、Cursor、OpenCode など — のうち、このマシンにあるものと、残りのインストールコマンド。確認するとタブで実行します。",
        "tool3_t": "セッション <kbd>S</kbd>",
        "tool3_d": "マシン上の Claude Code の会話をタイトルで一覧。入力して検索、enter で元のディレクトリの新しいタブで再開、古いものはマークして削除。",
        "tool4_t": "GitHub · GitLab <kbd>I</kbd>",
        "tool4_d": "プロジェクトの issue と pull request を <code>gh</code> 経由で。コメント、クローズ、ラベル、マージ。issue で <kbd>w</kbd> を押すと worktree を作り、そこでエージェントに issue を完了させます。 GitLab（gitlab.com や社内の GitLab）のプロジェクトも、マージリクエストを含めて同じように使えます。",
        "tool5_t": "ブラウザとコンテキスト <kbd>B</kbd> <kbd>C</kbd>",
        "tool5_d": "tend の拡張機能入りの Chromium、Chrome、Edge：ページの要素を選び、それぞれにメモを付け、コンテキストパネルで確認してからエージェントへ送ります。",
        "tool6_t": "アップデート",
        "tool6_d": "新しいリリースを検知して知らせます。リリースノートで <kbd>u</kbd> を押すとインストールし、ペインのプログラムを止めずにセッションを移行します。",
        "tool7_t": "エラー <kbd>E</kbd> <kbd>T</kbd>",
        "tool7_d": "システムの GlitchTip サーバーが捕捉したエラー（複数サーバー対応）。エラーを開いてスタックを読み、<kbd>f</kbd> でエージェントに渡し、<kbd>w</kbd> で worktree で修正、<kbd>ctrl</kbd><kbd>x</kbd> で解決。プロジェクトごとに開くサーバーを決められます。 Linear・Jira・ClickUp のチケットは専用パネル <kbd>T</kbd> で、同じようにエージェントに渡せます。",
        "tool8_t": "会社 <kbd>O</kbd>",
        "tool8_d": "複数の会社の仕事をしていますか。会社ごとに space をまとめて選ぶと、サイドバーにはその会社のプロジェクトとエージェントだけが表示されます。ほかの会社で待っているエージェントも知らせます。",
        "tool9_t": "MCP と権限 <kbd>M</kbd> <kbd>P</kbd>",
        "tool9_d": "すべてのエージェントの MCP サーバーを一つの表で — オン・オフ、テスト、別のエージェントへのコピー。そして各エージェントが確認なしでできること：ルールを許可・確認・拒否で切り替えたり、設定ファイルをエディタで開いたりできます。",
        "tool10_t": "スリープするエージェント",
        "tool10_d": "再起動後、エージェントはそのペインに移動したときにだけ、元の会話のまま起動します。アイドルのままのエージェントは自動的にメモリを解放するので、多数のエージェントを抱えていてもマシンが重くなりません。",
        "tool11_t": "スマートフォンから",
        "tool11_d": "<code>tend web</code> は自宅のネットワークや VPN 上のスマートフォン向けページを提供します：各エージェントの状態、ライブ画面、メッセージ入力欄、そしてエージェントがあなたを必要としたときの通知。操作できるのはエージェントだけで、シェルは使えません。",
        "tool12_t": "エージェントチーム",
        "tool12_d": "<code>tend claude-teams</code> は Claude Code をエージェントチーム付きで起動し、作られたチームメイトはそれぞれ隣の tend ペインとして開きます。名前と状態が付き、チームが終わると閉じます。",
        "tool13_t": "エージェントを起動するエージェント",
        "tool13_d": "<code>tend mcp serve</code> は、セッション内で別のエージェントを起動し、タスクを渡し、待って、答えを読むためのツールをエージェントに与えます。どのエージェントを動かしてよいかのルールはそのまま効きます。",
        "tool14_t": "エージェントごとの消費",
        "tool14_d": "各エージェントのコンテキストの使用率、会話のトークンと費用、利用上限とそのリセット時刻。上限の前に知らせ、<em>上限がリセットされたら続ける</em>で作業を自動で再開します。",
        "tool15_t": "エージェントの作業をレビュー",
        "tool15_d": "ファイルパネルの変更一覧で、差分の行の上で <kbd>r</kbd> を押すと、その変更をしたエージェントに直接コメントを書けます。問題なければ <kbd>M</kbd> でワークツリーのブランチをマージ、<kbd>R</kbd> でプルリクエストを開きます。",
        "tool16_t": "レイアウト",
        "tool16_d": "<code>tend layout open work</code> は、スペース、タブ、分割、各ペインで動かすものをファイルから一度に組み立てます。<kbd>y</kbd> でタブ内のすべてのペインに同時に入力。サイドバーは右、タブは下にも置け、使っていないペインを淡く表示できます。",
        "tool17_t": "ガード",
        "tool17_d": "確認なしで動くエージェントは、消すべきでないものを消すことがあります。ガードを有効にすると、作業を壊すコマンド（プロジェクト外の <code>rm -rf</code>、force push、<code>DROP DATABASE</code>、Docker のボリューム削除など）は先にあなたに確認されるか、拒否され、記録されます。",
        "issues_cap": "issue パネル（prefix+I）。#42 で <kbd>w</kbd> を押すと <code>issue-42-checkout-button-is-grey</code> に worktree を作り、そこでエージェントを起動します。",
        "sessions_cap": "セッション一覧（prefix+S）。enter で元の場所の新しいタブで再開。<kbd>ctrl</kbd><kbd>o</kbd> で1か月前のものをマークし、<kbd>ctrl</kbd><kbd>d</kbd> で削除。ペインで開いているものは削除されません。",
        "keys_h": "プレフィックスは ctrl+b",
        "keys_note": "<kbd>ctrl</kbd><kbd>b</kbd> <kbd>?</kbd> でセッション内の全キーを一覧します。",
        "k_split": "横・下に分割",
        "k_focus": "フォーカス移動",
        "k_resize": "サイズ変更（続けて h j k l、esc）",
        "k_zoom": "ペインをウィンドウいっぱいに",
        "k_scroll": "履歴をスクロール",
        "k_close": "ペインを閉じる",
        "k_tabs": "タブ: 新規・次・前・番号",
        "k_spaces": "スペース：新規、前、次",
        "k_agents": "エージェント一覧（グループ表示）",
        "k_jump": "選んでジャンプ",
        "k_detach": "デタッチ（実行はそのまま）",
        "nav_desktop": "デスクトップ",
        "desktop_badge": "v0.19 の新機能",
        "desktop_h": "tend をウィンドウでも",
        "desktop_p": "tend-desktop は同じセッションをネイティブウィンドウで開きます — Qt 製で、ブラウザエンジンは入っていません。ターミナルとウィンドウを同時に開き、どちらを閉じてもエージェントは動き続けます。ターミナルの機能すべてに加えて、アジェンダ、WhatsApp、ファイル・Issue・エラー・チケットのドックがあります。",
        "desktop_cap": "エージェントはそれぞれのマークで表示され、あなたを待っているものが一番上に。シェルから見たアジェンダ、右側にプロジェクトのファイル。",
        "desk1_t": "アジェンダ",
        "desk1_d": "タスクを日・週・月で表示。別の時間へドラッグし、引き伸ばして時間を延ばし、毎週月曜や毎月5日に繰り返せます。期限切れや日付なしのタスクは横に並び、エージェントも計画・整理できます。",
        "desk2_t": "メッセンジャーのような WhatsApp",
        "desk2_d": "チャットを専用画面で。エージェントは読み、検索し、返信を提案します — 正確な文面をあなたが確認するまで何も送られません。メッセージにカーソルを合わせればタスクになります。",
        "desk3_t": "エージェントが聞き、見る",
        "desk3_d": "音声メッセージは求められたときだけ、軽量モデルで手元のマシン上で文字起こし。写真や PDF はエージェントに渡して見てもらえます。",
        "desk4_t": "ファイルとレビュー",
        "desk4_d": "プロジェクトのツリー、検索、変更、左右に並ぶ diff。行へのコメントは、その行を書いたエージェントに届きます。",
        "desk5_t": "ひとつのセッション、ふたつの顔",
        "desk5_d": "ターミナルで始めてウィンドウで続ける、あるいは両方を使う。デスクトップ通知からあなたを必要とするエージェントへ移動できます。",
        "desk6_t": "あなたのデスクトップのために",
        "desk6_d": "システムのボタン順に従う独自のタイトルバー、システムに合わせたライト/ダーク、Ctrl+Shift+P でパレット、Ctrl+Shift+A でアジェンダ。",
        "dl_h": "ウィンドウをダウンロード",
        "dl_note": "Ubuntu 26.04 上の Qt 6.10 でビルドし、そのためにパッケージ化しています。ほかの Linux ではソースからビルドしてください（make desktop）。ウィンドウのパッケージには同じバージョンの tend のパッケージが必要です。両方をダウンロードして <code>sudo apt install ./tend_0.19.0_amd64.deb ./tend-desktop_0.19.0_amd64.deb</code> を実行してください。WhatsApp は別パッケージで、WhatsApp Web と同じ方法で番号を連携します（WhatsApp の規約に反します）。macOS と Windows のウィンドウはまだありません。",
        "dl_all": "リリースのすべてのファイル",
        "install_h": "インストール",
        "copy": "コピー",
        "copied": "コピー済み",
        "install_p1": "バイナリを <code>~/.local/bin</code>（または <code>$GOBIN</code> / <code>$TEND_INSTALL_DIR</code>）に置きます。このマシン向けのリリースがあればそれを使い、なければ Go でクローンしてビルドします。",
        "install_note": "チェックアウトから: <code>make install</code>。",
        "install_p2": "引数なしで tend を実行するとセッションを開き、サーバーがなければ起動します。<code>tend new -- claude</code> でペインを開き、<code>tend ls</code> で一覧、<code>-s NAME</code> で別セッションを並べます。",
        "install_p3": "Go 製。単一バイナリ。cgo なし。",
        "footer": "Apache-2.0。独立した Go 実装。詳細はリポジトリの NOTICE を参照。",
        "made_by": "開発元:",
    },
    "zh": {
        "html_lang": "zh-CN",
        "dir": "zh",
        "href": {
            "en": "../",
            "pt": "../pt/",
            "es": "../es/",
            "ja": "../ja/",
            "zh": "./",
        },
        "title": "tend — 从工单和错误到 PR，交给智能体",
        "description": "tend 接收 GitHub issue 和生产环境错误，创建 worktree，并把任务交给你的编程智能体。你在同一个屏幕上跟进所有智能体，并关闭已解决的问题。",
        "nav_session": "会话",
        "nav_tools": "工具",
        "nav_keys": "快捷键",
        "nav_install": "安装",
        "nav_source": "源码",
        "os_tabs_label": "操作系统",
        "os_linux": "Linux",
        "os_macos": "macOS",
        "os_windows": "Windows",
        "detected_linux": "已检测 Linux",
        "detected_macos": "已检测 macOS",
        "detected_windows": "已检测 Windows",
        "download_prefix": "下载",
        "all_builds": "全部构建",
        "windows_p1": "tend 仅支持 Linux 和 macOS。没有 Windows 二进制文件。",
        "windows_p2": "在 Windows 上，请在 WSL 中运行 Linux 安装命令，或在 Unix 机器上克隆后执行 <code>make install</code>。 步骤见 <a href=\"https://github.com/auth-com-br/tend/blob/master/docs/WINDOWS.md\">WSL 指南</a>。",
        "deck": "从工单和生产错误到 pull request，交给智能体，不离开终端。tend 接收一个 GitHub issue 或 GlitchTip 错误，创建 worktree，交给 Claude Code、Codex 或你使用的任何智能体。每个窗格标为 working、blocked 或 idle，已解决的在同一屏幕上关闭。",
        "stage_label": "一个 tend 会话",
        "hero_h": "从工单到 pull request，与智能体一起。",
        "hero_sub": "为 AI 编程智能体打造的终端。tend 接过 GitHub issue 或线上错误，打开一个 worktree，交给 Claude Code、Codex 或你使用的任何智能体——并在一个屏幕上显示所有智能体：正在工作、等待你、或已完成。",
        "btn_install": "安装",
        "hero_os": "Linux 和 macOS · Windows 通过 WSL · 单一二进制，开源",
        "mcp_t": "MCP 服务器 <kbd>M</kbd>",
        "mcp_d": "所有智能体的 MCP 服务器集中在一张表格里：在任意智能体中开启或关闭、测试、复制到另一个智能体、用一行添加。",
        "perm_t": "权限 <kbd>P</kbd>",
        "perm_d": "每个智能体无需询问即可执行的操作，分全局和项目：在允许、询问、拒绝之间切换规则，或用你的编辑器打开文件。",
        "nav_phone": "手机",
        "stage_alt": "终端里的 tend：左侧是 space 和智能体列表，一个 Claude Code 正在工作，另一个等待批准，旁边是文件面板",
        "stage_cap": "一次真实的会话：一个智能体在工作，一个在等你批准命令，第三个在休眠，旁边是项目文件。没人看着的时候，服务器也还在。",
        "phone_h": "在手机上",
        "phone_p": "离开书桌，智能体仍在工作——你也能继续关注。<code>tend web</code> 为你的手机提供一个页面：无需安装应用，智能体的屏幕不会离开你的网络。",
        "privacy_h": "不收集任何数据",
        "privacy_p": "没有遥测,没有分析,不需要账号。tend 自己只会检查新版本——向 GitHub 发一次请求,可以在设置中关闭——除此之外什么也不做。其余的都只在你要求时发生:一个面板、一次更新、一条端到端加密的手机通知。<a href=\"https://github.com/auth-com-br/tend/blob/master/docs/PRIVACY.md\">所有连接的清单。</a>",
        "phone_cap1": "按公司列出所有智能体：谁需要你、谁在工作、谁在休眠。",
        "phone_cap2": "实时查看某个智能体的屏幕。轻点即可回答它的提问，或给它发消息。",
        "phone_how": "在电脑上运行它，然后在手机上打开它显示的地址——只需一次，用于配对——或用 <code>tend web -set-password</code> 设置登录名和密码。智能体需要你或完成任务时，手机会振动。添加到主屏幕后，它就像应用一样打开。",
        "phone_safe": "它只能操作智能体，且动作固定：发消息、智能体要求的按键、唤醒和休眠。绝不是 shell。可在家庭网络中使用，或通过 VPN 在任何地方使用。",
        "facts_h": "断开后仍会留下的",
        "fact1_t": "程序",
        "fact1_d": "会话是后台服务器。<kbd>ctrl</kbd><kbd>b</kbd> 再按 <kbd>d</kbd> 后智能体继续运行。再次打开 tend 会回到同样的窗格。",
        "fact2_t": "状态",
        "fact2_d": "窗格是 working、blocked 或 idle。标记来自屏幕上的内容 — 转圈、权限提示、等待中的 shell — 不是根据进程名猜测。",
        "fact3_t": "布局",
        "fact3_d": "space 容纳标签。标签容纳窗格。左右或上下分割，放大一个窗格，滚动历史，跳到停下来的智能体。",
        "k_swap": "交换窗格",
        "tools_h": "空间上方的工具",
        "tools_note": "侧边栏顶部的按钮，每个都可在前缀后用一个键打开。",
        "tool1_t": "文件 <kbd>f</kbd>",
        "tool1_d": "窗格旁的面板：项目的文件树、在其中搜索，以及 git 改动 — diff、暂存、提交、推送。它跟随你正在工作的窗格。 也支持 Jujutsu 仓库。",
        "tool2_t": "代理 <kbd>A</kbd>",
        "tool2_d": "tend 认识的代理 CLI — Claude Code、Codex、Gemini CLI、Cursor、OpenCode 等 — 这台机器装了哪些，以及其余的安装命令，确认后在标签页中运行。",
        "tool3_t": "会话 <kbd>S</kbd>",
        "tool3_d": "本机所有 Claude Code 对话，按标题列出。输入即可搜索，回车在原目录的新标签页中恢复，标记旧会话并删除。",
        "tool4_t": "GitHub · GitLab <kbd>I</kbd>",
        "tool4_d": "通过 <code>gh</code> 查看项目的 issue 和 pull request。评论、关闭、打标签、合并。在 issue 上按 <kbd>w</kbd> 会为它创建 worktree，并在其中启动你的代理去完成它。 GitLab（gitlab.com 或公司自建的）上的项目同样可用，包括合并请求。",
        "tool5_t": "浏览器与上下文 <kbd>B</kbd> <kbd>C</kbd>",
        "tool5_d": "带 tend 扩展的 Chromium、Chrome 或 Edge 窗口：在页面上选取元素，为每个写下要求，先在上下文面板中查看，再发送给代理。",
        "tool6_t": "更新",
        "tool6_d": "tend 会发现新版本并提示。在更新说明中按 <kbd>u</kbd> 即可安装，并在不停止窗格中程序的情况下把会话迁移过去。",
        "tool7_t": "错误 <kbd>E</kbd> <kbd>T</kbd>",
        "tool7_d": "你的系统的 GlitchTip 服务器捕获的错误，支持多个服务器。打开错误查看堆栈；<kbd>f</kbd> 交给智能体，<kbd>w</kbd> 在 worktree 中修复，<kbd>ctrl</kbd><kbd>x</kbd> 标记解决。每个项目可以打开自己的服务器。 Linear、Jira 和 ClickUp 的工单有自己的面板 <kbd>T</kbd>，同样可以交给智能体。",
        "tool8_t": "公司 <kbd>O</kbd>",
        "tool8_d": "同时为多家公司工作？把每家公司的 space 放在一起并选择一家：侧边栏只显示该公司的项目和智能体，其他公司里等待的智能体仍会提示。",
        "tool9_t": "MCP 与权限 <kbd>M</kbd> <kbd>P</kbd>",
        "tool9_d": "所有智能体的 MCP 服务器集中在一张表格里——开启、关闭、测试，或复制到另一个智能体。还有每个智能体无需询问即可执行的操作：在允许、询问、拒绝之间切换规则，或用你的编辑器打开它的配置文件。",
        "tool10_t": "休眠的智能体",
        "tool10_d": "重启之后，只有当你切换到某个智能体的窗格时它才会启动，并回到原来的对话。空闲的智能体会自动释放内存，因此多个项目里的二十个智能体也不会拖慢机器。",
        "tool11_t": "在手机上",
        "tool11_d": "<code>tend web</code> 为你的手机提供一个页面，可在家庭网络或 VPN 中访问：每个智能体及其状态、实时屏幕、发送消息的输入框，以及智能体需要你时的提醒。只能操作智能体，绝不是 shell。",
        "tool12_t": "智能体团队",
        "tool12_d": "<code>tend claude-teams</code> 以开启智能体团队的方式启动 Claude Code，它创建的每个队友都会作为旁边的 tend 窗格打开——带名字和状态，团队结束时关闭。",
        "tool13_t": "能启动智能体的智能体",
        "tool13_d": "<code>tend mcp serve</code> 让智能体获得工具：在你的会话里启动另一个智能体、交给它任务、等待并读取答复。你对哪些智能体可以运行的规则依然有效。",
        "tool14_t": "每个智能体的花费",
        "tool14_d": "每个智能体的上下文占用了多少，对话花掉的 token 和费用，以及用量上限和重置时间——快用完前提醒你，并可<em>在上限重置后继续</em>，自动接着干。",
        "tool15_t": "审阅智能体的工作",
        "tool15_d": "在文件面板的变更里，对 diff 的某一行按 <kbd>r</kbd>，就能直接给做出改动的智能体写评论。确认无误后，<kbd>M</kbd> 合并该 worktree 的分支，或 <kbd>R</kbd> 打开拉取请求。",
        "tool16_t": "布局",
        "tool16_d": "<code>tend layout open work</code> 从一个文件一次搭好整套环境——空间、标签页、分屏以及每个窗格运行什么。<kbd>y</kbd> 同时向一个标签页的所有窗格输入。侧边栏可以放在右边，标签页放在底部，没在用的窗格可以变暗。",
        "tool17_t": "防护",
        "tool17_d": "不经确认就运行的智能体有时会删掉不该删的东西。开启防护后，会破坏工作的命令——项目外的 <code>rm -rf</code>、force push、<code>DROP DATABASE</code>、删除 Docker 卷——会先问你，或被拒绝，并记录下来。",
        "issues_cap": "issue 面板（prefix+I）。在 #42 上按 <kbd>w</kbd>，会在 <code>issue-42-checkout-button-is-grey</code> 上创建 worktree 并在其中启动你的代理。",
        "sessions_cap": "会话列表（prefix+S）。回车在原位置的新标签页中恢复；<kbd>ctrl</kbd><kbd>o</kbd> 标记一个月前的会话，<kbd>ctrl</kbd><kbd>d</kbd> 删除。在窗格中打开的会话永远不会被删除。",
        "keys_h": "前缀是 ctrl+b",
        "keys_note": "<kbd>ctrl</kbd><kbd>b</kbd> <kbd>?</kbd> 列出会话内的全部快捷键。",
        "k_split": "左右、上下分割",
        "k_focus": "移动焦点",
        "k_resize": "调整大小（然后 h j k l，esc）",
        "k_zoom": "将窗格放大到窗口",
        "k_scroll": "回看历史",
        "k_close": "关闭窗格",
        "k_tabs": "标签：新建、下一个、上一个、按数字",
        "k_spaces": "空间：新建、上一个、下一个",
        "k_agents": "显示全部智能体（分组）",
        "k_jump": "选一个并跳转",
        "k_detach": "断开，保持一切运行",
        "nav_desktop": "桌面版",
        "desktop_badge": "v0.19 新增",
        "desktop_h": "tend 也有窗口版",
        "desktop_p": "tend-desktop 是在原生窗口中打开的同一个会话 —— 基于 Qt，内部没有浏览器引擎。可以同时打开终端和窗口，关掉任意一个，智能体都会继续运行。终端能做的它都能做，另外还有日程、WhatsApp，以及文件、Issue、错误和工单的侧栏。",
        "desktop_cap": "每个智能体都显示自己的标志，等待你的排在最上面；从终端查看的日程；右侧是项目文件。",
        "desk1_t": "日程",
        "desk1_d": "按日、周或月查看任务。拖到另一个时间，拉长让它持续更久，设置每周一或每月 5 号重复。逾期和无日期的任务在旁边等待；智能体也能规划和整理它们。",
        "desk2_t": "像聊天软件一样的 WhatsApp",
        "desk2_d": "你的聊天有独立的界面。智能体可以阅读、搜索并提议回复 —— 在你确认确切文字之前什么都不会发出。把鼠标悬停在一条消息上，它就能变成任务。",
        "desk3_t": "智能体能听也能看",
        "desk3_d": "语音消息只在需要时、用轻量模型在你自己的电脑上转写。照片和 PDF 交给智能体查看。",
        "desk4_t": "文件与审阅",
        "desk4_d": "项目文件树、搜索、改动和并排 diff；对某一行的评论会发给写下它的智能体。",
        "desk5_t": "一个会话，两种界面",
        "desk5_d": "在终端开始，在窗口继续，或者两者都用。桌面通知会带你到需要你的智能体。",
        "desk6_t": "为你的桌面而做",
        "desk6_d": "自带标题栏，按钮顺序跟随你的系统，随系统切换明暗，Ctrl+Shift+P 打开命令面板，Ctrl+Shift+A 打开日程。",
        "dl_h": "下载窗口版",
        "dl_note": "在 Ubuntu 26.04 上用 Qt 6.10 构建并为其打包；其他 Linux 请从源码构建（make desktop）。窗口的软件包需要同版本的 tend 软件包：下载两者后运行 <code>sudo apt install ./tend_0.19.0_amd64.deb ./tend-desktop_0.19.0_amd64.deb</code>。WhatsApp 是单独的软件包，以 WhatsApp Web 的方式关联你的号码，这违反 WhatsApp 的条款。暂无 macOS 和 Windows 窗口版。",
        "dl_all": "该版本的全部文件",
        "install_h": "安装",
        "copy": "复制",
        "copied": "已复制",
        "install_p1": "将二进制放到 <code>~/.local/bin</code>（或 <code>$GOBIN</code> / <code>$TEND_INSTALL_DIR</code>）。优先使用适合此机器的发布包；否则用 Go 克隆并编译。",
        "install_note": "从源码目录：<code>make install</code>。",
        "install_p2": "不带参数时，tend 打开会话，若没有服务器则启动一个。<code>tend new -- claude</code> 打开窗格。<code>tend ls</code> 列出正在运行的。<code>-s NAME</code> 在旁边再开一个会话。",
        "install_p3": "用 Go 写成。单一二进制。无 cgo。",
        "footer": "Apache-2.0。独立的 Go 实现；详见仓库中的 NOTICE。",
        "made_by": "出品方：",
    },
}

# Staged session: the chrome is what tend draws (toolbar, two-line sidebar
# entries, tabs, files panel, status). The pane text is invented so the
# public site does not leak a live session. English on purpose — it is what
# the program prints, not marketing copy.
SESSIONS_MOCK = """\
      <div class="term">
        <div class="term-chrome" aria-hidden="true">
          <span class="term-dots"><i></i><i></i><i></i></span>
          <span class="term-title">tend — sessions</span>
        </div>
        <pre class="issues-mock"><span class="accent pick">AGENT SESSIONS</span>                               <span class="dim">2 marked · 5 of 38</span>
<span class="dim">search</span> shop<span class="caret"> </span>

  <span class="accent">●</span> Checkout redesign            <span class="dim">acme/shop       now   4.2M</span>
    Footer links overlap         <span class="dim">acme/shop        3h   812K</span>
<span class="sel"><span class="accent">✓</span>   Orders CSV export            acme/shop       34d   1.9M </span>
<span class="accent">✓</span>   Old payment experiment       <span class="dim">acme/shop       41d    96K</span>
  <span class="dim">✗ Shop setup as root           root/shop       52d   220K</span>

<span class="dim">type to search · enter resume · tab mark · ^o 30+ days · ^d delete · esc</span>
<span class="dim">● open in a pane · ✗ cannot be opened here</span></pre>
      </div>
"""


ISSUES_MOCK = """\
      <div class="term">
        <div class="term-chrome" aria-hidden="true">
          <span class="term-dots"><i></i><i></i><i></i></span>
          <span class="term-title">tend — issues</span>
        </div>
        <pre class="issues-mock"><span class="accent pick">GITHUB ISSUES · acme/shop</span>                              <span class="dim">4 of 4</span>
<span class="chip on"> open </span> <span class="dim"> assigned to me   created by me   closed </span>   <span class="accent pick">Issues</span> <span class="dim">Pull requests</span>
<span class="dim">search</span> label:bug<span class="caret"> </span>

<span class="dim">#     title                              labels       author   age</span>
<span class="sel">42    Checkout button is grey on mobile  bug          ana      3h  </span>
<span class="accent">41</span>    Footer links overlap the badge     <span class="dim">bug, ui      bo       1d</span>
<span class="accent">38</span>    Dark mode for the settings page    <span class="dim">enhancement  ana      2d</span>
<span class="accent">35</span>    Export orders as CSV               <span class="dim">enhancement  carla    5d</span>

<span class="dim">enter open · w start work · c comment · x close · → pull requests · esc</span></pre>
      </div>
"""


# Runs in <head> so a first visit is redirected before the English page paints.
# The browser language is used only until the visitor picks one. That pick is
# written on the click itself (not in the deferred site.js), so a later load
# cannot bounce them back to the detected locale.
LANG_JS = """
(function(){
  if (location.protocol === 'file:') return;
  var KEY = 'tend-lang';
  var ok = {en:1, pt:1, es:1, ja:1, zh:1};

  function siteRoot() {
    var p = location.pathname.replace(/index\\.html$/, '');
    p = p.replace(/\\/(pt|es|ja|zh)\\/?$/, '/');
    if (p.slice(-1) !== '/') p += '/';
    return p;
  }

  function save(lang) {
    if (!ok[lang]) return;
    try { localStorage.setItem(KEY, lang); } catch (e) {}
    try {
      document.cookie = KEY + '=' + lang + '; path=' + siteRoot() + '; max-age=31536000; SameSite=Lax';
    } catch (e) {}
  }

  function read() {
    try {
      var v = localStorage.getItem(KEY);
      if (v && ok[v]) return v;
    } catch (e) {}
    try {
      var parts = document.cookie.split(';');
      for (var i = 0; i < parts.length; i++) {
        var s = parts[i].replace(/^\\s+/, '').split('=');
        if (s[0] === KEY && ok[s[1]]) return s[1];
      }
    } catch (e) {}
    return null;
  }

  document.addEventListener('click', function (ev) {
    var el = ev.target;
    while (el && el !== document) {
      if (el.getAttribute && el.getAttribute('data-lang') && el.className !== undefined) {
        var wrap = el.parentNode;
        if (wrap && wrap.className && (' ' + wrap.className + ' ').indexOf(' langs ') !== -1) {
          save(el.getAttribute('data-lang'));
          return;
        }
      }
      el = el.parentNode;
    }
  }, true);

  var path = location.pathname;
  var cur = 'en';
  var m = path.match(/\\/(pt|es|ja|zh)(?:\\/index\\.html|\\/)?$/);
  if (m) cur = m[1];
  var stored = read();
  function fromBrowser() {
    var list = navigator.languages || [navigator.language || navigator.userLanguage || ''];
    for (var i = 0; i < list.length; i++) {
      var c = String(list[i] || '').toLowerCase();
      if (c.indexOf('pt') === 0) return 'pt';
      if (c.indexOf('es') === 0) return 'es';
      if (c.indexOf('ja') === 0) return 'ja';
      if (c.indexOf('zh') === 0) return 'zh';
    }
    return 'en';
  }
  var want = stored || fromBrowser();
  if (want !== cur && (stored || cur === 'en')) {
    location.replace(want === 'en' ? siteRoot() : siteRoot() + want + '/');
  }
})();
""".strip()

BIN_LINUX = "https://github.com/auth-com-br/tend/releases/latest/download/tend-linux-amd64"
RELEASES = "https://github.com/auth-com-br/tend/releases/latest"

# tend-desktop is built on one machine against its Qt (make deb, make
# appimage), so its files carry the release's version in their names, and a
# release without them would leave latest/download/ links dead: the desktop's
# links name the release they were published with.
DESKTOP_RELEASE = "v0.19.0"
DESKTOP_DL = f"https://github.com/auth-com-br/tend/releases/download/{DESKTOP_RELEASE}/"
DESKTOP_FILES = (
    ("tend-desktop_" + DESKTOP_RELEASE[1:] + "_amd64.deb", "Ubuntu 26.04 · .deb"),
    ("tend_" + DESKTOP_RELEASE[1:] + "_amd64.deb", "tend · .deb"),
    ("tend-whatsapp_" + DESKTOP_RELEASE[1:] + "_amd64.deb", "tend-whatsapp · .deb"),
)

# Keep the customer list shared across locales so a new company cannot appear
# in one language and disappear when the visitor switches to another.
CLIENTS = (
    ("rvx", "RVX Telecom", "https://rvxtelecom.com/", "rvx-telecom.png", 2080, 521),
    ("uniao", "União Maker", "https://uniaomaker.com.br/", "uniao-maker.svg", 225, 66),
    ("maestre", "Maestre", "https://maestre.com.br/", "maestre.png", 176, 45),
    ("jsouza", "JSouza Net", "https://jsouzanet.com.br/", "jsouza-net.svg", 250, 34),
    ("retro", "Retro Studio", "https://retrostudio.dev/", "retro-studio.svg", 9588, 720),
    ("tvconnect", "TV Connect USA", "https://tvconnectusa.com/", "tv-connect-usa.webp", 320, 33),
)

CLIENT_COPY = {
    "en": ("Who uses tend", "Companies and projects using tend to develop their systems."),
    "pt": ("Quem já usa o tend", "Empresas e projetos que usam o tend no desenvolvimento de seus sistemas."),
    "es": ("Quién usa tend", "Empresas y proyectos que usan tend para desarrollar sus sistemas."),
    "ja": ("tendを使っている企業・プロジェクト", "システム開発にtendを活用している企業とプロジェクト。"),
    "zh": ("谁在使用 tend", "使用 tend 开发系统的企业和项目。"),
}

STAR_COPY = {
    "en": ("Star on GitHub", "tend is open source. Your star helps more people discover the project.", "GitHub stars"),
    "pt": ("Dar uma estrela no GitHub", "O tend é open source. Sua estrela ajuda mais pessoas a conhecer o projeto.", "Estrelas no GitHub"),
    "es": ("Dale una estrella en GitHub", "tend es de código abierto. Tu estrella ayuda a más personas a descubrir el proyecto.", "Estrellas en GitHub"),
    "ja": ("GitHubでスターを付ける", "tendはオープンソースです。スターで、より多くの人にプロジェクトを届けられます。", "GitHubのスター数"),
    "zh": ("在 GitHub 上点亮星标", "tend 是开源项目。你的星标能帮助更多人发现它。", "GitHub 星标数"),
}

STAR_UNITS = {
    "en": ("star", "stars"),
    "pt": ("estrela", "estrelas"),
    "es": ("estrella", "estrellas"),
    "ja": ("スター", "スター"),
    "zh": ("星标", "星标"),
}


def menu_icon(name: str) -> str:
    """Small decorative outlines leave the translated menu labels in charge."""
    shapes = {
        "download": '<path d="M12 3v12m-5-5 5 5 5-5M5 17v4h14v-4"/>',
        "terminal": '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="m7 9 3 3-3 3m6 0h4"/>',
        "tools": '<rect x="3" y="3" width="7" height="7" rx="1"/><rect x="14" y="3" width="7" height="7" rx="1"/><rect x="3" y="14" width="7" height="7" rx="1"/><rect x="14" y="14" width="7" height="7" rx="1"/>',
        "phone": '<rect x="6" y="2" width="12" height="20" rx="2"/><path d="M10 18h4"/>',
        "keys": '<rect x="2" y="5" width="20" height="14" rx="2"/><path d="M6 9h.01M10 9h.01M14 9h.01M18 9h.01M6 13h.01M10 13h.01M14 13h.01M18 13h.01M8 16h8"/>',
        "github": '<path d="M9 19c-4.3 1.4-4.3-2.5-6-3m12 6v-3.9a3.4 3.4 0 0 0-.9-2.6c3-.3 6.2-1.5 6.2-7A5.4 5.4 0 0 0 18.8 5a5 5 0 0 0-.1-3.5s-1.2-.4-3.7 1.3a12.8 12.8 0 0 0-6 0C6.5 1.1 5.3 1.5 5.3 1.5A5 5 0 0 0 5.2 5a5.4 5.4 0 0 0-1.5 3.7c0 5.4 3.2 6.6 6.2 7A3.4 3.4 0 0 0 9 18.3V22"/>',
        "star": '<path d="m12 3 2.8 5.7 6.2.9-4.5 4.4 1.1 6.2-5.6-3-5.6 3 1.1-6.2L3 9.6l6.2-.9Z"/>',
        "window": '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 9h18M9 9v11"/>',
    }
    return (
        '<svg class="icon" width="16" height="16" viewBox="0 0 24 24" '
        'fill="none" stroke="currentColor" stroke-width="1.5" '
        'stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" '
        f'focusable="false">{shapes[name]}</svg>'
    )


def page(code: str, t: dict) -> str:
    css = "site.css" if t["dir"] == "." else "../site.css"
    js = "site.js" if t["dir"] == "." else "../site.js"
    # Pages and assets can be cached independently by GitHub Pages. A content
    # version prevents new markup from loading yesterday's styles or script.
    css += "?v=" + sha256((ROOT / "site.css").read_bytes()).hexdigest()[:10]
    js += "?v=" + sha256((ROOT / "site.js").read_bytes()).hexdigest()[:10]
    img = "img/" if t["dir"] == "." else "../img/"
    icon = "icon.svg" if t["dir"] == "." else "../icon.svg"
    h = t["href"]
    star_action, star_note, star_label = STAR_COPY[code]
    star_singular, star_plural = STAR_UNITS[code]

    def star_count(css_class: str, with_icon: bool = False) -> str:
        mark = menu_icon("star") if with_icon else ""
        return (
            f'<span class="{css_class}" data-star-count data-stars-label="{star_label}" '
            f'data-star-singular="{star_singular}" data-star-plural="{star_plural}" hidden>'
            f'{mark}<span data-star-value></span> <span data-star-unit>{star_plural}</span></span>'
        )

    clients_heading, clients_description = CLIENT_COPY[code]
    client_logos = "\n".join(
        f'        <li><a class="client-logo client-logo--{key}" href="{url}" '
        f'target="_blank" rel="noopener noreferrer">'
        f'<img src="{img}clients/{asset}" alt="{name}" '
        f'width="{width}" height="{height}" loading="lazy" decoding="async"></a></li>'
        for key, name, url, asset, width, height in CLIENTS
    )

    def lang_link(key: str, label: str) -> str:
        current = ' aria-current="page"' if key == code else ""
        # Inline save so a language click is remembered even if site.js never runs.
        return (
            f'<a href="{h[key]}" data-lang="{key}"{current} '
            f"onclick=\"try{{localStorage.setItem('tend-lang','{key}')}}catch(e){{}}\">{label}</a>"
        )

    def card(title: str, desc: str, shot: str = "") -> str:
        """One tool: a picture of it when there is one, its name and what it does."""
        pic = ""
        if shot:
            pic = (
                f'<a class="card-shot" href="{img}{shot}.png">'
                f'<img src="{img}{shot}.png" loading="lazy" alt=""></a>'
            )
        cls = "card" if shot else "card plain"
        return f'        <article class="{cls}">{pic}<h3>{title}</h3><p>{desc}</p></article>'

    cards = "\n".join(
        [
            '      <div class="cards">',
            card(t["tool1_t"], t["tool1_d"], "card-files"),
            card(t["tool2_t"], t["tool2_d"], "card-agents"),
            card(t["tool10_t"], t["tool10_d"], "card-sleep"),
            card(t["mcp_t"], t["mcp_d"], "card-mcp"),
            card(t["perm_t"], t["perm_d"], "card-perm"),
            card(t["tool8_t"], t["tool8_d"], "card-companies"),
            card(t["tool4_t"], t["tool4_d"]),
            card(t["tool3_t"], t["tool3_d"]),
            card(t["tool7_t"], t["tool7_d"]),
            card(t["tool5_t"], t["tool5_d"]),
            card(t["tool11_t"], t["tool11_d"]),
            card(t["tool6_t"], t["tool6_d"]),
            card(t["tool12_t"], t["tool12_d"]),
            card(t["tool13_t"], t["tool13_d"]),
            card(t["tool14_t"], t["tool14_d"]),
            card(t["tool15_t"], t["tool15_d"]),
            card(t["tool16_t"], t["tool16_d"]),
            card(t["tool17_t"], t["tool17_d"]),
            "      </div>",
        ]
    )

    desktop_cards = "\n".join(
        [
            '      <div class="cards">',
            card(t["desk1_t"], t["desk1_d"], "desktop-agenda"),
            card(t["desk2_t"], t["desk2_d"], "desktop-whatsapp"),
            card(t["desk3_t"], t["desk3_d"]),
            card(t["desk4_t"], t["desk4_d"]),
            card(t["desk5_t"], t["desk5_d"]),
            card(t["desk6_t"], t["desk6_d"]),
            "      </div>",
        ]
    )
    desktop_links = "\n".join(
        f'        <a class="btn{" primary" if i == 0 else ""}" href="{DESKTOP_DL}{name}">{menu_icon("download")}{label}</a>'
        for i, (name, label) in enumerate(DESKTOP_FILES)
    )

    langs = " · ".join(
        [
            lang_link("pt", "pt"),
            lang_link("en", "en"),
            lang_link("es", "es"),
            lang_link("ja", "ja"),
            lang_link("zh", "zh"),
        ]
    )

    return f"""<!DOCTYPE html>
<html lang="{t["html_lang"]}" data-locale="{code}">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>{t["title"]}</title>
  <meta name="description" content="{t["description"]}">
  <meta property="og:title" content="{t["title"]}">
  <meta property="og:description" content="{t["description"]}">
  <link rel="icon" href="{icon}" type="image/svg+xml">
  <meta property="og:image" content="https://tend.auth.com.br/img/session.png">
  <meta name="twitter:card" content="summary_large_image">
  <link rel="alternate" hreflang="en" href="https://tend.auth.com.br/">
  <link rel="alternate" hreflang="pt-BR" href="https://tend.auth.com.br/pt/">
  <link rel="alternate" hreflang="es" href="https://tend.auth.com.br/es/">
  <link rel="alternate" hreflang="ja" href="https://tend.auth.com.br/ja/">
  <link rel="alternate" hreflang="zh-CN" href="https://tend.auth.com.br/zh/">
  <link rel="alternate" hreflang="zh" href="https://tend.auth.com.br/zh/">
  <link rel="alternate" hreflang="x-default" href="https://tend.auth.com.br/">
  <link rel="stylesheet" href="{css}">
  <link rel="preconnect" href="https://fonts.googleapis.com">
  <link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
  <link href="https://fonts.googleapis.com/css2?family=IBM+Plex+Mono:wght@400;500;600&amp;display=swap" rel="stylesheet">
  <script>{LANG_JS}</script>
</head>
<body>
  <header class="bar">
    <a class="mark" href="#top">tend</a>
    <nav>
      <a href="#install">{menu_icon("download")}{t["nav_install"]}</a>
      <a href="#session">{menu_icon("terminal")}{t["nav_session"]}</a>
      <a href="#desktop">{menu_icon("window")}{t["nav_desktop"]}</a>
      <a href="#tools">{menu_icon("tools")}{t["nav_tools"]}</a>
      <a href="#phone">{menu_icon("phone")}{t["nav_phone"]}</a>
      <a href="#keys">{menu_icon("keys")}{t["nav_keys"]}</a>
      <a href="https://github.com/auth-com-br/tend">{menu_icon("github")}GitHub{star_count("nav-star-count", with_icon=True)}</a>
      <span class="langs">{langs}</span>
    </nav>
  </header>

  <main id="top">
    <section class="hero">
      <p class="hero-mark">tend</p>
      <h1>{t["hero_h"]}</h1>
      <p class="deck">{t["hero_sub"]}</p>
      <p class="hero-actions">
        <a class="btn primary" href="#install">{menu_icon("download")}{t["btn_install"]}</a>
        <a class="btn github-star" href="https://github.com/auth-com-br/tend" target="_blank" rel="noopener noreferrer">{menu_icon("github")}{star_action}{star_count("star-count")}</a>
      </p>
      <p class="star-note">{star_note}</p>
      <p class="hero-os">{t["hero_os"]}</p>
    </section>

    <section class="pillars">
      <dl>
        <div>
          <dt>{t["fact1_t"]}</dt>
          <dd>{t["fact1_d"]}</dd>
        </div>
        <div>
          <dt>{t["fact2_t"]}</dt>
          <dd>{t["fact2_d"]}</dd>
        </div>
        <div>
          <dt>{t["fact3_t"]}</dt>
          <dd>{t["fact3_d"]}</dd>
        </div>
      </dl>
    </section>

    <section id="install"
      data-copy="{t["copy"]}"
      data-copied="{t["copied"]}"
      data-detected-linux="{t["detected_linux"]}"
      data-detected-macos="{t["detected_macos"]}"
      data-detected-windows="{t["detected_windows"]}"
      data-download="{t["download_prefix"]}">
      <h2>{t["install_h"]} <span class="os-detected" id="os-detected" hidden></span></h2>
      <div class="os-tabs" role="tablist" aria-label="{t["os_tabs_label"]}">
        <button type="button" role="tab" id="tab-linux" data-os="linux" aria-selected="true" aria-controls="panel-unix">{t["os_linux"]}</button>
        <button type="button" role="tab" id="tab-darwin" data-os="darwin" aria-selected="false" aria-controls="panel-unix">{t["os_macos"]}</button>
        <button type="button" role="tab" id="tab-windows" data-os="windows" aria-selected="false" aria-controls="panel-windows">{t["os_windows"]}</button>
      </div>
      <div id="panel-unix" class="install-panel" role="tabpanel" data-panel="unix">
        <div class="cmd-wrap">
          <pre class="cmd" id="install-cmd">{INSTALL}</pre>
          <button type="button" class="copy" data-copy="{INSTALL}" data-label="{t["copy"]}" data-done="{t["copied"]}">{t["copy"]}</button>
        </div>
        <p class="install-dl">
          <a id="bin-link" href="{BIN_LINUX}">{t["download_prefix"]} tend-linux-amd64</a>
          <span class="sep">·</span>
          <a id="bin-alt" href="https://github.com/auth-com-br/tend/releases/latest/download/tend-linux-arm64">arm64</a>
          <span class="sep">·</span>
          <a href="{RELEASES}">{t["all_builds"]}</a>
        </p>
        <p>{t["install_p1"]}</p>
        <p class="note">{t["install_note"]}</p>
      </div>
      <div id="panel-windows" class="install-panel" role="tabpanel" data-panel="windows" hidden>
        <p>{t["windows_p1"]}</p>
        <p>{t["windows_p2"]}</p>
      </div>
    </section>

    <section id="session" class="stage" aria-label="{t["stage_label"]}">
      <div class="term shot">
        <div class="term-chrome" aria-hidden="true">
          <span class="term-dots"><i></i><i></i><i></i></span>
          <span class="term-title">tend — work</span>
        </div>
        <video autoplay muted loop playsinline controls preload="metadata" poster="{img}demo-poster.png" width="1280" height="724" aria-label="{t["stage_alt"]}">
          <source src="{img}demo.webm" type="video/webm">
          <source src="{img}demo.mp4" type="video/mp4">
          <img src="{img}session.png" width="2948" height="1624" alt="{t["stage_alt"]}">
        </video>
      </div>
      <p class="stage-cap">{t["stage_cap"]}</p>
    </section>

    <section class="usage">
      <p>{t["install_p2"]}</p>
      <p>{t["install_p3"]}</p>
    </section>

    <section id="desktop">
      <p class="badge-new">{t["desktop_badge"]}</p>
      <h2>{t["desktop_h"]}</h2>
      <p class="deck">{t["desktop_p"]}</p>
      <div class="stage">
        <a class="desktop-shot" href="{img}desktop.png"><img src="{img}desktop.png" width="1280" height="800" loading="lazy" alt="{t["desktop_cap"]}"></a>
        <p class="stage-cap">{t["desktop_cap"]}</p>
      </div>
{desktop_cards}
      <h3 class="dl-h">{t["dl_h"]}</h3>
      <p class="dl-links">
{desktop_links}
      </p>
      <p class="note">{t["dl_note"]} <a href="https://github.com/auth-com-br/tend/releases/tag/{DESKTOP_RELEASE}">{t["dl_all"]}</a></p>
    </section>

    <section id="tools">
      <h2>{t["tools_h"]}</h2>
      <p class="note">{t["tools_note"]}</p>
{cards}
      <div class="stage">
{ISSUES_MOCK}
        <p class="stage-cap">{t["issues_cap"]}</p>
      </div>
      <div class="stage">
{SESSIONS_MOCK}
        <p class="stage-cap">{t["sessions_cap"]}</p>
      </div>
    </section>

    <section id="phone" class="facts">
      <h2>{t["phone_h"]}</h2>
      <p class="note">{t["phone_p"]}</p>
      <div class="phones">
        <figure class="phone">
          <img src="{img}phone-list.png" width="780" height="1280" loading="lazy" alt="{t["phone_cap1"]}">
          <figcaption>{t["phone_cap1"]}</figcaption>
        </figure>
        <figure class="phone">
          <img src="{img}phone-agent.png" width="780" height="1560" loading="lazy" alt="{t["phone_cap2"]}">
          <figcaption>{t["phone_cap2"]}</figcaption>
        </figure>
        <div class="phone-how">
          <pre class="cmd">tend web</pre>
          <p>{t["phone_how"]}</p>
          <p>{t["phone_safe"]}</p>
        </div>
      </div>
    </section>

    <section id="privacy" class="facts">
      <h2>{t["privacy_h"]}</h2>
      <p class="note">{t["privacy_p"]}</p>
    </section>

    <section id="clients" class="clients" aria-labelledby="clients-heading">
      <h2 id="clients-heading">{clients_heading}</h2>
      <p class="clients-description">{clients_description}</p>
      <ul class="client-logos">
{client_logos}
      </ul>
    </section>

    <section id="keys">
      <h2>{t["keys_h"]}</h2>
      <p class="note">{t["keys_note"]}</p>
      <table>
        <tbody>
          <tr><th><kbd>|</kbd> <kbd>-</kbd></th><td>{t["k_split"]}</td></tr>
          <tr><th><kbd>h</kbd><kbd>j</kbd><kbd>k</kbd><kbd>l</kbd></th><td>{t["k_focus"]}</td></tr>
          <tr><th><kbd>H</kbd><kbd>J</kbd><kbd>K</kbd><kbd>L</kbd></th><td>{t["k_swap"]}</td></tr>
          <tr><th><kbd>r</kbd></th><td>{t["k_resize"]}</td></tr>
          <tr><th><kbd>z</kbd></th><td>{t["k_zoom"]}</td></tr>
          <tr><th><kbd>[</kbd></th><td>{t["k_scroll"]}</td></tr>
          <tr><th><kbd>x</kbd></th><td>{t["k_close"]}</td></tr>
          <tr><th><kbd>c</kbd> <kbd>n</kbd> <kbd>p</kbd> <kbd>1</kbd>–<kbd>9</kbd></th><td>{t["k_tabs"]}</td></tr>
          <tr><th><kbd>N</kbd> <kbd>(</kbd> <kbd>)</kbd></th><td>{t["k_spaces"]}</td></tr>
          <tr><th><kbd>a</kbd></th><td>{t["k_agents"]}</td></tr>
          <tr><th><kbd>g</kbd></th><td>{t["k_jump"]}</td></tr>
          <tr><th><kbd>d</kbd></th><td>{t["k_detach"]}</td></tr>
        </tbody>
      </table>
    </section>
  </main>

  <footer>
    <p>{t["made_by"]} <a href="https://auth.com.br">Auth Tecnologia Ltda</a> · Belo Horizonte, Brasil</p>
    <p>{t["footer"]}</p>
  </footer>
  <script src="{js}" defer></script>
</body>
</html>
"""


def main() -> None:
    for code, t in LANGS.items():
        html = page(code, t)
        if html.index('id="install"') > html.index('id="session"'):
            raise SystemExit("install section must sit above the session mock")
        if t["dir"] == ".":
            path = ROOT / "index.html"
        else:
            dest = ROOT / t["dir"]
            dest.mkdir(parents=True, exist_ok=True)
            path = dest / "index.html"
        path.write_text(html)
        print("wrote", path.relative_to(ROOT))


if __name__ == "__main__":
    main()
